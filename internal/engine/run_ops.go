package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

// A rejected control or a snapshot-only update never hands its lease to
// a scheduler. Drop that specific lease while stateMu is still held. A
// successful transition to running is protected by the database predicate.
func (e *Engine) releaseStoppedControlLease(acquired domain.Run) {
	if acquired.Status == "running" {
		return
	}
	if err := e.repo.ReleaseStoppedRunLease(acquired.ID, acquired.OwnerInstanceID, acquired.Generation); err != nil {
		log.Printf("release control lease for %s: %v", acquired.ID, err)
	}
}

// runNotFoundError reports a missing run from the run-control entry points.
// It carries no run to read a language from, so the HTTP layer translates it
// from the request language; anywhere else it keeps the historical text.
func runNotFoundError() error { return errors.New("run not found") }

func (e *Engine) persistControlDecision(runID string, r domain.Run, guardRevision bool) error {
	// Applying a decision on a paused run must not clear a later cancel or a
	// concurrent decision between reading the gate and saving the result.
	guardRevision = guardRevision || (r.PauseRequested && r.Status == "running")
	if r.Status == "running" {
		r.CancelRequested = false
		r.PauseRequested = false
	}
	// pause_requested/cancel_requested are not part of PutRun's snapshot write.
	// PutRunAtRevision clears them atomically inside the revision-guarded
	// transaction. Only an unguarded PutRun needs an explicit ClearRunControl.
	if !guardRevision && !r.PauseRequested && !r.CancelRequested {
		if err := e.repo.ClearRunControl(runID); err != nil {
			return err
		}
	}
	var err error
	if guardRevision {
		err = e.repo.PutRunAtRevision(r, r.Revision)
	} else {
		err = e.repo.PutRun(r)
	}
	if err != nil {
		return err
	}
	// A run that is running again (approval, retry, pass, resume) pulls its
	// requirement and task back to running through markRunRelationsRunning.
	if r.Status == "running" {
		markRunRelationsRunning(e.repo, r)
	}
	e.publish(runID)
	if current, ok := e.repo.RunState(runID); ok && current.Status == "queued" {
		e.PromoteQueuedRunsAsync()
		return nil
	}
	if e.executes() {
		e.resume(runID)
		return nil
	}
	if r.OwnerInstanceID != "" {
		_ = e.repo.ReleaseRunLease(runID, r.OwnerInstanceID, r.Generation)
	}
	return nil
}

func (e *Engine) Cancel(runID string) error {
	cancelled, err := e.repo.CancelQueuedRun(runID)
	if err != nil {
		// The queued fast path reads the row through gorm, which reports a
		// missing run as a raw "record not found". Answer with the same
		// sentinel the other run-control entry points use so the HTTP layer
		// can localize it per request.
		if _, ok := e.repo.RunState(runID); !ok {
			return runNotFoundError()
		}
		return err
	}
	if cancelled {
		e.publish(runID)
		e.PromoteQueuedRunsAsync()
		return nil
	}
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if !isLiveStatus(r.Status) {
		if domain.TerminalRunStatus(r.Status) && r.HasActiveNode() {
			e.forceTerminate(runID, "cancelled", lang.Text("流水线已取消", "Pipeline cancelled"))
			return nil
		}
		return errors.New(lang.Text("运行不在进行中", "Run is not active"))
	}
	r, err = e.repo.RequestRunCancel(runID)
	if err != nil {
		return err
	}
	full, _ := e.repo.RunState(runID)
	for _, childID := range childRunIDs(full) {
		if child, ok := e.repo.RunState(childID); ok && isLiveStatus(child.Status) {
			_ = e.Cancel(childID)
		}
	}
	if err := e.cancelRunnerTasksForRun(runID); err != nil {
		return fmt.Errorf("cancel runner tasks: %w", err)
	}
	e.publish(runID)
	// A waiting Run has no active process to acknowledge the request. Settle it
	// synchronously so approval/pause records can always be cancelled from the
	// control-plane-only API process.
	if r.Status == "waiting" {
		e.forceTerminate(runID, "cancelled", lang.Text("流水线已取消", "Pipeline cancelled"))
		return nil
	}
	if e.Interrupt(runID) {
		return nil
	}
	e.notifyRunControl(runID)
	// No scheduler goroutine owns this process. A live foreign lease means the
	// owning worker was notified (and will also see the flag on lease renew).
	if r.OwnerInstanceID != "" && r.LeaseUntil.After(time.Now().UTC()) && !e.ownsRun(r) {
		return nil
	}
	r, err = e.acquireLease(r)
	if err != nil {
		return nil
	}
	e.settleOrphan(runID, lang.Text("运行已被手动终止（调度协程不存在，可能由服务重启导致）", "Run was stopped manually (no active scheduler goroutine, likely after a service restart)."))
	_ = e.repo.ReleaseRunLease(runID, e.instanceID, r.Generation)
	return nil
}

// pauseError answers a pause the run cannot take in the run's own language.
// Only a settled (or otherwise non-live) run reaches this path: a missing run
// keeps the sentinel the HTTP layer localizes from the request.
func (e *Engine) pauseError(runID string, err error) error {
	if err.Error() != "run is not active" {
		return err
	}
	lang := locale.Language("")
	if current, ok := e.repo.RunState(runID); ok {
		lang = locale.Language(current.ExecutionContext.Language)
	}
	return errors.New(lang.Text("运行不在进行中", "Run is not active"))
}

// Pause interrupts the active node without finalising the Run or destroying
// its workspace. The worker settles at a human decision point where an
// operator can add context and continue the interrupted node.
func (e *Engine) Pause(runID string) error {
	// A pause that lands after the run settled at an ordinary human gate has
	// nothing to interrupt: the gate already stops the run at a human decision.
	// Rejecting it keeps the stale flag from blocking the decision itself.
	if current, ok := e.repo.RunState(runID); ok && current.Status == "waiting" && parkedAtOrdinaryGate(current) {
		return fmt.Errorf("%s", locale.Language(current.ExecutionContext.Language).Text("运行正在等待人工确认，无需暂停", "The run is already waiting for human approval and does not need to be paused."))
	}
	r, err := e.repo.RequestRunPause(runID)
	if err != nil {
		return e.pauseError(runID, err)
	}
	lang := locale.Language(r.ExecutionContext.Language)
	full, _ := e.repo.RunState(runID)
	for _, childID := range childRunIDs(full) {
		if child, ok := e.repo.RunState(childID); ok && child.Status == "running" {
			_ = e.Pause(childID)
		}
	}
	if err := e.cancelRunnerTasksForRun(runID); err != nil {
		return fmt.Errorf("pause runner tasks: %w", err)
	}
	e.publish(runID)
	if e.Interrupt(runID) {
		return nil
	}
	e.notifyRunControl(runID)
	if r.OwnerInstanceID != "" && r.LeaseUntil.After(time.Now().UTC()) && !e.ownsRun(r) {
		return nil
	}
	r, err = e.acquireLease(r)
	if err != nil {
		return nil
	}
	e.pauseAt(runID, r.Generation, lang.Text("运行已由用户暂停", "Run paused by user"))
	_ = e.repo.ReleaseRunLease(runID, e.instanceID, r.Generation)
	return nil
}

