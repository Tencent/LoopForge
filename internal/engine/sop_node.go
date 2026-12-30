package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

const maxSOPNesting = 6

var errSOPArtifactWrite = errors.New("保存子 LOOP 产物失败")
var errSOPHandoffRead = errors.New("读取子 LOOP 产物失败")

type sopArtifactError struct {
	kind  error
	msg   string
	cause error
}

func (e sopArtifactError) Error() string {
	if e.cause == nil {
		return e.msg
	}
	return e.msg + ": " + e.cause.Error()
}

func (e sopArtifactError) Unwrap() error        { return e.cause }
func (e sopArtifactError) Is(target error) bool { return target == e.kind }

// A failed setup or handoff says nothing about the outcome of an existing
// child. Automatic retry and upstream rework would both clear its binding.
type sopBindingError struct{ error }

func (e sopBindingError) Unwrap() error { return e.error }

func isSOPBindingError(err error) bool {
	var binding sopBindingError
	return errors.As(err, &binding)
}

// These aggregate reads return false for both absence and storage errors.
// Retry only the read, never a start, resume or other control decision.
func readSOPState[T any](ctx context.Context, id string, load func(string) (T, bool)) (T, bool) {
	for attempt := 1; ; attempt++ {
		state, ok := load(id)
		if ok || attempt == 3 {
			return state, ok
		}
		select {
		case <-ctx.Done():
			return state, false
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (e *Engine) executeSOPNode(ctx context.Context, runID string, wf domain.WorkflowDefinition, node domain.WorkflowNode, attempt, generation int) {
	fail := func(err error) {
		if err == nil {
			return
		}
		if ctx.Err() != nil {
			return
		}
		e.nodeFailedAt(runID, node, attempt, generation, err, nodeRejects(node) && !isSOPBindingError(err))
	}
	keepChild := func(err error) { fail(sopBindingError{err}) }
	parent, ok := readSOPState(ctx, runID, e.repo.RunState)
	if !ok {
		keepChild(fmt.Errorf("could not read parent run %s", runID))
		return
	}
	setupFailed := fail
	if nr := parent.Nodes[node.ID]; nr != nil && nr.ChildRunID != "" {
		setupFailed = keepChild
	}
	lang := locale.Language(parent.ExecutionContext.Language)
	childID := strings.TrimSpace(node.SOPWorkflowID)
	if childID == "" {
		setupFailed(errors.New(lang.Text("LOOP 节点未选择要跑的流程", "Select a child LOOP for this node.")))
		return
	}
	if err := e.guardSOPCycle(parent, childID); err != nil {
		setupFailed(err)
		return
	}
	childWorkflow, found := readSOPState(ctx, childID, e.repo.Workflow)
	if !found {
		setupFailed(fmt.Errorf(lang.Text("LOOP 流程 %q 不存在", "Child LOOP %q was not found."), childID))
		return
	}
	parentProject := strings.TrimSpace(parent.ExecutionContext.ProjectID)
	if parentProject == "" {
		parentProject = strings.TrimSpace(parent.WorkflowSnapshot.ProjectID)
	}
	if !nestedLOOPVisibleFor(childWorkflow, parent.WorkflowSnapshot, parentProject) {
		setupFailed(errors.New(lang.Text("只能在当前项目运行其私有 LOOP", "Run private LOOPs only in their own project.")))
		return
	}
	// A LOOP node does not acquire a sandbox itself. Restore the checkout
	// before its child can start in it.
	if !parent.WorkspaceCleanedAt.IsZero() {
		if err := e.restoreCheckpointForExecution(ctx, parent, nil); err != nil {
			setupFailed(err)
			return
		}
	}
	var child domain.Run
	if nr := parent.Nodes[node.ID]; nr != nil && nr.ChildRunID != "" {
		// A deploy, pause or lease takeover interrupted the parent while its
		// child kept going (or finished); keep following that child, including
		// its outcome, instead of starting the LOOP over. Reset paths that want a
		// fresh child clear ChildRunID.
		prev, err := e.repo.ReadChildRunBinding(ctx, nr.ChildRunID)
		// A read error is not evidence that the old child disappeared. Keep
		// this attempt attached until the query recovers or the worker stops.
		const firstRetry = 200 * time.Millisecond
		for delay := firstRetry; err != nil; delay = min(2*delay, 2*time.Second) {
			if delay == firstRetry && ctx.Err() == nil {
				log.Printf("cannot reattach child LOOP %s, retrying: %v", nr.ChildRunID, err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			prev, err = e.repo.ReadChildRunBinding(ctx, nr.ChildRunID)
		}
		if ctx.Err() != nil {
			return
		}
		if prev.WorkflowID == childID {
			child = prev
		} else if isLiveStatus(prev.Status) {
			// The node was re-pointed to another LOOP (RefreshRunSOP); the old
			// child's work does not belong to this node any more.
			_ = e.Cancel(prev.ID)
		}
	}
	if child.ID == "" {
		// A pool run binds its execution machine at its first non-LOOP node.
		// Bind it now so the child inherits the machine holding the shared
		// checkout instead of picking its own.
		bound, err := e.bindPoolRunner(ctx, parent, node.ID)
		if err != nil {
			fail(err)
			return
		}
		parent = bound
		childInput := sopChildInput(parent, node)
		exec := parent.ExecutionContext
		exec.ParentRunID = parent.ID
		exec.ParentNodeID = node.ID
		// The child works in the parent's checkout, so its code changes are
		// there when the parent continues; nothing goes through the remote.
		exec.WorkspaceRunID = workspaceRunID(parent)
		exec.RunID = ""
		exec.TraceID = parent.ExecutionContext.TraceID
		started, err := e.StartWithRepositories(ctx, childID, childInput, parent.RepositoryContexts(), exec)
		if err != nil {
			fail(fmt.Errorf(lang.Text("启动子 LOOP：%w", "Start the child LOOP: %w"), err))
			return
		}
		child = started
		e.updateRun(runID, func(r *domain.Run) {
			if nr := r.Nodes[node.ID]; nr != nil {
				nr.ChildRunID = child.ID
				nr.Activity = lang.Text("正在执行子 LOOP ", "Running child LOOP ") + childID
			}
			e.event(r, node.ID, "sop.started", node.Name+lang.Text(" 启动子流程 ", " started child LOOP ")+childID)
		})
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "orchestration", Name: "sop.child.started", Phase: "start",
			Message:    lang.Text("子 LOOP 已启动", "Child LOOP started."),
			Attributes: map[string]any{"childRunId": child.ID, "sopWorkflowId": childID},
		})
	} else {
		if nr := parent.Nodes[node.ID]; nr != nil && isResumePausedChildActivity(nr.Activity) && child.Status == "waiting" && child.PauseRequested {
			if err := e.ResumePausedContext(ctx, child.ID, nr.Feedback); err != nil {
				keepChild(fmt.Errorf(lang.Text("继续子 LOOP %s：%w", "Resume child LOOP %s: %w"), child.ID, err))
				return
			}
		}
		e.updateRun(runID, func(r *domain.Run) {
			if nr := r.Nodes[node.ID]; nr != nil {
				nr.Activity = lang.Text("正在执行子 LOOP ", "Running child LOOP ") + childID
			}
		})
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "orchestration", Name: "sop.child.reattached", Phase: "start",
			Message:    lang.Text("重新接上仍在运行的子 LOOP", "Reattached to the running child LOOP."),
			Attributes: map[string]any{"childRunId": child.ID, "sopWorkflowId": childID},
		})
	}
	finished, err := e.waitChildRun(ctx, runID, child.ID, lang)
	if err != nil {
		fail(err)
		return
	}
	if finished.Status != "succeeded" {
		cause := fmt.Errorf(lang.Text("子 LOOP %s %s：%s", "Child LOOP %s finished with status %s: %s."), childID, finished.Status, childFailureDetail(finished, lang))
		if finished.Status == "failed" {
			cause = e.sopFailure(ctx, cause, finished.ID, node, attempt, lang)
		}
		fail(cause)
		return
	}
	imported, err := importChildArtifacts(parent.ID, node, attempt, finished, lang)
	if err != nil {
		fail(err)
		return
	}
	applied := false
	err = e.updateNodeOutcome(runID, node, func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if !shouldCommitNodeOutcome(*r, nr, generation, attempt, true) {
			return
		}
		applied = true
		nr.ChildRunID = finished.ID
		r.Artifacts = append(r.Artifacts, imported...)
		nr.Output = fmt.Sprintf(lang.Text("子 LOOP %s 已完成，交接 %d 个产物", "Child LOOP %s completed and handed off %d artifacts."), childID, len(imported))
		nr.Error = ""
		nr.Status = "succeeded"
		nr.FinishedAt = time.Now().UTC()
		e.event(r, node.ID, "node.succeeded", node.Name+lang.Text(" 已完成", " completed"))
	})
	if !applied || errors.Is(err, repo.ErrRunDecisionStale) {
		return
	}
	if err != nil {
		if ctx.Err() == nil {
			prefix := lang.Text(errSOPArtifactWrite.Error(), "Could not save child LOOP artifacts")
			e.nodeFailedAt(runID, node, attempt, generation, sopArtifactError{kind: errSOPArtifactWrite, msg: prefix, cause: err}, false)
		}
		return
	}
	for _, artifact := range imported {
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "artifact", Name: "artifact.published", Phase: "finish",
			Message: artifact.Name, Attributes: map[string]any{"artifactId": artifact.ID, "path": artifact.Path, "childRunId": finished.ID},
		})
	}
}