func (e *Engine) Approve(runID, nodeID, humanContext string, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return fmt.Errorf("run not found")
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if e.executes() && e.workspaceBlocked(r) {
		return fmt.Errorf(lang.Text("run %s 的工作区绑定在 %s:%s，请在绑定实例上审批（或清理该 run 的 workspace 绑定后重试）", "Run %s has its workspace bound to %s:%s. Approve it on that instance, or clear its workspace binding and retry."), runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if err := forbidClosedGongfengIssue(e.repo, r); err != nil {
		return err
	}
	n := r.Nodes[nodeID]
	if n == nil || n.Status != "waiting_approval" || (!r.AcceptsApproval() && !stalePauseAtGate(r, n)) {
		return errors.New(lang.Text("节点当前不在等待人工确认，可能已处理或需要恢复，请刷新运行查看最新状态", "This step is not waiting for approval; it may already be handled or need recovery. Refresh the run."))
	}
	if n.RecoveryKind() != "" || n.AwaitingRetryDecision() {
		return fmt.Errorf("%s", lang.Text("节点执行失败，请先恢复执行", "This step failed; recover the run before approving."))
	}
	wf := workflowForRun(e.repo, r)
	var routeDecision *domain.RouteDecision
	if n.GateResult != nil {
		if n.RouteDecision != nil {
			routeDecision = n.RouteDecision
		} else {
			var definition *domain.WorkflowNode
			for i := range wf.Nodes {
				if wf.Nodes[i].ID == nodeID {
					definition = &wf.Nodes[i]
					break
				}
			}
			if definition == nil {
				return errors.New(lang.Text("找不到审批节点的定义", "The approval step definition was not found."))
			}
			var err error
			routeDecision, err = e.decideNodeRoute(context.Background(), r.ID, wf, *definition, n.GateResult.Route, routingArtifactsForNode(r, nodeID))
			if err != nil {
				return err
			}
		}
	}
	n.Status = "succeeded"
	n.RouteDecision = routeDecision
	n.FinishedAt = time.Now().UTC()
	note := recordHumanContext(&r, nodeID, lang.Text("人工批准继续", "Approved to continue"), humanContext)
	if r.WorkflowSnapshot.Squad != nil && n.SquadDecision == nil {
		// A member can ask for human input before choosing a successor.
		// Continue that turn so approval alone cannot complete the squad.
		n.Status = "pending"
		n.Feedback = note
		n.ResumeSessionID = n.SessionID
		n.GateResult = nil
		n.Error, n.Activity = "", ""
		n.FinishedAt = time.Time{}
	} else {
		n.Status = "succeeded"
		n.FinishedAt = time.Now().UTC()
	}
	decision := "# Approval\n\nApproved by a human gate.\n"
	if note != "" {
		decision += "\n" + note + "\n"
	}
	appendArtifact(&r, nodeID, n.Attempt, "decision", "decision.md", "text/markdown", []byte(decision))
	approvedMsg := lang.Text("人工门禁已通过", "Human approval passed")
	e.event(&r, nodeID, "gate.approved", approvedMsg)
	appendControlTelemetry(&r, nodeID, "gate.approved", approvedMsg)
	if routeDecision != nil {
		e.event(&r, nodeID, "route.decided", fmt.Sprintf(lang.Text("人工批准路由：%v", "Approved route: %v"), routeDecision.Values))
	}
	r.Status = "running"
	// Older clients can omit the node expectation. The run revision still
	// protects a pause or cancellation that arrived after this approval read.
	return e.persistControlDecision(runID, r, true)
}

// Pass marks a failed (or paused) node as succeeded so downstream can
// continue without re-executing it. Operators use this after onFailure=fail,
// when reject reworks are exhausted, or when a hard script is paused
// mid-execution and retrying from scratch won't help (e.g. an environment
// problem) — hard scripts can otherwise stall a run forever.
func (e *Engine) Pass(runID, nodeID, humanContext string, expected ...NodeExpectation) error {
	if err := e.pass(runID, nodeID, humanContext, expected...); err != nil {
		return err
	}
	e.resumeParentAfterChildRecovery(runID)
	return nil
}

func (e *Engine) pass(runID, nodeID, humanContext string, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return fmt.Errorf("run not found")
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if e.executes() && e.workspaceBlocked(r) {
		return fmt.Errorf(lang.Text("run %s 的工作区绑定在 %s:%s，请在绑定实例上通过该节点（或清理该 run 的 workspace 绑定后重试）", "Run %s has its workspace bound to %s:%s. Pass the step on that instance, or clear its workspace binding and retry."), runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if err := forbidClosedGongfengIssue(e.repo, r); err != nil {
		return err
	}
	if nodeID == "" {
		nodeID = resumeNodeID(r)
	}
	n := r.Nodes[nodeID]
	if n == nil {
		return errors.New(lang.Text("找不到要手动通过的节点", "The step to pass manually was not found."))
	}
	// A hard script parked at waiting_approval because a human paused the
	// run mid-execution (see nodeCancelled/pauseAt) can also be passed
	// manually: resuming would just re-run the script from scratch, which
	// doesn't help when it's stuck on something a retry can't fix.
	pausedScript := r.Status == "waiting" && r.PauseRequested && n.Status == "waiting_approval"
	if !pausedScript {
		if isLiveStatus(r.Status) {
			return errors.New(lang.Text("运行仍在进行中，请等待当前步骤结束或先暂停再手动通过", "The run is still active; wait for the current step to finish or pause the run before passing manually."))
		}
		if r.Status != "failed" || n.Status != "failed" {
			return errors.New(lang.Text("只能手动通过失败运行中的失败节点", "Only a failed step on a failed run can be passed manually."))
		}
	}
	wf := workflowForRun(e.repo, r)
	var def domain.WorkflowNode
	found := false
	for _, node := range wf.Nodes {
		if node.ID == nodeID {
			def, found = node, true
			break
		}
	}
	if !found || !isScriptNode(def) {
		return errors.New(lang.Text("只有脚本节点可以手动通过", "Only script steps can be passed manually."))
	}
	for _, edge := range wf.Edges {
		if edge.Source == nodeID && edge.Condition != nil && n.RouteDecision == nil {
			return fmt.Errorf(lang.Text("节点 %s 尚无有效路由决策，请重试节点而不是手动通过", "Step %s has no valid routing decision yet. Retry the step instead of passing it manually."), nodeID)
		}
	}
	n.Status = "succeeded"
	n.FinishedAt = time.Now().UTC()
	passedMsg := lang.Text("人工跳过脚本，继续下游", "Manually passed script to continue downstream")
	n.Activity = passedMsg
	note := recordHumanContext(&r, nodeID, passedMsg, humanContext)
	decisionReason := "after the node failed"
	if pausedScript {
		decisionReason = "while the run was paused mid-execution"
	}
	decision := fmt.Sprintf("# Pass\n\nManually passed by a human %s.\n", decisionReason)
	if note != "" {
		decision += "\n" + note + "\n"
	}
	appendArtifact(&r, nodeID, n.Attempt, "decision", "decision.md", "text/markdown", []byte(decision))
	e.event(&r, nodeID, "node.passed", passedMsg)
	appendControlTelemetry(&r, nodeID, "node.passed", passedMsg)
	r.CancelRequested = false
	r.PauseRequested = false
	r.Status = "running"
	markRunRelationsRunning(e.repo, r)
	return e.persistControlDecision(runID, r, len(expected) > 0)
}

func (e *Engine) Reject(runID string, req domain.RejectRequest, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if e.executes() && e.workspaceBlocked(r) {
		return fmt.Errorf(lang.Text("run %s 的工作区绑定在 %s:%s，请在绑定实例上打回（或清理该 run 的 workspace 绑定后重试）", "Run %s has its workspace bound to %s:%s. Send work back on that instance, or clear its workspace binding and retry."), runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if err := forbidClosedGongfengIssue(e.repo, r); err != nil {
		return err
	}
	// The guard below only fences human gate decisions on a waiting_approval
	// node. The engine's own failure auto-reject (nodeFailedAt) targets a node
	// that just failed while the pause flag was still pending — its configured
	// rework must route on and let pauseAt park the rerun, instead of being
	// swallowed by the guard.
	if n := r.Nodes[req.NodeID]; r.PauseRequested && n != nil && n.Status == "waiting_approval" && !stalePauseAtGate(r, n) {
		return fmt.Errorf("node is not waiting for approval")
	}
	wf := workflowForRun(e.repo, r)
	target := req.TargetID
	if target == "" {
		for _, n := range wf.Nodes {
			if n.ID == req.NodeID {
				target = n.RejectTo
			}
		}
	}
	if target == "" {
		return errors.New(lang.Text("当前节点没有配置上游返工目标", "This step has no upstream step to send work back to."))
	}
	if r.Nodes[target] == nil {
		return errors.New(lang.Text("找不到打回的目标节点", "The step to send work back to was not found."))
	}
	for _, n := range wf.Nodes {
		if n.ID == req.NodeID && n.MaxReworks > 0 && r.Nodes[target].ReworkCount >= n.MaxReworks {
			return errors.New(lang.Text("已达到返工次数上限，不能再打回", "The rework limit has been reached; work can no longer be sent back."))
		}
	}
	contextNodeID := req.NodeID
	if wf.Squad != nil {
		// Rewinding removes the later turns. Attach the note and its artifact
		// to the attempt that will actually receive the feedback.
		contextNodeID = target
		if n := r.Nodes[req.NodeID]; n == nil || n.Status != "waiting_approval" || r.HasActiveNode() || (target != req.NodeID && !ancestors(wf, req.NodeID)[target]) {
			return fmt.Errorf("请在小队等待审批时选择当前轮或之前的轮次返工")
		}
		rewindSquad(&r, target)
		wf = r.WorkflowSnapshot
	}
	if err := e.guardRoutingRoleDrift(r, target); err != nil {
		return err
	}
	reset := descendants(wf, target)
	reset[target] = true
	if req.NodeID != "" && req.NodeID != target {
		if descendants(wf, req.NodeID)[target] {
			return fmt.Errorf(lang.Text("打回目标 %s 位于当前节点 %s 的下游，只能打回上游节点", "The reject target %s is downstream of step %s; work can only be sent back upstream."), target, req.NodeID)
		}
		reset[req.NodeID] = true
	}
	if !workflowUpstreamSucceeded(wf, r, target) {
		return fmt.Errorf(lang.Text("打回目标 %s 的上游节点尚未完成", "The upstream steps of the reject target %s have not finished."), target)
	}
	markLegacyRoutingReplays(&r, reset)
	overlayLatestNodeBindings(e.repo, &r, reset)
	// The web folds the supplementary context into the reason, so the raw
	// reason of a rejection can outrun run_events.message (a MySQL TEXT
	// column) and fail the whole write. The bounded note the retry event
	// already uses keeps every copy within limits.
	note := recordHumanContext(&r, contextNodeID, req.Reason, req.Context)
	if err := e.planMissingSOPExecutors(&r, reset); err != nil {
		return err
	}
	var stale []string
	interrupted := map[string]bool{}
	for id := range reset {
		if nr := r.Nodes[id]; nr != nil {
			stale = append(stale, nr.ChildRunID)
			if nr.Status == "running" || nr.Status == "pending_input" {
				// A parallel sibling still running inside the reset range: its
				// attempt is abandoned, and the rerun must count as a new attempt
				// rather than continue the interrupted one.
				interrupted[id] = true
			}
			nr.Status = "pending"
			nr.Activity = ""
			nr.ResumeSessionID = ""
			nr.GateResult = nil
			nr.RouteDecision, nr.SkipReason = nil, ""
			nr.Error = ""
			nr.Output = ""
			nr.ChildRunID = ""
			nr.FinishedAt = time.Time{}
			if id == target {
				nr.ReworkCount++
				nr.Feedback = note
			} else {
				nr.Feedback = ""
			}
		}
	}
	e.event(&r, req.NodeID, "gate.rejected", fmt.Sprintf("打回到 %s：%s", target, note))
	appendControlTelemetry(&r, req.NodeID, "gate.rejected", fmt.Sprintf("打回到 %s：%s", target, note))
	r.Status = "running"
	e.cancelLiveChildRuns(stale)
	if err := e.persistControlDecision(runID, r, len(expected) > 0); err != nil {
		return err
	}
	e.cancelNodeExecutions(runID, interrupted)
	return nil
}

// Retry reopens a stopped workflow from a selected
// node while preserving the original run, succeeded upstream nodes, and their
// frozen artifacts. Succeeded runs may already have a cleaned workspace; those
// are revived so the operator can adjust context and replay from a node.
// A manual retry grants exactly one extra attempt when the node has exhausted
// its configured automatic attempts. Empty nodeID resumes from the interrupted node.
func (e *Engine) Retry(runID, nodeID, reason, humanContext string, expected ...NodeExpectation) error {
	return e.RetryContext(context.Background(), runID, nodeID, reason, humanContext, expected...)
}

// RetryContext reuses the caller's workspace lease while restoring a reclaimed run.
func (e *Engine) RetryContext(ctx context.Context, runID, nodeID, reason, humanContext string, expected ...NodeExpectation) error {
	if err := e.retryContext(ctx, runID, nodeID, reason, humanContext, "", expected...); err != nil {
		return err
	}
	e.resumeParentAfterChildRecoveryContext(ctx, runID)
	return nil
}

// ShouldDeferRestoreUntilAdmitted avoids opening a reclaimed checkout for a
// run likely to queue. Execution rechecks the cleanup marker after admission.
func (e *Engine) ShouldDeferRestoreUntilAdmitted(run domain.Run) bool {
	if run.WorkspaceCleanedAt.IsZero() {
		return false
	}
	queued, err := e.repo.RunWouldQueueOnAdmission(run)
	return err == nil && queued
}

// cancelLiveChildRuns stops child LOOP runs whose parent node was reset and no
// longer references them, so they neither keep working nor hold a workspace.
// Callers hold stateMu and Cancel settles through updateRun, which takes it
// too, so the cancellation runs once the caller has released the lock.
func (e *Engine) cancelLiveChildRuns(ids []string) {
	live := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			live = append(live, id)
		}
	}
	if len(live) == 0 {
		return
	}
	go func() {
		for _, id := range live {
			if child, ok := e.repo.RunState(id); ok && isLiveStatus(child.Status) {
				_ = e.Cancel(id)
			}
		}
	}()
}

// resumeParentAfterChildRecovery lets a parent that failed because of this
// child LOOP run continue once the child is retried or passed: the parent
// replays its LOOP node and follows the recovered child instead of starting a
// new one.
func (e *Engine) resumeParentAfterChildRecovery(childID string) {
	e.resumeParentAfterChildRecoveryContext(context.Background(), childID)
}

func (e *Engine) resumeParentAfterChildRecoveryContext(ctx context.Context, childID string) {
	child, ok := e.repo.RunState(childID)
	if !ok {
		return
	}
	parentID := strings.TrimSpace(child.ExecutionContext.ParentRunID)
	nodeID := strings.TrimSpace(child.ExecutionContext.ParentNodeID)
	if parentID == "" || nodeID == "" {
		return
	}
	parent, ok := e.repo.RunState(parentID)
	if !ok || parent.Status != "failed" {
		return
	}
	nr := parent.Nodes[nodeID]
	if nr == nil || nr.ChildRunID != childID || nr.Status != "failed" {
		return
	}
	pointsAtChild := false
	for _, node := range parent.WorkflowSnapshot.Nodes {
		if node.ID == nodeID {
			pointsAtChild = strings.TrimSpace(node.SOPWorkflowID) == child.WorkflowID
		}
	}
	if !pointsAtChild {
		return
	}
	if err := e.retryContext(ctx, parentID, nodeID, "子 LOOP "+childID+" 已恢复，父流程重新接上", "", childID); err != nil {
		log.Printf("resume parent %s after child %s recovery: %v", parentID, childID, err)
		return
	}
	e.resumeParentAfterChildRecoveryContext(ctx, parentID)
}

func (e *Engine) retryContext(ctx context.Context, runID, nodeID, reason, humanContext, keepChildRunID string, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if e.executes() && e.workspaceBlocked(r) {
		return fmt.Errorf(lang.Text("run %s 的工作区绑定在 %s:%s，请在绑定实例上重试（或清理该 run 的 workspace 绑定后重试）", "Run %s has its workspace bound to %s:%s. Retry it on that instance, or clear its workspace binding and retry."), runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if err := forbidClosedGongfengIssue(e.repo, r); err != nil {
		return err
	}
	explicitNode := nodeID != ""
	if nodeID == "" {
		nodeID = resumeNodeID(r)
	}
	if nodeID == "" {
		if allSinksSkippedJoin(r) {
			return errors.New(lang.Text("没有可重试的节点：最后一步因条件汇合规则被跳过，请检查汇合规则，或从产生路由决策的节点重新运行", "No step to retry: the last step was skipped by a join rule. Check the join rule, or rerun from the step that produced the routing decision."))
		}
		return errors.New(lang.Text("没有可重试的节点，请查看运行失败原因，或指定节点重跑", "No step to retry. Check why the run failed, or pick a step to rerun."))
	}
	if r.Nodes[nodeID] == nil {
		return errors.New(lang.Text("找不到要重试的节点", "The step to retry was not found."))
	}
	if len(r.WorkflowSnapshot.Nodes) > 0 {
		found := false
		for _, node := range r.WorkflowSnapshot.Nodes {
			if node.ID == nodeID {
				found = true
				break
			}
		}
		if !found {
			return errors.New(lang.Text("要重试的节点不属于当前 LOOP", "The step to retry is not part of the current LOOP."))
		}
	}
	nodeStatus := r.Nodes[nodeID].Status
	waitingRetry := r.Status == "waiting" && nodeStatus == "waiting_approval"
	replaySucceeded := r.Status == "succeeded"
	if r.Status == "running" || r.HasActiveNode() {
		return errors.New(lang.Text("运行仍在进行中，请等待当前步骤结束或先暂停再重试", "The run is still active; wait for the current step to finish or pause the run before retrying."))
	}
	if r.Status != "waiting" && r.Status != "failed" && r.Status != "cancelled" && !replaySucceeded {
		return errors.New(lang.Text("只有失败、已取消、等待中或已完成运行的决策可以继续", "Only failed, cancelled, waiting, or succeeded replay decisions can be resumed."))
	}
	if explicitNode && !replayUpstreamSucceeded(r, nodeID) {
		return fmt.Errorf(lang.Text("无法重跑节点 %s：上游节点尚未成功", "Cannot replay step %s: an upstream step has not succeeded."), nodeID)
	}
	cleaned := !r.WorkspaceCleanedAt.IsZero()
	if !explicitNode && !replaySucceeded && (r.Status == "cancelled" || cleaned && !e.hasSavedWorkspaceCheckpoint(runID)) {
		return errors.New(lang.Text("运行的工作区已被清理或已安排清理，无法再重试", "The run workspace has been cleaned or is scheduled for cleanup; this run can no longer be retried."))
	}
	rewindSquad(&r, nodeID)
	reset := descendants(r.WorkflowSnapshot, nodeID)
	reset[nodeID] = true
	wholeWorkflow := len(reset) >= len(r.WorkflowSnapshot.Nodes)
	// Revive parallel branches interrupted by cancellation, without treating
	// them as part of the whole-workflow checkout reset.
	var revived []string
	for _, node := range r.WorkflowSnapshot.Nodes {
		if !reset[node.ID] && r.Nodes[node.ID] != nil && r.Nodes[node.ID].Status == "cancelled" {
			revived = append(revived, node.Name)
			reset[node.ID] = true
			for id := range descendants(r.WorkflowSnapshot, node.ID) {
				reset[id] = true
			}
		}
	}
	if err := e.guardRoutingRoleDrift(r, nodeID); err != nil {
		return err
	}
	if err := e.validateExecutionReconnect(r, nodeID); err != nil {
		return err
	}
	deferRestore := e.ShouldDeferRestoreUntilAdmitted(r)
	if cleaned && !deferRestore {
		if err := e.restoreCheckpointBeforeExecution(ctx, r); err != nil {
			return err
		}
		r, _ = e.repo.RunState(runID)
		// The reload above restores the pre-rewind snapshot from storage, so
		// the squad rewind done before the restore is lost. RewindSquad is
		// idempotent; re-apply it so the replay still drops the later squad
		// rounds and the kept round's decision.
		rewindSquad(&r, nodeID)
		if err := e.repo.ResetRunWorkspaceCleanup(runID); err != nil {
			return err
		}
		r.WorkspaceCleanedAt = time.Time{}
		if e.executes() {
			if err := e.releaseRunEnvironment(runID, false); err != nil {
				log.Printf("discard run sandbox %s: %v", runID, err)
			}
			if runtime.MayHaveRunContainer(r.WorkflowSnapshot.SandboxSnapshot) {
				e.sandboxes.DiscardRunContainer(context.Background(), runID)
			}
		}
	}
	for i := range r.WorkflowSnapshot.Nodes {
		n := &r.WorkflowSnapshot.Nodes[i]
		if n.ID == nodeID && n.MaxAttempts <= r.Nodes[nodeID].Attempt {
			n.MaxAttempts = r.Nodes[nodeID].Attempt + 1
		}
	}
	if strings.TrimSpace(reason) == "" {
		if waitingRetry {
			reason = "对话轮次用尽后人工确认重试"
		} else if replaySucceeded || explicitNode {
			// The chatbot's retry card names the failed node without a
			// reason; falling back to "从中断处继续" there would label the
			// event "从指定节点重跑：从中断处继续".
			reason = "从指定节点重跑"
		} else {
			reason = "从中断处继续"
		}
	}
	if e.executes() && !cleaned && !deferRestore && wholeWorkflow {
		// Replaying the whole LOOP against the previous attempt's container
		// inherits whatever that attempt broke or filled up, and the container
		// would otherwise survive until the run finally succeeds. Dropping the
		// handle first releases the workspace flock so the removal is safe;
		// ensureStarted rebuilds a clean container on the next exec.
		if err := e.releaseRunEnvironment(runID, false); err != nil {
			log.Printf("discard run sandbox %s: %v", runID, err)
		}
		if runtime.MayHaveRunContainer(r.WorkflowSnapshot.SandboxSnapshot) {
			e.sandboxes.DiscardRunContainer(context.Background(), runID)
		}
	}
	markLegacyRoutingReplays(&r, reset)
	overlayLatestNodeBindings(e.repo, &r, reset)
	if err := e.planMissingSOPExecutors(&r, reset); err != nil {
		return err
	}
	for _, node := range r.WorkflowSnapshot.Nodes {
		if node.ID == nodeID && isScriptNode(node) {
			humanContext = ""
			break
		}
	}
	note := recordHumanContext(&r, nodeID, reason, humanContext)
	var stale []string
	for id := range reset {
		if nr := r.Nodes[id]; nr != nil {
			if nr.ChildRunID != keepChildRunID {
				stale = append(stale, nr.ChildRunID)
			}
			nr.Status = "pending"
			nr.RouteDecision, nr.SkipReason = nil, ""
			nr.Error = ""
			nr.Output = ""
			nr.ChildRunID = ""
			if id == nodeID {
				nr.ChildRunID = keepChildRunID
			}
			nr.FinishedAt = time.Time{}
			if id == nodeID {
				nr.Feedback = note
			} else {
				nr.Feedback = ""
			}
		}
	}
	retryLabel := "从中断处继续"
	if explicitNode {
		retryLabel = "从指定节点重跑"
	}
	e.event(&r, nodeID, "node.retry_requested", labelRetryMessage(retryLabel, note))
	if len(revived) > 0 {
		e.event(&r, "", "node.retry_requested", "一并恢复被取消的并行分支："+strings.Join(revived, "、"))
	}
	appendControlTelemetry(&r, nodeID, "node.retry_requested", labelRetryMessage(retryLabel, reason))
	r.CancelRequested = false
	r.PauseRequested = false
	r.Status = "running"
	if issueID := r.ExecutionContext.IssueID; issueID != "" {
		if issue, found := e.repo.Issue(issueID); found && issue.Status != "done" && issue.Status != "closed" {
			issue.Status = "in_progress"
			issue.UpdatedAt = time.Now().UTC()
			_ = e.repo.PutIssue(issue)
		}
	}
	if taskID := r.ExecutionContext.TaskID; taskID != "" {
		if task, found := e.repo.Task(taskID); found {
			task.Status = "running"
			task.UpdatedAt = time.Now().UTC()
			_ = e.repo.PutTask(task)
		}
	}
	e.cancelLiveChildRuns(stale)
	return e.persistControlDecision(runID, r, len(expected) > 0)
}

func allSinksSkippedJoin(r domain.Run) bool {
	if r.Status != "failed" || len(r.WorkflowSnapshot.Nodes) == 0 {
		return false
	}
	wf := workflowForRun(nil, r)
	return allRoutingFinished(wf, r) && !allSucceeded(wf, r)
}

// labelRetryMessage prefixes a retry note with how the run was resumed. The
// web and chatbot send that same wording as the reason, and Retry falls back
// to it when none is given, so a note that already opens with the label is
// kept as is rather than reading "从中断处继续：从中断处继续".
func labelRetryMessage(label, note string) string {
	note = strings.TrimSpace(note)
	if note == label || strings.HasPrefix(note, label+"\n") {
		return note
	}
	return label + "：" + note
}

// ResumePaused continues every node interrupted by an operator pause. It is a
// separate operation from Retry so ordinary approval gates remain untouched.
// Child LOOP runs paused together with the parent are resumed with it.
// Children resume immediately when the parent still holds its slot. After
// idle reclaim, the parent resumes them once it is admitted again.
func (e *Engine) ResumePaused(runID, humanContext string, expected ...NodeExpectation) error {
	return e.ResumePausedContext(context.Background(), runID, humanContext, expected...)
}

// ResumePausedContext retains workspace ownership while restoring a paused LOOP.
func (e *Engine) ResumePausedContext(ctx context.Context, runID, humanContext string, expected ...NodeExpectation) error {
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if r.Status == "waiting" && r.PauseRequested {
		for _, nr := range r.Nodes {
			if !isUserPausedNode(nr) || nr.ChildRunID == "" {
				continue
			}
			child, ok := e.repo.RunState(nr.ChildRunID)
			if !ok || !child.PauseRequested {
				continue
			}
			switch child.Status {
			case "running":
				return fmt.Errorf(lang.Text("子 LOOP %s 仍在停止当前任务，请稍后再继续", "Child LOOP %s is still stopping its current task; resume a little later."), child.ID)
			case "waiting":
				if !resumeChildrenAfterAdmission(r) {
					if err := e.ResumePausedContext(ctx, child.ID, humanContext); err != nil {
						return fmt.Errorf(lang.Text("继续子 LOOP %s：%w", "Resume child LOOP %s: %w"), child.ID, err)
					}
				}
			}
		}
	}
	if !e.ShouldDeferRestoreUntilAdmitted(r) {
		if err := e.RestoreConversationWorkspaceIfNeeded(ctx, runID); err != nil {
			return err
		}
	}
	return e.resumePaused(runID, humanContext, expected...)
}

func resumeChildrenAfterAdmission(run domain.Run) bool {
	return run.AdmissionState == "released" || run.AdmissionState == "unstarted" || !run.WorkspaceCleanedAt.IsZero()
}

const resumePausedChildActivity = "等待继续子 LOOP"

// legacyResumePausedChildActivity is the same marker stored before the LOOP
// rename. A parent paused on that build still resumes its child.
const legacyResumePausedChildActivity = "等待继续子 SOP"

func isResumePausedChildActivity(activity string) bool {
	return activity == resumePausedChildActivity || activity == legacyResumePausedChildActivity
}

// childRunIDs lists the child LOOP runs referenced by the run's LOOP nodes.
func childRunIDs(r domain.Run) []string {
	ids := make([]string, 0)
	for _, nr := range r.Nodes {
		if nr != nil && nr.ChildRunID != "" {
			ids = append(ids, nr.ChildRunID)
		}
	}
	sort.Strings(ids)
	return ids
}

func (e *Engine) resumePaused(runID, humanContext string, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	lang := locale.Language(r.ExecutionContext.Language)
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	if r.Status != "waiting" || !r.PauseRequested {
		return errors.New(lang.Text("运行当前未暂停", "The run is not paused."))
	}
	if e.executes() && e.workspaceBlocked(r) {
		return fmt.Errorf(lang.Text("run %s 的工作区绑定在 %s:%s，请在绑定实例上继续", "Run %s has its workspace bound to %s:%s. Resume it on that instance."), runID, r.WorkspaceHost, r.WorkspaceRoot)
	}
	activeRunnerTasks, err := e.repo.ActiveRunnerTasksForRun(runID)
	if err != nil {
		return fmt.Errorf("check runner tasks: %w", err)
	}
	if len(activeRunnerTasks) > 0 {
		return errors.New(lang.Text("执行机器仍在停止当前任务，请等待远端进程退出后再继续", "The execution machine is still stopping the current task; wait for the remote process to exit, then resume."))
	}
	paused := pauseCheckpoints(r)
	if len(paused) == 0 {
		// A pause flag left on a run parked at an ordinary human gate is stale:
		// the pause raced with the gate (or outlived a crash window), and the
		// gate already stops the run at a human decision. Drop the flag so the
		// decision becomes available again — resume must not approve the gate.
		if !r.CancelRequested && parkedAtOrdinaryGate(r) {
			r.PauseRequested = false
			e.event(&r, "", "run.resumed", "已解除暂停：运行仍在等待人工确认")
			appendControlTelemetry(&r, "", "run.resumed", "已解除暂停：运行仍在等待人工确认")
			if err := e.repo.PutRunAtRevision(r, r.Revision); err != nil {
				return err
			}
			e.publish(runID)
			return nil
		}
		// Pause can land after the active step has already finished: the last
		// node succeeded and the scheduler exited, or group collaboration was
		// already idle. The pause flag is set, but no node is parked at
		// waiting_approval. Continue that graph instead of failing. Ordinary
		// human gates stay blocked — they are not a pause checkpoint.
		resumed, err := resumeUnpausedGraph(&r)
		if err != nil {
			return err
		}
		if !resumed {
			return errors.New(lang.Text("找不到暂停的节点", "No paused step was found."))
		}
		if e.executes() && r.Status == "running" {
			r, err = e.acquireLease(r)
			if err != nil {
				return err
			}
			defer e.releaseStoppedControlLease(r)
		}
		message := lang.Text("人工确认直接继续运行", "Continued by a human without extra input")
		if r.IsWorkspace() && r.Status == "waiting" {
			message = lang.Text("继续自由协作", "Resumed free collaboration")
		}
		e.event(&r, "", "run.resumed", message)
		appendControlTelemetry(&r, "", "run.resumed", message)
		if r.Status == "running" {
			markRunRelationsRunning(e.repo, r)
		}
		return e.persistControlDecision(runID, r, len(expected) > 0)
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	sort.Strings(paused)
	nodes := make(map[string]domain.WorkflowNode, len(r.WorkflowSnapshot.Nodes))
	for _, node := range r.WorkflowSnapshot.Nodes {
		nodes[node.ID] = node
	}
	firstAgent := ""
	for _, id := range paused {
		if !isScriptNode(nodes[id]) {
			firstAgent = id
			break
		}
	}
	note := ""
	if firstAgent != "" && strings.TrimSpace(humanContext) != "" {
		note = recordHumanContext(&r, firstAgent, "", humanContext)
	}
	for _, id := range paused {
		nr := r.Nodes[id]
		restoredFeedback := ""
		if nr.Status == "pending" && nr.Activity == "切回 SOP，等待继续" {
			restoredFeedback = nr.Feedback
		}
		nr.Status = "pending"
		nr.Error = ""
		nr.Activity = ""
		if nr.ChildRunID != "" && resumeChildrenAfterAdmission(r) {
			nr.Activity = resumePausedChildActivity
		}
		nr.FinishedAt = time.Time{}
		nr.Feedback = ""
		nr.ResumeSessionID = ""
		if !isScriptNode(nodes[id]) {
			nr.Feedback = strings.TrimSpace(restoredFeedback + "\n" + note)
			nr.ResumeSessionID = strings.TrimSpace(nr.SessionID)
		}
	}
	r.CancelRequested = false
	r.PauseRequested = false
	r.Status = "running"
	message := lang.Text("人工确认直接继续运行", "Continued by a human without extra input")
	if note != "" {
		message = lang.Text("人工补充信息后继续运行", "Continued with extra human input")
	}
	e.event(&r, paused[0], "run.resumed", message)
	appendControlTelemetry(&r, paused[0], "run.resumed", message)
	markRunRelationsRunning(e.repo, r)
	return e.persistControlDecision(runID, r, len(expected) > 0)
}

// RefreshRunSOP replaces a stopped Run's frozen graph with the latest
// published LOOP. Completed nodes with the same ID keep their outcomes, new
// nodes start pending, and the already materialised sandbox stays frozen.
func (e *Engine) RefreshRunSOP(runID string) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	if r.WorkflowSnapshot.Squad != nil {
		return fmt.Errorf("小队采用本次运行的成员名单")
	}
	if r.Status == "running" || r.HasActiveNode() || (r.Status != "waiting" && !domain.TerminalRunStatus(r.Status)) {
		return errors.New(locale.Language(r.ExecutionContext.Language).Text("只有已停止的运行可以更新其 LOOP", "Only a stopped run can update its LOOP."))
	}
	if e.executes() {
		var err error
		r, err = e.acquireLease(r)
		if err != nil {
			return err
		}
		defer e.releaseStoppedControlLease(r)
	}
	latest, ok := latestWorkflowDefinition(e.repo, r.WorkflowID)
	if !ok {
		return fmt.Errorf("workflow not found")
	}
	previousVersion, previousRevision := r.WorkflowSnapshot.Version, r.WorkflowSnapshot.Revision
	if previousVersion == latest.Version && previousRevision == latest.Revision {
		return nil
	}
	if locked, err := frozenEvolutionSnapshot(e.repo, &r); err != nil {
		return fmt.Errorf("cannot verify the pinned LOOP version: %w", err)
	} else if locked {
		return fmt.Errorf("%s", locale.Language(r.ExecutionContext.Language).Text("本次流程版本用于回放或发布评测，不能中途替换。请用新版发起新运行。", "This LOOP version is pinned for evaluation. Start a new run to use the latest version."))
	}
	// A route decision refers to edges in the frozen snapshot. Replacing that
	// graph while preserving completed nodes could activate the wrong branch.
	for _, nr := range r.Nodes {
		if nr != nil && nr.RouteDecision != nil {
			return fmt.Errorf("cannot refresh SOP after a routing decision; start a new run")
		}
	}
	// An Agent can be waiting for approval after it has submitted a route value
	// but before the decision is materialised. Treat that pending value exactly
	// like a committed decision: refreshing the graph would otherwise let the
	// old value select a different target in the new SOP. An approval without a
	// route value only has to stay refreshable while the new SOP asks it for no
	// decision — that is the escape hatch for a wrong conditional edge found
	// while the gate waits. If the new SOP does expect a decision there, the
	// attempt never produced one and approving it could only fail, so the
	// refresh must not hand the gate an unanswerable question. A waiting node
	// reaches this state either through an Agent human decision or through a
	// required manual role gate after pass, and both rebuild the decision the
	// same way, so neither outcome is filtered out here.
	//
	// `waiting_approval` also records an operator pause, which is a different
	// thing: resuming that node re-executes it from scratch, so it produces a
	// fresh route against whatever graph is frozen by then and has no stale
	// intent to protect. Skipping those nodes keeps a paused routing script
	// refreshable after a SOP update instead of forcing a new run.
	conditionalSources := map[string]bool{}
	for _, edge := range r.WorkflowSnapshot.Edges {
		if edge.Condition != nil {
			conditionalSources[edge.Source] = true
		}
	}
	latestConditionalSources := map[string]bool{}
	for _, edge := range latest.Edges {
		if edge.Condition != nil {
			latestConditionalSources[edge.Source] = true
		}
	}
	for _, node := range r.WorkflowSnapshot.Nodes {
		nr := r.Nodes[node.ID]
		if nr == nil || nr.Status != "waiting_approval" || nr.RouteDecision != nil || isUserPausedNode(nr) {
			continue
		}
		var pending domain.RouteValues
		if nr.GateResult != nil {
			pending = nr.GateResult.Route
		}
		if len(pending) > 0 {
			// A submitted value refers to the graph that was frozen when it was
			// produced. Either graph carrying conditions means the swap could keep
			// a stale intent or silently select a branch in the new one, so both
			// sides are checked here.
			if conditionalSources[node.ID] || latestConditionalSources[node.ID] {
				return fmt.Errorf("节点 %s 存在待处理的路由决策，不能刷新 SOP；请先审批原 SOP 或重新开始运行", node.ID)
			}
			continue
		}
		if latestConditionalSources[node.ID] {
			return fmt.Errorf("节点 %s 正在等待人工确认，但新版 SOP 为它新增了条件分支；请先按原版 SOP 审批，或重新开始运行", node.ID)
		}
	}
	// A graph/role update must not silently replace the environment underneath
	// an existing workspace. A new Run will pick up the latest sandbox asset.
	latest.SandboxProfileID = r.WorkflowSnapshot.SandboxProfileID
	latest.AutoSelectSandbox = r.WorkflowSnapshot.AutoSelectSandbox
	latest.SandboxSnapshot = r.WorkflowSnapshot.SandboxSnapshot
	latest, err := configureBaselineAlignCLI(latest)
	if err != nil {
		return err
	}
	latest, err = domain.AttachPreviewBuild(latest)
	if err != nil {
		return err
	}
	// The refreshed graph keeps the run's checkout, so it may not bind elsewhere.
	bound := r.ExecutionContext
	bound.WorkflowRunnerPinned = true
	if err := e.applyWorkflowRunnerBinding(latest, &bound); err != nil {
		return err
	}
	if nodeID := missingRouteDecision(latest, r); nodeID != "" {
		return fmt.Errorf("无法刷新 SOP：已完成的节点「%s」在新版 SOP 中需要路由决策，请创建新 Run 或调整 SOP", nodeID)
	}
	if latest.ExecutorDefaults, err = e.refreshedSOPExecutors(r, latest); err != nil {
		return err
	}
	for _, node := range latest.Nodes {
		if r.Nodes[node.ID] == nil {
			r.Nodes[node.ID] = &domain.NodeRun{NodeID: node.ID, Status: "pending"}
		}
	}
	latest.RoutingRoleFingerprints = captureRoutingRoleFingerprints(e.repo, latest)
	r.WorkflowSnapshot = latest
	message := fmt.Sprintf("已更新为最新 LOOP：v%d #%d → v%d #%d（保留当前运行环境）", previousVersion, previousRevision, latest.Version, latest.Revision)
	e.event(&r, "", "run.workflow_refreshed", message)
	appendControlTelemetry(&r, "", "run.workflow_refreshed", message)
	if err := e.repo.PutRun(r); err != nil {
		return err
	}
	e.publish(runID)
	return nil
}

// refreshedSOPExecutors plans the executors of the latest LOOP for a run that
// switches to it. A stored LOOP carries no executor choices: the run start
// plans them from the responsible user's defaults, so the refreshed snapshot
// needs the same plan or its built-in roles fall back to their CodeBuddy pin.
// A node keeps the choice the run already made while its role binding is
// unchanged, so updating the LOOP does not move work to another executor.
func (e *Engine) refreshedSOPExecutors(r domain.Run, latest domain.WorkflowDefinition) (map[string]domain.AssistantDefaults, error) {
	if r.ExecutionContext.ResponsibleUserID <= 0 {
		return nil, nil
	}
	planned, _, err := e.planSOPExecutors(latest, r.ExecutionContext, false)
	if err != nil {
		return nil, err
	}
	previous := make(map[string]domain.WorkflowNode, len(r.WorkflowSnapshot.Nodes))
	for _, node := range r.WorkflowSnapshot.Nodes {
		previous[node.ID] = node
	}
	for _, node := range latest.Nodes {
		choice, kept := r.WorkflowSnapshot.ExecutorDefaults[node.ID]
		before, existed := previous[node.ID]
		if _, follows := planned[node.ID]; follows && kept && existed && before.AgentID == node.AgentID && before.ExecutorID == node.ExecutorID {
			planned[node.ID] = choice
		}
	}
	return planned, nil
}

func isUserPausedNode(nr *domain.NodeRun) bool {
	if nr == nil || nr.Status != "waiting_approval" {
		return false
	}
	activity := strings.ToLower(nr.Activity)
	return strings.Contains(nr.Activity, "用户暂停") || strings.Contains(activity, "paused by user")
}

// pauseCheckpoints lists the nodes the resume flow treats as pause landing
// points: nodes parked by a user pause, plus a pending restored-SOP
// checkpoint. Ordinary human gates are deliberately absent — a gate is a
// decision point, not a pause checkpoint.
func pauseCheckpoints(r domain.Run) []string {
	paused := make([]string, 0)
	for id, nr := range r.Nodes {
		if isUserPausedNode(nr) {
			paused = append(paused, id)
		}
	}
	// Returning from group mode deliberately leaves a pending LOOP node,
	// rather than an interrupted worker. Recognize that explicit checkpoint,
	// including records created before this fix, without treating ordinary
	// human gates as checkpoints.
	if len(paused) == 0 && !r.IsWorkspace() {
		for i := len(r.Events) - 1; i >= 0; i-- {
			ev := r.Events[i]
			if ev.Type == "group.sop_restored" {
				if nr := r.Nodes[ev.NodeID]; nr != nil && nr.Status == "pending" && nr.Activity == "切回 SOP，等待继续" && replayUpstreamSucceeded(r, ev.NodeID) {
					paused = append(paused, ev.NodeID)
				}
				break
			}
		}
	}
	return paused
}

// parkedAtOrdinaryGate reports whether the run is stopped at a waiting human
// decision that is not a pause checkpoint: an ordinary gate (or a similar
// waiting_approval node) with nothing a pause could still interrupt. A pause
// landing in that state is superseded by the gate — keeping the flag set would
// block the very decision the gate is waiting for.
func parkedAtOrdinaryGate(r domain.Run) bool {
	return !r.HasActiveNode() && hasWaiting(r.WorkflowSnapshot, r) && len(pauseCheckpoints(r)) == 0
}

// stalePauseAtGate reports whether a pending pause flag must not block
// approving node n. A pause that parked a checkpoint anywhere keeps the gate
// closed: resume (or Pass for scripts) is that checkpoint's designated
// continuation. A flag with no checkpoint left behind only raced with the
// gate; the approval must go through and clear it, mirroring Reject.
func stalePauseAtGate(r domain.Run, n *domain.NodeRun) bool {
	if !r.PauseRequested || r.CancelRequested {
		return false
	}
	if r.Status != "running" && r.Status != "waiting" {
		return false
	}
	return !isUserPausedNode(n) && parkedAtOrdinaryGate(r)
}

// resumeUnpausedGraph clears a pause that did not interrupt a node.
// A human gate still blocks: resume must not approve it. Otherwise a finished
// LOOP goes back to the scheduler so it can settle, pending work continues,
// and an idle group returns to waiting for the next task.
func resumeUnpausedGraph(r *domain.Run) (bool, error) {
	if r == nil {
		return false, fmt.Errorf("run not found")
	}
	wf := r.WorkflowSnapshot
	if hasWaiting(wf, *r) {
		return false, nil
	}
	for _, n := range wf.Nodes {
		if r.Nodes[n.ID] == nil {
			return false, nil
		}
	}
	ready := readyNodes(wf, *r)
	r.CancelRequested = false
	r.PauseRequested = false
	if r.IsWorkspace() && len(ready) == 0 {
		r.Status = "waiting"
		return true, nil
	}
	if len(ready) > 0 || allSucceeded(wf, *r) || hasFailed(wf, *r) {
		r.Status = "running"
		return true, nil
	}
	return false, nil
}

func isScriptNode(node domain.WorkflowNode) bool {
	return node.Type == "script" || node.Type == "command"
}

// markRunRelationsRunning brings a run's requirement and task back to running.
// The requirement keeps pointing at its newest lane: a lane that merely
// resumes must not take the link back from a newer one dispatched since.
func markRunRelationsRunning(st *repo.Store, r domain.Run) {
	if issueID := r.ExecutionContext.IssueID; issueID != "" {
		if issue, found := st.Issue(issueID); found && issue.Status != "done" && issue.Status != "closed" {
			if issue.Status != "in_progress" || issue.LatestTaskID == "" {
				issue.Status = "in_progress"
				issue.UpdatedAt = time.Now().UTC()
				_ = st.PutIssue(issue)
			}
		}
	}
	if taskID := r.ExecutionContext.TaskID; taskID != "" {
		if task, found := st.Task(taskID); found && task.Status != "running" {
			task.Status = "running"
			task.UpdatedAt = time.Now().UTC()
			_ = st.PutTask(task)
		}
	}
}

func (e *Engine) DeclineRetry(runID, nodeID string, expected ...NodeExpectation) error {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	r, ok := e.repo.RunState(runID)
	if !ok {
		return runNotFoundError()
	}
	if err := checkNodeExpectation(r, expected); err != nil {
		return err
	}
	n := r.Nodes[nodeID]
	if n == nil || n.Status != "waiting_approval" || domain.TerminalRunStatus(r.Status) || r.CancelRequested {
		return errors.New(locale.Language(r.ExecutionContext.Language).Text("该节点不需要选择是否重试", "This step is not waiting for a retry decision."))
	}
	n.Status = "failed"
	if strings.TrimSpace(n.Error) == "" {
		n.Error = "对话轮次用尽，人工选择不重试"
	}
	n.Activity = "人工选择不重试"
	n.FinishedAt = time.Now().UTC()
	e.event(&r, nodeID, "agent.turns.declined", "人工选择不重试本节点")
	appendControlTelemetry(&r, nodeID, "agent.turns.declined", "人工选择不重试本节点")
	// Declining settles only this branch, like an ordinary node failure. While
	// a parallel sibling is still executing or parked on its own gate, the run
	// stays live and fails once that sibling settles (finishAtReason applies
	// the same rule); failing it here would strand the sibling inside a
	// terminal run.
	if !hasActiveNode(r) {
		r.Status = "failed"
	}
	var err error
	if len(expected) > 0 {
		err = e.repo.PutRunAtRevision(r, r.Revision)
	} else {
		err = e.repo.PutRun(r)
	}
	if err != nil {
		return err
	}
	e.publish(runID)
	return nil
}

func overlayLatestNodeBindings(st *repo.Store, r *domain.Run, nodeIDs map[string]bool) {
	if st == nil || r == nil || r.WorkflowSnapshot.Squad != nil || len(nodeIDs) == 0 {
		return
	}
	// Automatic refresh is optional. On a pin lookup failure prefer the
	// known snapshot to introducing unreviewed changes during rework.
	if locked, err := frozenEvolutionSnapshot(st, r); err != nil || locked {
		return
	}
	// A frozen artifact condition resolves a contract by name, so pair this node
	// with a newer role and the agent may write the renamed artifact while the
	// edge still looks for the old one and quietly takes the default branch. The
	// whole binding stays frozen for such a node: role, executor, prompt and
	// contract have to move together to stay coherent. Other nodes in the same
	// conditional workflow keep refreshing, and a workflow without artifact
	// conditions keeps the historical overlay.
	frozenNodes := frozenArtifactContractSources(r.WorkflowSnapshot)
	latest, ok := latestWorkflowDefinition(st, r.WorkflowID)
	if !ok {
		return
	}
	byID := map[string]domain.WorkflowNode{}
	for _, n := range latest.Nodes {
		byID[n.ID] = n
	}
	for i := range r.WorkflowSnapshot.Nodes {
		n := &r.WorkflowSnapshot.Nodes[i]
		if !nodeIDs[n.ID] || frozenNodes[n.ID] {
			continue
		}
		src, ok := byID[n.ID]
		if !ok {
			continue
		}
		if n.AgentID != src.AgentID || n.ExecutorID != src.ExecutorID {
			delete(r.WorkflowSnapshot.ExecutorDefaults, n.ID)
		}
		n.AgentID, n.ExecutorID = src.AgentID, src.ExecutorID
		n.NodePrompt = src.NodePrompt
		n.ArtifactOutputs = src.ArtifactOutputs
		n.OnFailure, n.RejectTo = src.OnFailure, src.RejectTo
		n.RetryStrategy, n.CarryOver = src.RetryStrategy, src.CarryOver
		if src.MaxAttempts > n.MaxAttempts {
			n.MaxAttempts = src.MaxAttempts
		}
		if src.MaxReworks > n.MaxReworks {
			n.MaxReworks = src.MaxReworks
		}
	}
	// A frozen binding keeps part of the snapshot on its old revision, so the
	// version stamp must not claim the graph is fully up to date: RefreshRunSOP
	// treats an equal version as "nothing to do" and would leave the frozen
	// binding behind for good.
	if len(frozenNodes) == 0 && latest.Version > r.WorkflowSnapshot.Version {
		r.WorkflowSnapshot.Version = latest.Version
	}
}

// planMissingSOPExecutors plans the executor of each node about to run again
// that has no executor choice, the way the run start plans it: a node the
// latest LOOP binds to another role lost the old role's choice, and runs
// started before built-in roles were recognised in every LOOP never got one.
// Without it a built-in role falls back to its CodeBuddy pin.
func (e *Engine) planMissingSOPExecutors(r *domain.Run, nodeIDs map[string]bool) error {
	if len(nodeIDs) == 0 || r.ExecutionContext.ResponsibleUserID <= 0 {
		return nil
	}
	planned, _, err := e.planSOPExecutors(r.WorkflowSnapshot, r.ExecutionContext, false)
	if err != nil {
		return err
	}
	for id := range nodeIDs {
		choice, follows := planned[id]
		if _, chosen := r.WorkflowSnapshot.ExecutorDefaults[id]; !follows || chosen {
			continue
		}
		if r.WorkflowSnapshot.ExecutorDefaults == nil {
			r.WorkflowSnapshot.ExecutorDefaults = map[string]domain.AssistantDefaults{}
		}
		r.WorkflowSnapshot.ExecutorDefaults[id] = choice
	}
	return nil
}

// frozenArtifactContractSources lists the nodes whose artifact contracts an
// edge condition resolves by name at run time. Their whole binding is frozen so
// the contract cannot drift away from the role that produces it.
func frozenArtifactContractSources(wf domain.WorkflowDefinition) map[string]bool {
	frozen := map[string]bool{}
	for _, edge := range wf.Edges {
		if edge.Condition != nil && edge.Condition.Type == "artifact" {
			frozen[edge.Source] = true
		}
	}
	return frozen
}

func resumeNodeID(r domain.Run) string {
	wf := r.WorkflowSnapshot
	order := make([]string, 0, len(wf.Nodes))
	for _, n := range wf.Nodes {
		order = append(order, n.ID)
	}
	if len(order) == 0 {
		for id := range r.Nodes {
			order = append(order, id)
		}
	}
	for _, id := range order {
		if nr := r.Nodes[id]; nr != nil && (nr.Status == "cancelled" || nr.Status == "failed") {
			return id
		}
	}
	ready := readyNodes(wf, r)
	if len(ready) > 0 {
		return ready[0].ID
	}
	// 兜底：选第一个尚未成功且不是 skipped 的节点（例如取消/中断后仍停留在
	// running 的节点）。skipped 是条件路由或汇合规则的终态，重试它不会改变
	// 上游路由决策，只会再次得到 skipped，因而不能作为重试起点。
	for _, id := range order {
		if nr := r.Nodes[id]; nr != nil && nr.Status != "succeeded" && nr.Status != "skipped" {
			return id
		}
	}
	return ""
}