// childFailureDetail keeps the actionable child failure on the parent node.
// Without this, a parent only reported "child LOOP failed" and hid the node
// and runner error that the operator needs to recover the run.
func childFailureDetail(run domain.Run, lang locale.Language) string {
	parts := make([]string, 0, 3)
	for _, node := range run.WorkflowSnapshot.Nodes {
		nr := run.Nodes[node.ID]
		if nr == nil || nr.Status != "failed" {
			continue
		}
		detail := strings.TrimSpace(nr.Error)
		if detail == "" {
			detail = lang.Text("未记录具体错误", "no error details were recorded")
		}
		if nr.Attempt > 0 {
			detail = fmt.Sprintf(lang.Text("第 %d 次：%s", "attempt %d: %s"), nr.Attempt, detail)
		}
		parts = append(parts, node.Name+"："+detail)
	}
	if len(parts) == 0 {
		return lang.Text("未记录失败节点和具体错误", "no failed node or error details were recorded")
	}
	const maxDetail = 1600
	detail := strings.Join(parts, "；")
	if len([]rune(detail)) > maxDetail {
		detail = string([]rune(detail)[:maxDetail]) + "…"
	}
	return detail
}

func (e *Engine) guardSOPCycle(parent domain.Run, childWorkflowID string) error {
	lang := locale.Language(parent.ExecutionContext.Language)
	childWorkflowID = strings.TrimSpace(childWorkflowID)
	seen := map[string]bool{}
	depth := 0
	current := parent
	for {
		wfID := strings.TrimSpace(current.WorkflowID)
		if wfID != "" {
			if wfID == childWorkflowID {
				return fmt.Errorf(lang.Text("LOOP 节点不能循环引用流程 %q", "LOOP node cannot circularly reference workflow %q."), childWorkflowID)
			}
			if seen[wfID] {
				return errors.New(lang.Text("LOOP 嵌套链出现循环", "Circular LOOP nesting detected."))
			}
			seen[wfID] = true
		}
		depth++
		if depth >= maxSOPNesting {
			return fmt.Errorf(lang.Text("LOOP 嵌套超过 %d 层", "LOOP nesting exceeds the limit of %d levels."), maxSOPNesting)
		}
		parentID := strings.TrimSpace(current.ExecutionContext.ParentRunID)
		if parentID == "" {
			return nil
		}
		next, ok := e.repo.RunState(parentID)
		if !ok {
			return nil
		}
		current = next
	}
}

func sopChildInput(parent domain.Run, node domain.WorkflowNode) string {
	input := strings.TrimSpace(parent.Input)
	prior := ancestors(parent.WorkflowSnapshot, node.ID)
	var names []string
	seen := map[string]bool{}
	for _, art := range parent.Artifacts {
		if art.Name == "" || art.Name == "repository-patch" || seen[art.Name] {
			continue
		}
		if len(prior) > 0 && !prior[art.NodeID] {
			continue
		}
		seen[art.Name] = true
		names = append(names, art.Name)
	}
	if len(node.ArtifactOutputs) > 0 {
		input += "\n\nThis LOOP node will publish these artifacts to the next parent step: " + joinArtifactNames(node.ArtifactOutputs)
	}
	if len(names) == 0 {
		return input
	}
	input += "\n\nHandoff from previous nodes in the parent flow:"
	for _, name := range names {
		input += "\n- " + name
	}
	input += "\nContinue from those deliverables; do not redo the previous LOOP."
	return input
}

func joinArtifactNames(contracts []domain.ArtifactContract) string {
	names := make([]string, 0, len(contracts))
	for _, c := range contracts {
		if name := strings.TrimSpace(c.Name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func (e *Engine) waitChildRun(ctx context.Context, parentID, childID string, languages ...locale.Language) (domain.Run, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	const poll = 200 * time.Millisecond
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	delay := poll
	for {
		select {
		case <-ctx.Done():
			// Drain, pause or lease loss: the child is resumed on its own and the
			// parent re-attaches to it. Only an explicit parent cancel stops it.
			checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			cancelled, confirmed := readSOPState(checkCtx, parentID, func(id string) (bool, bool) {
				requested, _, _, err := e.repo.ReadChildRunWait(checkCtx, id, childID)
				return requested, err == nil
			})
			cancel()
			if confirmed && cancelled {
				_ = e.Cancel(childID)
			}
			return domain.Run{}, ctx.Err()
		case <-ticker.C:
			// A failed poll says nothing about cancellation or completion.
			// Retry the pair before acting on either run.
			cancelled, status, found, err := e.repo.ReadChildRunWait(ctx, parentID, childID)
			if err != nil {
				if delay == poll && ctx.Err() == nil {
					log.Printf("cannot poll parent and child LOOP %s, retrying: %v", childID, err)
				}
				delay = min(2*delay, 2*time.Second)
				ticker.Reset(delay)
				continue
			}
			if delay != poll {
				delay = poll
				ticker.Reset(poll)
			}
			if cancelled {
				_ = e.Cancel(childID)
				return domain.Run{}, errors.New(lang.Text("父流程已取消", "Parent LOOP was canceled."))
			}
			if !found {
				return domain.Run{}, errors.New(lang.Text("子 LOOP 运行消失", "Child LOOP run was not found."))
			}
			if !domain.TerminalRunStatus(status) {
				continue
			}
			if status != "succeeded" {
				return domain.Run{ID: childID, Status: status}, nil
			}
			// Retry only the handoff. An unreadable artifact must never cause a
			// successful child to run again, even with attempts left.
			var readErr error
			child, ok := readSOPState(ctx, childID, func(id string) (domain.Run, bool) {
				var result domain.Run
				result, readErr = e.repo.ReadChildRunHandoff(ctx, id)
				return result, readErr == nil && result.ID != ""
			})
			if !ok {
				msg := fmt.Sprintf(lang.Text("读取子 LOOP %s 的产物失败", "Could not read artifacts from child LOOP %s."), childID)
				return domain.Run{}, sopBindingError{sopArtifactError{kind: errSOPHandoffRead, msg: msg, cause: readErr}}
			}
			// A manual replay may have started between the two reads.
			if domain.TerminalRunStatus(child.Status) {
				return child, nil
			}
		}
	}
}

func importChildArtifacts(parentID string, node domain.WorkflowNode, attempt int, child domain.Run, languages ...locale.Language) ([]domain.Artifact, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	want := map[string]bool{}
	for _, contract := range node.ArtifactOutputs {
		if name := strings.TrimSpace(contract.Name); name != "" {
			want[name] = true
		}
	}
	now := time.Now().UTC()
	// A reworked child node publishes the same name again; hand off the newest.
	latest := map[string]domain.Artifact{}
	var order []string
	for _, art := range child.Artifacts {
		if ref := child.WorkflowSnapshot.GroupSOPHandoff; ref != nil && art.NodeID == groupSOPHandoffNode && (art.ID == ref.SummaryArtifactID || art.ID == ref.TranscriptArtifactID) {
			continue // inherited context is not a child deliverable
		}
		name := strings.TrimSpace(art.Name)
		if name == "" || name == "repository-patch" {
			continue
		}
		if len(want) > 0 && !want[name] {
			continue
		}
		prev, seen := latest[name]
		if !seen {
			order = append(order, name)
		}
		if !seen || art.CreatedAt.After(prev.CreatedAt) {
			latest[name] = art
		}
	}
	imported := make([]domain.Artifact, 0, len(order))
	have := map[string]bool{}
	for _, name := range order {
		art := latest[name]
		have[name] = true
		// Keep the key stable for this handoff and within run_artifacts.id's 64 characters.
		key := fmt.Sprintf("%q/%q/%d/%q/%q", parentID, node.ID, attempt, child.ID, name)
		sum := sha256.Sum256([]byte(key))
		art.ID = fmt.Sprintf("art-%x", sum[:20])
		art.RunID = parentID
		art.NodeID = node.ID
		art.Attempt = attempt
		art.CreatedAt = now
		imported = append(imported, art)
	}
	for name := range want {
		if !have[name] {
			return nil, fmt.Errorf(lang.Text("子 LOOP 没有交出产物 %q", "Child LOOP did not produce required artifact %q."), name)
		}
	}
	return imported, nil
}
