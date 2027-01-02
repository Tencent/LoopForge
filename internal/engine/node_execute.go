package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/knowledge"
	"agentflow/internal/locale"
	"agentflow/internal/preview"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/textclip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type verificationCommandError struct {
	gate, command, detail string
	cause                 error
}

func (e *verificationCommandError) Error() string {
	return fmt.Sprintf("verification %s command %q: %v (%s)", e.gate, e.command, e.cause, e.detail)
}

func (e *verificationCommandError) Unwrap() error { return e.cause }

// Diagnostic output and the command itself can mention unrelated interrupted
// processes. Only the execution error can justify resuming the same attempt.
func nodeSandboxInterrupted(err error) bool {
	var gate *verificationCommandError
	if errors.As(err, &gate) {
		err = gate.cause
	}
	return !errors.Is(err, runtime.ErrAgentExitUnconfirmed) && runtime.IsSandboxInterrupt(err)
}

func scriptRouteFile(run domain.Run, nodeID string, attempt int) string {
	sum := sha256.Sum256([]byte(nodeControlKey(run, nodeID)))
	return fmt.Sprintf(".agentflow/routes/%x/attempt-%d.json", sum, attempt)
}

var nodeDrainGraceTimeout = 15 * time.Second

func waitGroupWithGrace(wg *sync.WaitGroup, grace time.Duration) bool {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	if grace <= 0 {
		<-done
		return true
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

func (e *Engine) execute(ctx context.Context, runID string) {
	r, ok := e.repo.RunProgress(runID)
	if !ok || r.IsWorkspace() || r.HistoricalGroup() || r.Status == "queued" || r.AdmissionState == "unstarted" {
		e.clearRunning(runID)
		return
	}
	if !e.ownsRun(r) {
		status, msg, reason, done := settleStatusForCompletedGraph(workflowForRun(e.repo, r), r)
		if done && !(status == "succeeded" && scheduledIntegratePending(r)) {
			e.finishAtReason(runID, r.Generation, status, msg, reason)
		}
		e.clearRunning(runID)
		return
	}
	if r.ExecutionContext.IsEvolutionReplay() {
		if err := e.validateEvolutionReplayDefinition(workflowForRun(e.repo, r), r.RepositoryContexts()); err != nil {
			e.finishAt(runID, r.Generation, "failed", err.Error())
			e.clearRunning(runID)
			return
		}
	}
	generation := r.Generation
	lang := locale.Language(r.ExecutionContext.Language)
	ctx, cancel := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		interval := e.leaseTTL / 3
		if interval <= 0 {
			interval = time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := e.renewRunLease(runID, generation); err != nil {
					cancel()
					return
				}
				if e.runControlRequested(runID) {
					cancel()
					return
				}
				e.reconcileNodeExecutions(runID)
			}
		}
	}()
	// Branches run as soon as their dependencies succeed; no wave waits for
	// its slowest member. inflight is shared with the node goroutines, which
	// remove themselves and wake the loop when they finish.
	var (
		inflightMu sync.Mutex
		inflight   = map[string]bool{}
		nodesWG    sync.WaitGroup
		wake       = make(chan struct{}, 1)
	)
	// stopNodes cancels and drains in-flight nodes before the run settles, so a
	// terminal or paused status is never written under a running branch. The
	// wait is bounded so a wedged node goroutine cannot make Cancel/Pause hang
	// forever or keep e.running[runID] pinned permanently.
	stopNodes := func() {
		cancel()
		waitGroupWithGrace(&nodesWG, nodeDrainGraceTimeout)
	}
	var prepareWorkspace func() error
	if borrowsConversationWorkspace(r) {
		prepareWorkspace = sharedWorkspacePreparation(ctx, func() error {
			return e.prepareBorrowedConversationWorkspace(ctx, r)
		})
	}
	defer func() {
		cancel()
		waitGroupWithGrace(&nodesWG, nodeDrainGraceTimeout)
		<-heartbeatDone
		_ = e.repo.ReleaseRunLease(runID, e.instanceID, generation)
		e.mu.Lock()
		delete(e.running, runID)
		e.mu.Unlock()
	}()
	orphanRunningTicks := 0
	for {
		select {
		case <-ctx.Done():
			waitGroupWithGrace(&nodesWG, nodeDrainGraceTimeout)
			e.finishInterruptedAt(runID, generation)
			return
		default:
		}
		r, ok := e.repo.RunProgress(runID)
		if !ok || domain.TerminalRunStatus(r.Status) || r.IsWorkspace() || r.HistoricalGroup() {
			return
		}
		if r.CancelRequested {
			stopNodes()
			e.finishAt(runID, generation, "cancelled", lang.Text("流水线已取消", "LOOP canceled."))
			return
		}
		if r.PauseRequested {
			stopNodes()
			e.pauseAt(runID, generation, lang.Text("运行已由用户暂停", "The run was paused by the user."))
			return
		}
		// Both routing update branches below continue through this ownership check.
		if r.Generation != generation || !e.ownsRun(r) {
			return
		}
		wf := workflowForRun(e.repo, r)
		e.reconcileNodeExecutions(runID)
		if nodeID := missingRouteDecision(wf, r); nodeID != "" {
			// Recheck under the state lock: a concurrent retry may already have
			// reset the source node and made its old outcome irrelevant.
			e.updateRunAt(runID, false, func(current *domain.Run) {
				if current.Generation != generation || !e.ownsRun(*current) {
					return
				}
				id := missingRouteDecision(workflowForRun(e.repo, *current), *current)
				if id == "" {
					return
				}
				nr := current.Nodes[id]
				nr.Status, nr.Error, nr.FinishedAt = "failed", missingRouteDecisionMessage(id), time.Now().UTC()
				e.event(current, id, "node.failed", nr.Error)
			})
			continue
		}
		// Derive skip transitions under the same state lock used by node outcomes.
		// Re-read afterwards so a concurrent completion or rework cannot be lost.
		probe := r
		probe.Nodes = make(map[string]*domain.NodeRun, len(r.Nodes))
		for id, nr := range r.Nodes {
			if nr != nil {
				nodeCopy := *nr
				probe.Nodes[id] = &nodeCopy
			}
		}
		if propagateSkipped(wf, &probe) {
			e.updateRunAt(runID, false, func(current *domain.Run) {
				if current.Generation != generation || !e.ownsRun(*current) {
					return
				}
				before := map[string]string{}
				for id, nr := range current.Nodes {
					if nr != nil {
						before[id] = nr.Status
					}
				}
				if propagateSkipped(wf, current) {
					for id, nr := range current.Nodes {
						if nr != nil && nr.Status == "skipped" && before[id] == "pending" {
							e.event(current, id, "node.skipped", nr.SkipReason)
						}
					}
				}
			})
			continue
		}
		inflightMu.Lock()
		var ready []domain.WorkflowNode
		for _, node := range readyNodes(wf, r) {
			if !inflight[node.ID] {
				ready = append(ready, node)
			}
		}
		running := len(inflight)
		inflightMu.Unlock()
		if len(ready) == 0 && running > 0 {
			orphanRunningTicks = 0
			// A sibling is still running: its result may unblock more nodes, and
			// a failed or waiting branch must not settle the run under it.
			select {
			case <-wake:
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if len(ready) == 0 {
			if allSucceeded(wf, r) {
				rework, err := e.integrateScheduledRun(runID)
				if err != nil {
					e.finishAt(runID, generation, "failed", lang.Text("合入 integration 失败：", "Could not merge into the integration branch: ")+err.Error())
					return
				}
				if rework {
					continue
				}
				e.recordUndeliveredWork(runID)
				e.finishAt(runID, generation, "succeeded", lang.Text("流水线执行完成", "LOOP completed."))
				return
			}
			if allRoutingFinished(wf, r) {
				e.finishAtReason(runID, generation, "failed", allSinksSkippedMessage, finishAllSinksSkipped)
				return
			}
			if hasWaiting(wf, r) {
				if alignOnlyRun(r) {
					e.updateRun(runID, func(current *domain.Run) {
						if autoSucceedAlignApprovals(current, time.Now().UTC()) {
							e.event(current, "", "gate.auto_approved", lang.Text("基线对齐无需人工确认，已自动通过", "Baseline alignment was approved automatically."))
						}
					})
					continue
				}
				unlock := e.lockRunWrite(runID)
				// A pause flag set just before this park (between the tick's
				// pause check and here) is superseded by the gate when no
				// pause checkpoint exists: clear it in the same guarded update
				// instead of leaving it to block the gate decision.
				parked, err := e.repo.ParkRunForApproval(r, len(pauseCheckpoints(r)) == 0)
				unlock()
				if err != nil {
					log.Printf("park run %s for approval: %v", runID, err)
					time.Sleep(80 * time.Millisecond)
				}
				if parked {
					e.publish(runID)
					return
				}
				continue
			}
			if hasFailed(wf, r) {
				e.finishAtReason(runID, generation, "failed", pipelineFailedMessage, finishFailedNode)
				return
			}
			if node, ok := cancelledNode(wf, r); ok {
				// Nothing reschedules a cancelled node by itself; waiting here
				// would leave the run "running" forever.
				e.finishAt(runID, generation, "failed", fmt.Sprintf(lang.Text("节点「%s」已取消，流水线无法继续；请从该节点重跑", "Node %q was canceled. Retry from that node to continue."), node.Name))
				return
			}
			// No goroutines are inflight and no node is ready/waiting/failed/cancelled.
			// If DB still shows a node as running/pending_input after several ticks,
			// its executor exited without committing terminal state; converge it so
			// the scheduler does not spin forever.
			var orphanNodes []domain.WorkflowNode
			for _, def := range wf.Nodes {
				if nr := r.Nodes[def.ID]; nr != nil && (nr.Status == "running" || nr.Status == "pending_input") {
					orphanNodes = append(orphanNodes, def)
				}
			}
			if len(orphanNodes) > 0 {
				orphanRunningTicks++
				if orphanRunningTicks >= 10 {
					orphanRunningTicks = 0
					e.updateRun(runID, func(current *domain.Run) {
						if current.Generation != generation || domain.TerminalRunStatus(current.Status) {
							return
						}
						now := time.Now().UTC()
						for _, def := range orphanNodes {
							if nr := current.Nodes[def.ID]; nr != nil && (nr.Status == "running" || nr.Status == "pending_input") {
								nr.Status = "failed"
								nr.Activity = ""
								nr.Error = lang.Text("执行器已退出但节点终态未能保存，已自动收敛为失败；请重试本节点", "The executor exited before the node result was saved. Retry this node.")
								nr.FinishedAt = now
								e.event(current, def.ID, "node.failed", nr.Error)
							}
						}
					})
					continue
				}
			} else {
				orphanRunningTicks = 0
			}
			time.Sleep(80 * time.Millisecond)
			continue
		}
		orphanRunningTicks = 0
		for _, node := range ready {
			node := node
			inflightMu.Lock()
			inflight[node.ID] = true
			inflightMu.Unlock()
			nodesWG.Add(1)
			go func() {
				defer nodesWG.Done()
				defer func() {
					inflightMu.Lock()
					delete(inflight, node.ID)
					inflightMu.Unlock()
					select {
					case wake <- struct{}{}:
					default:
					}
				}()
				e.executeNode(ctx, runID, wf, node, prepareWorkspace)
			}()
		}
	}
}

func resolveNodeExecutor(st *repo.Store, node domain.WorkflowNode, agent domain.AgentDefinition) (domain.ExecutorDefinition, error) {
	executorID := agent.ExecutorID
	if executorID == "" {
		executorID = node.ExecutorID
	}
	if executorID == "" {
		executorID = "codebuddy"
	}
	ex, found := repo.BuiltInExecutor(executorID)
	if !found && executorID == "mock" {
		// The deterministic mock is reserved for internal tests and old run snapshots.
		ex, found = st.Executor(executorID)
	}
	if !found {
		// Before executors became a fixed catalog, Agents and workflow snapshots
		// persisted arbitrary executor IDs. Resolve their provider kind to the
		// corresponding built-in CLI while the one-time database migration is
		// being rolled out; never reuse the legacy binary or arguments.
		if legacy, ok := st.Executor(executorID); ok {
			ex, found = repo.BuiltInExecutorForKind(legacy.Kind)
			if found && strings.TrimSpace(agent.Model) == "" && strings.TrimSpace(legacy.Model) != "" {
				ex.Model = legacy.Model
			}
		}
	}
	if !found {
		return domain.ExecutorDefinition{}, fmt.Errorf("executor %q not found (agent %s)", executorID, agent.ID)
	}
	if strings.TrimSpace(agent.Model) != "" {
		ex.Model = agent.Model
	}
	if strings.TrimSpace(agent.Effort) != "" {
		ex.Effort = agent.Effort
	}
	return ex, nil
}

func workflowSandboxRequirements(st *repo.Store, wf domain.WorkflowDefinition) (runtime.SandboxRequirements, error) {
	var requirements []runtime.SandboxRequirements
	for _, node := range wf.Nodes {
		if node.Type == "script" || node.Type == "command" || node.Type == "approval" || node.Type == "sop" {
			continue
		}
		agent, ok := workflowAgent(st, wf, node.AgentID)
		if !ok {
			return runtime.SandboxRequirements{}, fmt.Errorf("agent %q not found", node.AgentID)
		}
		executor, err := workflowNodeExecutor(st, wf, node, agent)
		if errors.Is(err, errSOPExecutorUnconfigured) {
			continue
		}
		if err != nil {
			return runtime.SandboxRequirements{}, err
		}
		requirements = append(requirements, runtime.ProviderRequirements(executor.Kind))
	}
	return runtime.MergeSandboxRequirements(requirements...), nil
}

func dockerImageBuildLabel(snap *domain.RunnerSandboxSpec) string {
	if snap != nil && snap.Dockerfile != nil {
		if name := strings.TrimSpace(snap.Dockerfile.Name); name != "" {
			return name
		}
		if id := strings.TrimSpace(snap.Dockerfile.ID); id != "" {
			return id
		}
	}
	return "沙箱镜像"
}

func (e *Engine) dockerImageNeedsBuild(ctx context.Context, snap *domain.RunnerSandboxSpec) bool {
	if snap == nil || snap.Dockerfile == nil || strings.TrimSpace(snap.Dockerfile.Content) == "" {
		return true
	}
	// The built-in recipe runs on the platform image and is never built. When
	// that image is missing from the daemon the node fails immediately, so a
	// "first run: building" notice would be a lie.
	if runtime.DockerfileReusesRuntimeImage(snap.Dockerfile.Content) && runtime.IsolatedRuntimeImage() != "" {
		return false
	}
	return !e.sandboxes.DockerImageCached(ctx, *snap.Dockerfile)
}

func formatElapsedCN(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Round(time.Second) / time.Second)
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	min := sec / 60
	rem := sec % 60
	if rem == 0 {
		return fmt.Sprintf("%d 分钟", min)
	}
	return fmt.Sprintf("%d 分 %d 秒", min, rem)
}

// A missing preloaded image only matters when the sandbox has to create its
// container; the runtime reports it there, so a sandbox that is already running
// keeps serving the following nodes.
func (e *Engine) bindDockerWorkspace(ctx context.Context, runID, nodeID string, snap *domain.RunnerSandboxSpec, sb *runEnvironment) error {
	building := e.dockerImageNeedsBuild(ctx, snap)
	if building {
		e.observe(runID, nodeID, domain.TelemetryEvent{
			Category:   "sandbox",
			Name:       "sandbox.image.building",
			Phase:      "start",
			Message:    fmt.Sprintf("首次运行：正在构建沙箱镜像（%s），通常需要数分钟，完成后才会开始执行", dockerImageBuildLabel(snap)),
			Attributes: map[string]any{"dockerfileId": dockerfileID(snap)},
		})
		e.flushRunObservations(runID)
	}
	started := time.Now()
	if sb.activeExecutions.Load() == 0 {
		if err := runtime.RefreshWorkspaceGitTools(ctx, sb); err != nil {
			return err
		}
	}
	if err := sb.BindWorkspace(ctx); err != nil {
		return err
	}
	if building {
		e.observe(runID, nodeID, domain.TelemetryEvent{
			Category:   "sandbox",
			Name:       "sandbox.image.ready",
			Phase:      "finish",
			Message:    fmt.Sprintf("沙箱镜像已就绪，耗时 %s", formatElapsedCN(time.Since(started))),
			Attributes: map[string]any{"durationMs": time.Since(started).Milliseconds(), "dockerfileId": dockerfileID(snap)},
		})
		e.flushRunObservations(runID)
	}
	return nil
}

func dockerfileID(snap *domain.RunnerSandboxSpec) string {
	if snap == nil || snap.Dockerfile == nil {
		return ""
	}
	return snap.Dockerfile.ID
}

func (e *Engine) executeNode(ctx context.Context, runID string, wf domain.WorkflowDefinition, node domain.WorkflowNode, prepareWorkspace ...func() error) {
	currentLease, ok := e.repo.RunProgress(runID)
	if !ok || !e.ownsRun(currentLease) {
		return
	}
	// Sibling branches run concurrently; only another execution of this same
	// node (a resume, rework or takeover racing a winding-down attempt) waits.
	unlock := e.lockNodeExec(runID, node.ID)
	defer unlock()
	lang := locale.Language(currentLease.ExecutionContext.Language)
	executionGeneration := currentLease.Generation
	executionAttempt := 0
	var checkedRole *domain.AgentDefinition
	started := false
	stored := e.updateRunAt(runID, false, func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if ctx.Err() != nil || r.Generation != executionGeneration || !e.ownsRun(*r) || nr == nil || nr.Status != "pending" {
			return
		}
		// Selection may have changed while this worker waited for the node lock.
		if ready, _, _ := nodeReadiness(wf, *r, node); !ready {
			return
		}
		if nr.Error != "" && runtime.IsCwdMountFailure(errors.New(nr.Error)) {
			nr.Status = "failed"
			e.event(r, node.ID, "node.failed", nr.Error)
			return
		}
		// The scheduler has selected this node with the new routing decision.
		// Validate before counting an attempt or preparing its workspace.
		if node.Type == "agent" {
			var roleErr error
			if expected := wf.RoutingRoleFingerprints[node.ID]; expected != "" {
				role, err := e.checkedRoutingRole(wf, node, expected)
				roleErr = err
				if err == nil {
					checkedRole = &role
				}
			} else if nr.LegacyRoutingReplay && frozenArtifactContractSources(wf)[node.ID] {
				roleErr = missingRoutingRoleFingerprint(node.ID)
			}
			if roleErr != nil {
				// This is a configuration failure before execution, not a failed
				// attempt eligible for automatic retry or rework.
				nr.Status, nr.Error, nr.FinishedAt = "failed", roleErr.Error(), time.Now().UTC()
				nr.GateResult = nil
				e.event(r, node.ID, "node.failed", nr.Error)
				return
			}
		}
		nr.LegacyRoutingReplay = false
		started = true
		r.Status = "running"
		nr.Status = "running"
		nr.RecoveryState = ""
		nr.SOPBindingFailed = false
		if !continuingInterruptedAttempt(nr) {
			nr.Attempt++
			// A fresh attempt must not show the previous attempt's output next
			// to its own error; failure paths only fill an empty Output.
			nr.Output = ""
		}
		executionAttempt = nr.Attempt
		nr.StartedAt = time.Now().UTC()
		nr.GateResult = nil
		nr.RouteDecision = nil
		nr.SkipReason = ""
		e.event(r, node.ID, "node.started", node.Name+lang.Text(" 开始执行", " started"))
	})
	if !stored || !started {
		return
	}
	ctx, cancelNode := context.WithCancel(ctx)
	defer cancelNode()
	defer e.registerNodeExecution(runID, node.ID, executionAttempt, cancelNode)()
	failNode := func(err error, allowReject bool) {
		if err == nil {
			return
		}
		if ctx.Err() != nil {
			return
		}
		if nodeSandboxInterrupted(err) {
			e.requeueInterruptedNode(runID, node.ID, executionAttempt, executionGeneration)
			return
		}
		e.nodeFailedAt(runID, node, executionAttempt, executionGeneration, err, allowReject)
	}
	if currentLease.ExecutionContext.SharedScheduleID != "" {
		version, err := e.repo.SharedScheduleVersion(currentLease.ExecutionContext.SharedScheduleID, currentLease.ExecutionContext.SharedScheduleVersion)
		if err == nil {
			err = e.repo.ValidateSharedScheduleAssets(version)
		}
		if err != nil {
			failNode(err, false)
			return
		}
	}
	if currentLease.ExecutionContext.IsEvolutionReplay() {
		if err := e.validateEvolutionReplayDefinition(wf, currentLease.RepositoryContexts()); err != nil {
			failNode(err, false)
			return
		}
	}
	if len(prepareWorkspace) > 0 && prepareWorkspace[0] != nil && node.Type != "approval" {
		if err := prepareWorkspace[0](); err != nil {
			// No user command has started. A persistent preparation error
			// must consume the normal attempt budget, not requeue forever.
			// Cancellation still belongs to the scheduler's recovery path.
			if ctx.Err() == nil {
				err = fmt.Errorf(lang.Text("准备对话工作区：%w", "Prepare the conversation workspace: %w"), err)
				e.nodeFailedAt(runID, node, executionAttempt, executionGeneration, err, false)
			}
			return
		}
	}
	if node.Type == "sop" {
		e.executeSOPNode(ctx, runID, wf, node, executionAttempt, executionGeneration)
		return
	}
	if node.Type == "approval" {
		auto := false
		e.updateRun(runID, func(r *domain.Run) {
			if r.SandboxID != "" {
				r.Nodes[node.ID].SandboxID = r.SandboxID
			}
			if !alignOnlyRun(*r) {
				return
			}
			nr := r.Nodes[node.ID]
			nr.Status = "succeeded"
			nr.FinishedAt = time.Now().UTC()
			e.event(r, node.ID, "gate.auto_approved", lang.Text("基线对齐无需人工确认，已自动通过", "Baseline alignment was approved automatically."))
			auto = true
		})
		if auto {
			return
		}
		reason := lang.Text("等待人工批准", "Waiting for approval")
		if r, ok := e.repo.RunProgress(runID); ok {
			if why := domain.ApprovalWaitReason(r, node.ID); why != "" {
				reason += "：" + why
			}
		}
		e.waitApproval(runID, node, reason)
		return
	}
	current, _ := e.repo.RunProgress(runID)
	current, err := e.bindPoolRunner(ctx, current, node.ID)
	if err != nil {
		failNode(err, false)
		return
	}
	current, err = e.resolveDeferredSOPExecutor(current, node)
	if err != nil {
		failNode(err, nodeRejects(node))
		return
	}
	wf.ExecutorDefaults = current.WorkflowSnapshot.ExecutorDefaults
	profile := domain.SandboxProfile{}
	if current.WorkflowSnapshot.SandboxSnapshot != nil {
		profile = current.WorkflowSnapshot.SandboxSnapshot.Profile
	} else {
		var found bool
		profile, found = e.repo.WorkflowSandbox(wf.SandboxProfileID)
		if !found {
			failNode(fmt.Errorf("sandbox profile %q not found", wf.SandboxProfileID), nodeRejects(node))
			return
		}
	}
	if err := domain.ValidateFrozenSandbox(profile); err != nil {
		failNode(err, false)
		return
	}
	executionRunner := e.defaultExecutionRunner(current)
	if err := e.requireProjectCredentialRunner(current.WorkflowSnapshot, executionRunner); err != nil {
		failNode(err, false)
		return
	}
	var projectCredentialNote string
	if len(current.WorkflowSnapshot.ProjectCredentialIDs) > 0 {
		names, err := e.repo.ProjectCredentialVariableNames(ctx, current.ExecutionContext.ProjectID, current.WorkflowSnapshot.ProjectCredentialIDs)
		if err != nil {
			failNode(err, false)
			return
		}
		projectCredentialNote = fmt.Sprintf(lang.Text("\n\n项目凭据的环境变量为 %s。访问对应服务时从进程环境读取，避免输出变量值。",
			"\n\nProject credentials are available in these environment variables: %s. Read them from the process environment when connecting to their services. Never print their values."), strings.Join(names, lang.Text("、", ", ")))
	}
	if executionRunner == "" {
		env, err := e.ResolveRunProjectCredentialEnv(ctx, current)
		if err != nil {
			failNode(err, false)
			return
		}
		ctx = runtime.WithProjectCredentialEnv(ctx, env)
	}
	requirements, err := workflowSandboxRequirements(e.repo, wf)
	if err != nil {
		failNode(err, nodeRejects(node))
		return
	}
	acquireProfile := profile
	// A selected execution machine owns the real process sandbox. The control
	// plane keeps only a local staging workspace for prompt/materialization and
	// artifact handoff; creating Docker here would put isolation on the wrong
	// host and leave the runner CLI outside it.
	if executionRunner != "" {
		acquireProfile = domain.SandboxProfile{ID: profile.ID + "-runner-staging", Name: profile.Name + " staging", Driver: "local"}
	}
	sb, created, err := e.acquireRunEnvironment(ctx, current, acquireProfile, requirements, func() {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "sandbox", Name: "workspace.waiting", Phase: "wait", Message: lang.Text("等待工作区操作完成", "Waiting for workspace operations to finish")})
	})
	if err != nil {
		failNode(err, nodeRejects(node))
		return
	}
	if created {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "sandbox", Name: "sandbox.created", Phase: "start", Message: sb.ID(), Attributes: map[string]any{
			"profileId":     profile.ID,
			"driver":        profile.Driver,
			"instanceId":    e.instanceID,
			"workspaceHost": e.workspaceHost,
			"workspaceRoot": e.sandboxes.Root(),
		}})
	}
	e.updateRun(runID, func(r *domain.Run) {
		r.SandboxID = sb.ID()
		// Retain the node field while old clients migrate; every node references
		// the same run-owned sandbox.
		r.Nodes[node.ID].SandboxID = sb.ID()
	})
	sb.nodeMu.Lock()
	preparing := true
	defer func() {
		if preparing {
			sb.nodeMu.Unlock()
		}
	}()
	sink := e.executionSink(runID, node.ID, executionGeneration, executionAttempt)
	// gateExec runs a verification-gate command. In cloud mode it executes in
	// the control-plane sandbox; when the Agent is bound to a CLI Runner
	// (执行器) it is dispatched to that machine so gates run next to the CLI
	// output in the runner-side task workspace.
	gateExec := func(command string, target executionTarget, gateSink runtime.EventSink) (string, error) {
		isReplay := current.ExecutionContext.IsEvolutionReplay()
		bindings := []runtime.CredentialBinding{runtime.BindGit, runtime.BindMCP}
		if isReplay {
			bindings = nil
		}
		spec, err := runtime.CommandSpecWithCredentialEnv(runtime.CommandSpec{
			Argv:               []string{"sh", "-lc", bindExecutionTarget(command, target)},
			Provider:           "verification",
			OwnProcessGroup:    true,
			CredentialBindings: bindings,
			NetworkIsolated:    isReplay,
		}, node.CredentialEnv, sb.credentialSnapshot())
		if err != nil {
			return "", err
		}
		return runtime.ExecSOPCommand(ctx, sb, spec, gateSink)
	}
	current, _ = e.repo.RunProgress(runID)
	runnerID := e.defaultExecutionRunner(current)
	runner, runnerFound := e.repo.Runner(runnerID)
	legacyRunner := runnerID != "" && !runner.SupportsArtifactTransfer()
	if legacyRunner {
		var ok bool
		current, ok = e.repo.RunState(runID)
		if !ok {
			failNode(errors.New(lang.Text("读取旧版执行机器所需的产物归档失败", "Could not read the artifact archive required by the legacy runner.")), false)
			return
		}
	} else {
		e.loadHandoffText(&current, wf, node.ID)
	}
	gitCredentials := sb.credentialSnapshot()
	gitTok := gitCredentials.GitHTTPCredentials["github.com"].Token
	ctx = withRunGitCredentials(ctx, sb.credentialSnapshot())
	ctx = gitwork.WithSSHKeys(e.withSSHKnownHosts(ctx), gitCredentials.GitSSHKeys)
	ctx = withGitIdentity(ctx, sb.credentialSnapshot().GitUserName, sb.credentialSnapshot().GitUserEmail)
	// Share the checkout between nodes. A reconstructed run environment
	// revalidates the persisted checkout after restart or lease takeover.
	// A runner that integrates on its own checkout needs nothing from a
	// control-plane clone, so none is made.
	stagingCheckout := true
	if runnerID != "" {
		stagingCheckout = !current.UsesConversationWorkspace() && !runner.SupportsIntegrate()
	}
	checkoutCtx := runtime.WithRepositoryCacheIn(withRepositoryProgress(ctx, sink), sb.Unwrap())
	if current.UsesConversationWorkspace() {
		checkoutCtx = runtime.WithSandboxGit(checkoutCtx, sb.Unwrap(), gitCredentials)
	} else if sb.nativeOnly && !sharesWorkspace(current) {
		checkoutCtx = context.WithValue(checkoutCtx, nativeCheckoutRootKey{}, sb.Workspace())
	}
	repositoryFallback := ""
	if err := sb.prepareRepositoriesOnce(func() error {
		if !stagingCheckout {
			return nil
		}
		if err := prepareRepositories(checkoutCtx, sb.Workspace(), current.RepositoryContexts(), current.UsesConversationWorkspace()); err != nil {
			return explainGitAuthFailure(fmt.Errorf("repository checkout: %w", err), strings.TrimSpace(gitTok) != "" || len(gitCredentials.GitHTTPCredentials) > 0)
		}
		for _, rc := range current.RepositoryContexts() {
			e.observe(runID, node.ID, domain.TelemetryEvent{Category: "sandbox", Name: "repository.checked_out", Phase: "finish", Message: rc.Name + " @ " + rc.WorkBranch, Attributes: map[string]any{"repositoryId": rc.RepositoryID, "repositoryDir": rc.WorkspaceDir, "baseBranch": rc.BaseBranch, "workBranch": rc.WorkBranch}})
		}
		return nil
	}); err != nil {
		if !gitwork.CanFallbackCheckout(ctx, err) || !allowRepositoryPreparationFallback(current, node) {
			failNode(err, nodeRejects(node))
			return
		}
		repositoryFallback = err.Error()
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "sandbox", Name: "repository.preparation.fallback", Phase: "progress", Level: "warn", Message: lang.Text("平台仓库准备失败，交给首个 Agent 节点处理：", "Repository setup failed. Passing it to the first agent node: ") + repositoryFallback})
	}
	// An execution machine that reports its outputs receives the inputs and
	// human context with each task and returns the files the engine needs;
	// the control-plane workspace is then not read for this node.
	if err := validateSOPHandoffArtifacts(current); err != nil {
		failNode(err, false)
		return
	}
	var issueAssets []repo.RunIssueAsset
	if current.ExecutionContext.IssueID != "" {
		issueAssets, err = e.repo.RunIssueAssets(runID)
		if err != nil {
			failNode(fmt.Errorf("load frozen issue attachments: %w", err), nodeRejects(node))
			return
		}
	}
	var reported *reportedOutputs
	artifactContext := ""
	if runnerFound && runner.SupportsReportedOutputs() {
		var inputs []domain.RunnerInputFile
		var staleInputs []string
		artifactContext, inputs, staleInputs = runnerArtifactInputs(wf, node, current, runner.SupportsArtifactTransfer())
		issueAssetCtx, issueAssetFiles := runnerIssueAssetInputs(issueAssets, runner.SupportsArtifactTransfer())
		artifactContext = joinArtifactContexts(artifactContext, issueAssetCtx)
		inputs = append(inputs, issueAssetFiles...)
		reported = sb.beginReportedOutputs(node.ID, inputs)
		reported.transfer = runner.SupportsArtifactTransfer()
		reported.staleInputs = staleInputs
		reported.openBlob = func(id string) (io.ReadCloser, error) {
			_, body, err := e.repo.OpenArtifactBlob(ctx, runID, id)
			return body, err
		}
		defer sb.endReportedOutputs(node.ID)
	} else {
		if err := runtime.EnsureControlRoot(sb.Workspace()); err != nil {
			failNode(fmt.Errorf("prepare AgentFlow control root: %w", err), nodeRejects(node))
			return
		}
		artifactContext, err = materializeInputs(sb.Workspace(), wf, node, current, func(id string) (io.ReadCloser, error) {
			_, body, err := e.repo.OpenArtifactContent(ctx, runID, id)
			return body, err
		})
		if err != nil {
			failNode(fmt.Errorf("artifact handoff: %w", err), nodeRejects(node))
			return
		}
		issueAssetCtx, err := materializeIssueAssets(sb.Workspace(), issueAssets)
		if err != nil {
			failNode(fmt.Errorf("issue attachments handoff: %w", err), nodeRejects(node))
			return
		}
		artifactContext = joinArtifactContexts(artifactContext, issueAssetCtx)
		if err := writeHumanContextFile(sb.Workspace(), current.HumanContext); err != nil {
			failNode(fmt.Errorf("write human context: %w", err), nodeRejects(node))
			return
		}
	}
	if artifactContext != "" {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.inputs.materialized", Phase: "finish", Message: artifactContext})
	}
	if reported == nil {
		if err := e.restoreLocalArchivedOutputs(ctx, sb.Workspace(), current, node.ID); err != nil {
			failNode(fmt.Errorf("restore archived outputs: %w", err), nodeRejects(node))
			return
		}
	}
	var outputs nodeOutputs = archivedWorkspaceOutputs{
		workspaceOutputs: workspaceOutputs(sb.Workspace()),
		save: func(id string, file io.Reader) (domain.ArtifactBlob, error) {
			return e.repo.SaveArtifactBlob(ctx, runID, id, file)
		},
	}
	retroWorkspace := sb.Workspace()
	if reported != nil {
		outputs = reported
		retroWorkspace = ""
	}
	if strings.EqualFold(sb.Driver(), "docker") {
		if err := e.bindDockerWorkspace(ctx, runID, node.ID, current.WorkflowSnapshot.SandboxSnapshot, sb); err != nil {
			failNode(fmt.Errorf("bind docker workspace after checkout: %w", err), nodeRejects(node))
			return
		}
	}
	var repositoryPreview *domain.RepositoryPreviewBuild
	var localPreviewBuild *preview.RepositoryBuild
	if domain.IsPreviewBuildNode(node.ID) {
		repositoryPreview = current.RepositoryPreviewBuild(executionAttempt)
	}
	if domain.IsPreviewBuildNode(node.ID) && repositoryPreview == nil {
		found, evidence := false, ""
		if facts, ok := e.RunWorkspaceFacts(runID); reported != nil && ok {
			found, evidence = facts.Frontend, facts.FrontendEvidence
		} else if reported != nil {
			// No node has reported the runner checkout yet; let the build decide.
			found = true
		} else {
			found, evidence = domain.DetectFrontendProject(sb.Workspace())
		}
		if !found {
			e.completeSkippedPreviewBuild(runID, node, executionGeneration, executionAttempt, current, evidence)
			return
		}
	}
	if repositoryFallback == "" {
		_, preparationErr := e.PrepareNodeWorkspace(ctx, current, sb)
		if preparationErr != nil {
			// A remote execution machine prepares its own checkout. Let its
			// first Agent recover a checkout failure there as well.
			if e.defaultExecutionRunner(current) == "" || !firstRepositoryAgent(wf, node) || !strings.Contains(preparationErr.Error(), "repositories") || !gitwork.CanFallbackCheckout(ctx, preparationErr) {
				failNode(explainGitAuthFailure(preparationErr, len(gitCredentials.GitHTTPCredentials) > 0), nodeRejects(node))
				return
			}
			repositoryFallback = preparationErr.Error()
		}
	}
	if repositoryPreview != nil && runnerID == "" && repositoryFallback == "" {
		localPreviewBuild, err = preview.InspectRepositoryBuild(sb.Workspace(), repositoryPreview)
		if errors.Is(err, preview.ErrNoFrontendRepositories) {
			e.completeSkippedPreviewBuild(runID, node, executionGeneration, executionAttempt, current, err.Error())
			return
		}
		if err != nil {
			failNode(err, false)
			return
		}
	}
	// The environment is ready and this node's inputs are in place; parallel
	// branches execute from here on without holding the environment lock.
	sb.activeExecutions.Add(1)
	defer sb.activeExecutions.Add(-1)
	if repositoryFallback == "" {
		preparing = false
		sb.nodeMu.Unlock()
	}
	// A recovery Agent keeps the preparation lock until its checkout has been
	// verified, so parallel nodes cannot use partially prepared repositories.
	completeRepositoryFallback := func() error {
		if repositoryFallback == "" {
			return nil
		}
		if e.defaultExecutionRunner(current) == "" {
			if err := runtime.VerifyGitPreparation(checkoutCtx, sb.Workspace(), current.RepositoryContexts()); err != nil {
				return fmt.Errorf(lang.Text("Agent 仓库准备兜底校验失败: %w", "The agent checkout failed verification: %w"), err)
			}
		}
		if _, err := e.PrepareNodeWorkspace(ctx, current, sb); err != nil {
			return err
		}
		sb.repositoriesPrepared = true
		repositoryFallback = ""
		preparing = false
		sb.nodeMu.Unlock()
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "sandbox", Name: "repository.preparation.recovered", Phase: "finish", Message: lang.Text("Agent 已完成仓库准备，冻结仓库和工作分支校验通过", "The agent verified the expected repository and work branch.")})
		return nil
	}
	var output string
	defaultFailure := "fail"
	if nodeRejects(node) {
		defaultFailure = "reject"
	}
	gates := make([]verificationRun, 0)
	effectiveNode := node
	maxIterations := 1
	loopOnExhausted := "fail"
	loopFeedback := ""
	// Last error line the executor wrote during the current invocation, e.g. a
	// quota/credential failure that the bare "exit status 1" would hide from
	// the human asked to decide what to do next.
	execFailureOutput := ""
	invocationSeq := 0
	requiresSubmit := false
	var runOnce func(string) (string, error)
	var localDSHDiagnostic *string
	switch node.Type {
	case "script", "command":
		runOnce = func(string) (string, error) {

			if reported != nil {
				reported.reset()
			}
			script := node.Script
			language := node.ScriptLanguage
			if node.Type == "command" {
				script = node.Command
				language = "shell"
			}
			started := time.Now()
			command := script
			if language == "python" {
				command = "python3 -c " + shellSingleQuote(script)
			}
			routeFile := ""
			outputContracts := effectiveNode.ArtifactOutputs
			if len(routeLabels(wf, node.ID)) > 0 {
				routeFile = scriptRouteFile(current, node.ID, executionAttempt)
				command = "mkdir -p " + shellSingleQuote(filepath.Dir(routeFile)) + " && rm -f " + shellSingleQuote(routeFile) + " && export LOOPFORGE_ROUTE_FILE=\"$PWD/" + routeFile + "\"\n" + command
				outputContracts = append(append([]domain.ArtifactContract{}, outputContracts...), domain.ArtifactContract{Name: "__loopforge_route", Path: routeFile})
			}
			rawOutput, runErr := executeForTargets(current, node.ExecutionScope, func(target executionTarget) (string, error) {
				bound := bindExecutionTarget(command, target)
				targetSink := executionTargetSink(sink, target)
				scriptAssets := e.resolveRunScriptMCPAssets(current)
				if execMachine := e.defaultExecutionRunner(current); execMachine != "" {
					workspace := runnerWorkspaceRel(current, node.ID)
					return e.dispatchRunnerScript(ctx, execMachine, current, executionGeneration, node.ID, workspace, "shell", bound, target.directory(), outputContracts, sb, sb.credentialSnapshot().GitHTTPCredentials["github.com"].Token, sb.credentialSnapshot().GitUserName, sb.credentialSnapshot().GitUserEmail, scriptAssets, targetSink)
				}
				if err := runtime.ProvisionMCPAssets(ctx, sb, sb.Workspace(), scriptAssets, targetSink); err != nil {
					return "", err
				}
				scriptSpec, err := runtime.CommandSpecWithCredentialEnv(runtime.CommandSpec{Argv: []string{"sh", "-lc", bound}, Provider: "script", OwnProcessGroup: true, CredentialBindings: []runtime.CredentialBinding{runtime.BindGit, runtime.BindMCP}}, effectiveNode.CredentialEnv, sb.credentialSnapshot())
				if err != nil {
					return "", err
				}
				return runtime.ExecSOPCommand(ctx, sb, scriptSpec, targetSink)
			})
			if execMachine := e.defaultExecutionRunner(current); execMachine != "" {
				workspace := runnerWorkspaceRel(current, node.ID)
				gateExec = func(command string, target executionTarget, gateSink runtime.EventSink) (string, error) {
					return e.dispatchRunnerCommand(ctx, execMachine, runID, executionGeneration, node.ID, workspace, bindExecutionTarget(command, target), gateSink)
				}
			}
			if runErr == nil && node.RunOnWorkspaceRebuild {
				if recordErr := e.recordNodeWorkspacePreparation(ctx, current, sb, node, rawOutput); recordErr != nil {
					e.AppendRunEvent(runID, "workspace.preparation.record_failed", fmt.Sprintf(lang.Text("脚本 %s 已正常完成，但工作区重建记录保存失败：%v；不会自动重试已完成脚本", "Script %s finished. Its workspace rebuild record could not be saved (%v). The script will not be retried automatically."), node.Name, recordErr))
				}
			}
			duration := time.Since(started)
			status, level := lang.Text("成功", "Succeeded"), ""
			if runErr != nil {
				status, level = lang.Text("失败", "Failed"), "error"
			}
			sink(domain.TelemetryEvent{
				Category: "script", Name: "script.completed", Phase: "finish", Level: level,
				Message:    fmt.Sprintf(lang.Text("%s 脚本执行%s · %d ms · 输出 %d bytes", "%s script: %s · %d ms · %d output bytes"), scriptLanguageLabel(language), status, duration.Milliseconds(), len(rawOutput)),
				Attributes: map[string]any{"language": language, "status": status, "durationMs": duration.Milliseconds(), "outputBytes": len(rawOutput)},
			})
			// A failed script keeps an empty output so the run card shows the
			// error instead of a "no stdout" summary as the script's last lines.
			if runErr == nil && strings.TrimSpace(rawOutput) == "" {
				rawOutput = fmt.Sprintf(lang.Text("# 脚本执行结果\n\n- 语言：%s\n- 状态：%s\n- 耗时：%d ms\n- 标准输出：无\n", "# Script result\n\n- Language: %s\n- Status: %s\n- Duration: %d ms\n- Standard output: None\n"), scriptLanguageLabel(language), status, duration.Milliseconds())
			}
			return rawOutput, runErr
		}
	default:
		// LOOP agents submit a terminal decision for routing.
		requiresSubmit = true
		var agent domain.AgentDefinition
		if checkedRole != nil {
			agent = *checkedRole
		} else {
			var found bool
			agent, found = workflowAgent(e.repo, wf, node.AgentID)
			if !found {
				err = fmt.Errorf("agent %q not found", node.AgentID)
				break
			}
		}
		agent = applyReplayAgent(e.repo, agent, current)
		if wf.Generic || (wf.ID == BaselineAlignWorkflowID && agent.ID == BaselineAlignAgentID) {
			agent = agent.LocalizedTemplateRole(locale.Language(current.ExecutionContext.Language))
		}
		ex, errResolve := workflowNodeExecutor(e.repo, wf, node, agent)
		if errResolve != nil {
			err = errResolve
			break
		}
		effectiveNode.ArtifactOutputs = mergeArtifactContracts(agent.ArtifactOutputs, node.ArtifactOutputs)
		if repositoryPreview != nil {
			agent.Prompt = preview.RepositoryBuildPrompt(lang, repositoryPreview)
			effectiveNode.ExecutionScope = domain.ExecutionScopeRun
			effectiveNode.ArtifactOutputs = mergeArtifactContracts(effectiveNode.ArtifactOutputs, []domain.ArtifactContract{repositoryPreview.Artifact()})
		}
		gates = gates[:0]
		for _, gate := range agent.Verification {
			gates = append(gates, verificationRun{gate: gate, onFailure: resolveGateOnFailure(gate.OnFailure, defaultFailure)})
		}
		for _, point := range agent.Interventions {
			if point.Required && (point.Stage == "after_execution" || point.Stage == "before_publish") {
				gates = append(gates, verificationRun{gate: domain.VerificationGate{ID: point.ID, Name: point.Name, Mode: "manual", Stage: point.Stage, Required: true}, onFailure: defaultFailure})
			}
		}
		if agent.Loop.Enabled {
			maxIterations = max(1, agent.Loop.MaxIterations)
			loopOnExhausted = agent.Loop.OnExhausted
		}
		agentLockOwner := workspaceRunID(current)
		runOnce = func(feedback string) (string, error) {
			localDSHDiagnostic = nil
			// Same-role nodes share the Agent's control directories in this
			// checkout, so their CLI invocations take turns.
			releaseAgent := e.lockAgentInvocation(agentLockOwner, agent.ID)
			defer releaseAgent()
			if reported != nil {
				reported.reset()
			}
			execFailureOutput = ""
			runSink := func(event domain.TelemetryEvent) {
				if detail := execFailureDetail(event); detail != "" {
					execFailureOutput = detail
				}
				sink(event)
			}
			current, _ := e.repo.RunProgress(runID)
			if legacyRunner {
				current, _ = e.repo.RunState(runID)
			}
			invocationSeq++
			attempt := 1
			resumeSessionID := ""
			resumeFeedback := ""
			if nr := current.Nodes[node.ID]; nr != nil {
				if nr.Attempt > 0 {
					attempt = nr.Attempt
				}
				resumeSessionID = strings.TrimSpace(nr.ResumeSessionID)
				resumeFeedback = strings.TrimSpace(nr.Feedback)
				if feedback == gateMissingRetryMarker {
					resumeSessionID = strings.TrimSpace(nr.SessionID)
				}
			}
			invocationID := fmt.Sprintf("%s-%d-%d", nodeControlKey(current, node.ID), attempt, invocationSeq)
			rendered := applyPromptPlaceholders(e.repo, wf, effectiveNode, &agent, current)
			hadCatalog := strings.Contains(rendered, "{{artifacts}}")
			prompt := strings.ReplaceAll(rendered, "{{artifacts}}", artifactContext)
			if !hadCatalog && artifactContext != "" {
				prompt += "\n\n# Upstream artifacts\n\n" + artifactContext
			}
			if repositoryPreview == nil {
				prompt = appendArtifactContract(prompt, effectiveNode, current.RepositoryContexts())
			}
			if feedback != "" && feedback != gateMissingRetryMarker {
				template := agent.Loop.FeedbackPrompt
				if template == "" {
					template = lang.Text("上一轮未通过 Agent 门禁。请根据以下反馈在同一工作区内修正，只重做失败部分：\n{{feedback}}",
						"The previous attempt failed a gate. Use the feedback to fix the failed part in the same workspace:\n{{feedback}}")
				}
				prompt += "\n\n" + strings.ReplaceAll(template, "{{feedback}}", feedback)
			}
			if resumeSessionID != "" {
				prompt = lang.Text("请从刚才中断的位置继续执行。", "Resume from where you stopped. Use English for progress and results.")
				if resumeFeedback != "" {
					prompt += lang.Text("\n\n操作员补充了以下信息，请结合它继续：\n\n", "\n\nContinue using the operator’s additional information:\n\n") + resumeFeedback
				}
			}
			if requiresSubmit {
				prompt = appendSubmitGateInstruction(lang, prompt, node.RejectTo, feedback == gateMissingRetryMarker)
				if labels := routeLabels(wf, node.ID); len(labels) > 0 {
					prompt += fmt.Sprintf(lang.Text("\n\n本节点负责选择下游分支。提交 pass 或 human 时，可在 route 中提交一个或多个路由标签，可选值：%s。human 的 route 会在人工批准后生效；如果打回上游则会丢弃并重新计算。",
						"\n\nThis node selects the downstream path. With pass or human, use one or more labels in route. Allowed labels: %s. A human route takes effect after approval. Rework discards it and recalculates the route."), strings.Join(labels, ", "))
				}
			}
			if repositoryFallback != "" {
				prompt = runtime.GitPreparationFallbackPrompt(lang, current.RepositoryContexts(), repositoryFallback) + prompt
			}
			prompt += projectCredentialNote
			if current.ExecutionContext.SharedScheduleID != "" {
				version, assetErr := e.repo.SharedScheduleVersion(current.ExecutionContext.SharedScheduleID, current.ExecutionContext.SharedScheduleVersion)
				if assetErr != nil {
					return "", assetErr
				}
				if assetErr = e.repo.ValidateSharedScheduleAssets(version); assetErr != nil {
					return "", assetErr
				}
			}
			assets := e.resolveNodeAssets(ctx, agent, current, wf.ID, effectiveNode)
			applyReplayAssets(e.repo, &assets, current)
			warnMCPSkipped := func(message string) {
				sink(domain.TelemetryEvent{Category: "mcp", Name: "mcp.skipped", Phase: "start", Level: "warn", Message: message})
			}
			effectiveRefs := effectiveNode.KnowledgeRefs
			if current.ExecutionContext.KnowledgeRefs != nil {
				effectiveRefs = *current.ExecutionContext.KnowledgeRefs
			}
			hasMountedKB := false
			for _, server := range assets.MCPServers {
				if server.ID == domain.KnowledgeMCPServerID || strings.HasPrefix(server.ID, domain.KnowledgeMCPServerID+"-") {
					hasMountedKB = true
					break
				}
			}
			for _, ref := range effectiveRefs {
				id := domain.KnowledgeMCPServerID + "-" + ref.ConnectorID
				found := false
				for _, server := range assets.MCPServers {
					if server.ID == id {
						found = true
						break
					}
				}
				if !found {
					msg := "知识连接器未装配：" + ref.ConnectorID + "（不存在、已停用或不属于当前执行人）"
					if current.ExecutionContext.KnowledgeRefs == nil && agent.KnowledgeBase && hasMountedKB {
						msg = "知识连接器未装配：" + ref.ConnectorID + "（不存在、已停用或不属于当前执行人；已由角色级个人知识库继续提供保底检索）"
					}
					warnMCPSkipped(msg)
				}
			}
			if current.ExecutionContext.KnowledgeRefs == nil {
				if warning := knowledgeSkippedWarning(agent, assets); warning != "" {
					warnMCPSkipped(warning)
				}
			}
			options := runtime.InvocationOptions{Language: current.ExecutionContext.Language, LocalizeBuiltinAssets: wf.Generic, RunID: runID, NodeID: node.ID, ResumeSessionID: resumeSessionID, Repositories: current.RepositoryContexts()}
			if ex.Kind == "codex" {
				options.CodexContextWindow = runtime.CodexModelContextWindow(sb.credentialSnapshot().Codex.Models, ex.Model)
			}
			options.DisableBrowser = current.ExecutionContext.IsEvolutionReplay() || (!current.IsWorkspace() && !wf.BrowserVerification)
			if requiresSubmit {
				options.GateResultPath = gateResultPath(nodeControlKey(current, node.ID), attempt)
			}
			ex := ex
			if cb := sb.credentialSnapshot().CodeBuddy; ex.Kind == "codebuddy" && cb.Sponsored {
				ex = e.sponsoredExecutor(runID, ex, cb.SponsoredModels, sink)
			}
			agentSink, stopProgress := watchAgentProgress(ctx, lang, ex.Kind, sink)
			defer stopProgress()
			if execMachine := e.defaultExecutionRunner(current); execMachine != "" {
				// 执行机器 mode (bind-cli): the responsible user selected a default
				// execution machine, so the compiled task book, asset bundle, and
				// repository checkout are dispatched there; Codex / Claude Code use
				// that machine's own CLI login, CodeBuddy uses the responsible
				// user's platform API key. Gates follow on the same machine and
				// workspace. An empty selection keeps the cloud mode below.
				workspace := runnerWorkspaceRel(current, node.ID)
				result, dispatchErr := e.dispatchRunnerTask(ctx, execMachine, current, executionGeneration, effectiveNode, sb, workspace, ex, agent, assets, prompt, invocationID, options, agentSink)
				if ex.Kind == "codebuddy" && ctx.Err() == nil {
					dispatchErr = runtime.ExplainCodeBuddyCredentialRejection(sb.credentialSnapshot().CodeBuddy, result, dispatchErr)
				}
				if dispatchErr == nil {
					gateExec = func(command string, target executionTarget, gateSink runtime.EventSink) (string, error) {
						if current.ExecutionContext.IsEvolutionReplay() {
							return "", fmt.Errorf("进化回放不支持在远程执行机器上运行命令验收门禁（仅支持云端非特权 Docker 沙箱 --network none 隔离执行）")
						}
						return e.dispatchRunnerCommand(ctx, execMachine, runID, executionGeneration, node.ID, workspace, bindExecutionTarget(command, target), gateSink)
					}
				}
				return result, dispatchErr
			}
			repositories := current.RepositoryContexts()
			boundAssets, skipped, bindErr := runtime.PrepareMCPServers(assets, runtime.MCPTarget{
				GitHTTPCredentials:  gitCredentials.GitHTTPCredentials,
				ExtraCredentials:    gitCredentials.Extra,
				RequireCredentials:  true,
				SSHRepositoriesOnly: len(repositories) > 0 && len(sshRepositoryURLs(repositories)) == len(repositories),
			})
			for _, warning := range skipped {
				warnMCPSkipped(warning)
			}
			if bindErr != nil {
				return "", bindErr
			}
			if ex.Kind == runtime.AgentCLIDeepSeek {
				// A failed local invocation can return partial model text or
				// combined stdout/stderr. Keep that output for the user, but
				// only use this resume's stderr to decide whether to restart.
				localDSHDiagnostic = new(string)
				agentSink = dshResumeSink(resumeSessionID, agentSink, localDSHDiagnostic)
			}
			result, runErr := e.runner.Run(ctx, sb, invocationID, ex, agent, boundAssets, prompt, options, agentSink)
			if ex.Kind == "codebuddy" && ctx.Err() == nil {
				runErr = runtime.ExplainCodeBuddyCredentialRejection(sb.credentialSnapshot().CodeBuddy, result, runErr)
			}
			return result, runErr
		}
	}
	if err == nil {
		outputs, err = trackReplayedOutputs(outputs, current, effectiveNode)
	}
	if err != nil {
		failNode(err, nodeRejects(node))
		return
	}
	gateRejected := false
	failedAction := ""
	lastIteration := 0
	submitPath := ""
	if requiresSubmit {
		submitPath = gateResultPath(nodeControlKey(current, node.ID), executionAttempt)
	}
	dropLostSession := func() bool {
		diagnostic := output
		if localDSHDiagnostic != nil {
			diagnostic = *localDSHDiagnostic
		}
		return e.dropLostCLISession(lang, runID, node.ID, diagnostic, err)
	}
	for iteration := 1; iteration <= maxIterations; iteration++ {
		lastIteration = iteration
		if requiresSubmit {
			e.updateRun(runID, func(r *domain.Run) {
				if nr := r.Nodes[node.ID]; nr != nil {
					nr.GateResult = nil
				}
			})
			if reported == nil {
				if clearErr := clearGateResult(sb.Workspace(), submitPath); clearErr != nil {
					err = domain.WithRunRecovery(fmt.Errorf("clear submit_gate_result: %w", clearErr), domain.RunRecoveryMissingResult)
					failedAction = "human"
					break
				}
			}
		}
		output, err = runOnce(loopFeedback)
		if dropLostSession() {
			output, err = runOnce("")
		}
		if errors.Is(err, preview.ErrNoFrontendRepositories) {
			e.completeSkippedPreviewBuild(runID, node, executionGeneration, executionAttempt, current, err.Error())
			return
		}
		if err != nil && strings.Contains(err.Error(), "without a terminal result") {
			e.observe(runID, node.ID, domain.TelemetryEvent{Category: "orchestration", Name: "agent.loop", Phase: "finish", Message: lang.Text("执行器未返回 result，按工作区产物继续门禁，不再重跑 Agent", "The executor returned no result. Continuing verification using workspace artifacts."), Attributes: map[string]any{"iteration": iteration}})
			err = nil
		}
		var submitted *domain.GateResult
		if err == nil && requiresSubmit {
			submitted, err = readGateResultFrom(outputs, submitPath)
			if err != nil || submitted == nil {
				firstProblem := lang.Text("未调用 submit_gate_result", "The agent did not call submit_gate_result")
				if err != nil {
					firstProblem = err.Error()
					if reported == nil {
						_ = clearGateResult(sb.Workspace(), submitPath)
					}
				}
				e.flushRunObservations(runID)
				resumable, _ := e.repo.RunProgress(runID)
				sessionID := ""
				if nr := resumable.Nodes[node.ID]; nr != nil {
					sessionID = strings.TrimSpace(nr.SessionID)
				}
				if sessionID == "" {
					err = domain.WithRunRecovery(fmt.Errorf(lang.Text("%s，且执行器没有返回可恢复的 CLI session ID", "%s, and the executor returned no resumable CLI session ID."), firstProblem), domain.RunRecoveryMissingResult)
				} else {
					e.observe(runID, node.ID, domain.TelemetryEvent{Category: "verification", Name: "gate.submit.missing", Phase: "progress", Level: "warn", Message: firstProblem + lang.Text("，恢复同一 CLI session 要求重新提交", ". Resuming the same CLI session to request a submission."), Attributes: map[string]any{"iteration": iteration, "sessionId": sessionID}})
					prevOutput := output
					output, err = runOnce(gateMissingRetryMarker)
					if dropLostSession() {
						output, err = runOnce("")
					} else if err == nil && domain.HasKnowledgeCitationMarkers(prevOutput) && !domain.HasKnowledgeCitationMarkers(output) {
						output = prevOutput
					}
					if err == nil {
						submitted, err = readGateResultFrom(outputs, submitPath)
						if err != nil {
							err = domain.WithRunRecovery(err, domain.RunRecoveryMissingResult)
						}
					}
				}
			}
			if err == nil && submitted == nil {
				err = domain.WithRunRecovery(errors.New(lang.Text("未收到 submit_gate_result，恢复 CLI session 后仍未提交", "The agent did not submit a result after resuming its CLI session.")), domain.RunRecoveryMissingResult)
			}
			if err != nil {
				failedAction = "human"
			} else {
				e.updateRun(runID, func(r *domain.Run) {
					if nr := r.Nodes[node.ID]; nr != nil {
						copy := *submitted
						nr.GateResult = &copy
					}
				})
				e.observe(runID, node.ID, domain.TelemetryEvent{Category: "verification", Name: "gate.submit.received", Phase: "finish", Message: lang.Text("收到 Agent 节点终态：", "Agent node result received: ") + submitted.Decision, Attributes: map[string]any{"decision": submitted.Decision, "reason": submitted.Reason}})
				err, failedAction, gateRejected = applyGateResult(submitted, node.RejectTo)
				if err != nil {
					// A terminal decision short-circuits artifact validation and
					// command gates below. Surface that explicitly so operators
					// can tell "objective evidence never ran" from "evidence ran
					// and failed" when auditing a failed or rejected node.
					skippedGates := 0
					for _, candidate := range gates {
						if strings.EqualFold(candidate.gate.Mode, "manual") || strings.EqualFold(candidate.gate.Mode, "submit") {
							continue
						}
						if verificationCommand(candidate.gate, effectiveNode.ArtifactOutputs) == "" {
							continue
						}
						skippedGates++
					}
					if skippedGates > 0 || len(effectiveNode.ArtifactOutputs) > 0 {
						e.observe(runID, node.ID, domain.TelemetryEvent{Category: "verification", Name: "gate.terminal", Phase: "finish", Level: "warn", Message: fmt.Sprintf("decision=%s; skipped by terminal decision (command gates %d, artifact contracts %d)", submitted.Decision, skippedGates, len(effectiveNode.ArtifactOutputs)), Attributes: map[string]any{"decision": submitted.Decision, "skippedGates": skippedGates, "artifactContracts": len(effectiveNode.ArtifactOutputs)}})
					}
				}
			}
		}
		if err == nil {
			err = completeRepositoryFallback()
		}
		if err == nil && repositoryPreview != nil && runnerID == "" {
			if localPreviewBuild == nil {
				localPreviewBuild, err = preview.InspectRepositoryBuild(sb.Workspace(), repositoryPreview)
			}
			if errors.Is(err, preview.ErrNoFrontendRepositories) {
				e.completeSkippedPreviewBuild(runID, node, executionGeneration, executionAttempt, current, err.Error())
				return
			}
			if err == nil {
				err = localPreviewBuild.PublishIndex()
			}
		}
		if err == nil {
			live, _ := e.repo.RunProgress(runID)
			var recovered []string
			if reported != nil || repositoryPreview == nil {
				recovered = recoverNodeOutputs(outputs, sb.Workspace(), live.Repository.LocalPath, effectiveNode)
			}
			if len(recovered) > 0 {
				e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.recovered", Phase: "progress", Message: lang.Text("从错误写入位置收回交付物：", "Recovered deliverables from the wrong location: ") + strings.Join(recovered, "；")})
			}
			if validateErr := validateArtifactOutputs(outputs, live, effectiveNode); validateErr != nil {
				err = fmt.Errorf("artifact contract: %w", validateErr)
			} else if len(effectiveNode.ArtifactOutputs) > 0 {
				e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.contract.validated", Phase: "finish", Message: lang.Text("产物契约校验通过", "Artifact verification passed."), Attributes: map[string]any{"contracts": len(effectiveNode.ArtifactOutputs), "iteration": iteration}})
			}
		}
		if err == nil {
			for _, candidate := range gates {
				gate := candidate.gate
				if strings.EqualFold(gate.Mode, "manual") || strings.EqualFold(gate.Mode, "submit") {
					continue
				}
				if strings.EqualFold(gate.Mode, domain.VerificationModeMR) {
					live, _ := e.repo.RunProgress(runID)
					mrErr := e.verifyRunMRs(live, gitTok, func(rc domain.RepositoryContext) (pushedWork, error) {
						target := executionTarget{Scope: domain.ExecutionScopeRepositories, Repository: &rc}
						out, execErr := gateExec(mrPendingCommand, target, executionTargetSink(func(event domain.TelemetryEvent) {
							event.Category = "verification"
							sink(event)
						}, target))
						if execErr != nil {
							return pushedWork{}, execErr
						}
						return parseMRPending(out)
					})
					if mrErr != nil {
						e.observe(runID, node.ID, domain.TelemetryEvent{Category: "verification", Name: "gate.mr.failed", Phase: "finish", Level: "error", Message: lang.Text("门禁未通过：", "Gate failed: ") + gate.Name, Attributes: map[string]any{"gateId": gate.ID, "gateName": gate.Name, "iteration": iteration, "detail": mrErr.Error()}})
						err = fmt.Errorf("verification %s: %w", gate.Name, mrErr)
						failedAction = candidate.onFailure
						if errors.Is(mrErr, errMRUnverifiable) {
							failedAction = "human"
						}
						gateRejected = failedAction == "reject"
						break
					}
					e.observe(runID, node.ID, domain.TelemetryEvent{Category: "verification", Name: "gate.mr.passed", Phase: "finish", Message: lang.Text("门禁通过：", "Gate passed: ") + gate.Name, Attributes: map[string]any{"gateId": gate.ID, "gateName": gate.Name, "iteration": iteration}})
					continue
				}
				gateCmd := verificationCommand(gate, effectiveNode.ArtifactOutputs)
				if gateCmd == "" {
					continue
				}
				gateSink := func(event domain.TelemetryEvent) {
					event.Category = "verification"
					if event.Attributes == nil {
						event.Attributes = map[string]any{}
					}
					event.Attributes["gateId"] = gate.ID
					event.Attributes["gateName"] = gate.Name
					event.Attributes["iteration"] = iteration
					event.Attributes["command"] = gateCmd
					switch event.Name {
					case "process.started":
						event.Message = lang.Text("门禁开始：", "Gate started: ") + gate.Name
					case "process.finished":
						if event.Level == "error" {
							event.Message = lang.Text("门禁未通过：", "Gate failed: ") + gate.Name
						} else {
							event.Message = lang.Text("门禁通过：", "Gate passed: ") + gate.Name
						}
					}
					sink(event)
				}
				verifyOutput, verifyErr := executeForTargets(current, gate.ExecutionScope, func(target executionTarget) (string, error) {
					return gateExec(gateCmd, target, executionTargetSink(gateSink, target))
				})
				if verifyErr != nil {
					detail := strings.TrimSpace(verifyOutput)
					if len(detail) > 2_000 {
						detail = textclip.Suffix(detail, 2_000)
					}
					if detail == "" {
						detail = "no command output"
					}
					err = &verificationCommandError{gate: gate.Name, command: gateCmd, cause: verifyErr, detail: detail}
					failedAction = candidate.onFailure
					gateRejected = failedAction == "reject"
				}
				if err != nil {
					break
				}
			}
		}
		if errors.Is(err, errRunnerExitUnconfirmed) || runtime.IsAgentTimeout(err) {
			// Do not self-correct, reject upstream or start another writer.
			failNode(err, false)
			return
		}
		if err == nil || iteration == maxIterations || ctx.Err() != nil || isArtifactHandoffFailure(err) {
			break
		}
		if failedAction != "loop" {
			e.observe(runID, node.ID, domain.TelemetryEvent{Category: "orchestration", Name: "agent.loop", Phase: "finish", Message: agentLoopSkipMessage(lang, failedAction), Attributes: map[string]any{"iteration": iteration, "onFailure": failedAction, "feedback": err.Error()}})
			break
		}
		loopFeedback = err.Error()
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "orchestration", Name: "agent.loop", Phase: "progress", Message: fmt.Sprintf(lang.Text("第 %d 轮未通过，进入自修正", "Attempt %d failed. Starting self-correction."), iteration), Attributes: map[string]any{"iteration": iteration, "maxIterations": maxIterations, "feedback": loopFeedback}})
	}
	if err != nil && ctx.Err() != nil {
		return
	}
	e.attachLoopRetro(runID, node.ID, retroWorkspace, lastIteration, err, failedAction)
	if err != nil {
		frozen := e.freezeAvailableArtifacts(runID, effectiveNode, executionAttempt, executionGeneration, sb.Workspace(), outputs, output)
		if ctx.Err() != nil || nodeSandboxInterrupted(err) {
			if ctx.Err() == nil {
				e.requeueInterruptedNode(runID, node.ID, executionAttempt, executionGeneration)
			}
			return
		}
		if isArtifactHandoffFailure(err) {
			failNode(err, false)
			return
		}
		commitWaiting := func(mutate func(*domain.Run)) bool {
			writeErr := e.updateRunErr(runID, mutate)
			if writeErr == nil || errors.Is(writeErr, repo.ErrRunLeaseLost) || errors.Is(writeErr, repo.ErrRunLeaseHeld) {
				return true
			}
			failNode(fmt.Errorf(lang.Text("保存节点等待确认状态失败（%v）：%w", "Could not save the node awaiting confirmation (%v): %w"), writeErr, err), false)
			return false
		}
		if errors.Is(err, runtime.ErrMaxTurns) || domain.RunRecoveryForError(err) == domain.RunRecoveryRetryDecision {
			if !commitWaiting(func(r *domain.Run) {
				nr := r.Nodes[node.ID]
				if !shouldCommitNodeOutcome(*r, nr, executionGeneration, executionAttempt, false) {
					return
				}
				nr.Output, nr.Error, nr.Status, nr.Activity, nr.FinishedAt = output, err.Error(), "waiting_approval", lang.Text("对话轮次用尽，等待确认是否重试", "Conversation turn limit reached. Waiting for a retry decision."), time.Now().UTC()
				nr.RecoveryState = domain.RunRecoveryRetryDecision
				markKnowledgeReadsCited(nr.KnowledgeReads, executionAttempt, output, frozen)
				e.event(r, node.ID, "agent.turns.exhausted", lang.Text("对话轮次已用尽，请确认是否重试本节点", "Conversation turn limit reached. Confirm whether to retry this node."))
			}) {
				return
			}
			e.persistCitedKnowledgeReads(runID, node.ID, executionAttempt)
			return
		}
		if failedAction == "human" {
			if !commitWaiting(func(r *domain.Run) {
				nr := r.Nodes[node.ID]
				if !shouldCommitNodeOutcome(*r, nr, executionGeneration, executionAttempt, false) {
					return
				}
				reason := humanDecisionReason(lang, node, nr.GateResult, err, execFailureOutput)
				activity := lang.Text("等待人工确认", "Waiting for human confirmation")
				if nr.GateResult != nil && strings.TrimSpace(nr.GateResult.ActionRequired) != "" {
					activity = lang.Text("等待人工确认：", "Waiting for human confirmation: ") + clipHumanGateDetail(nr.GateResult.ActionRequired)
				}
				nr.Output, nr.Error, nr.Status, nr.Activity, nr.FinishedAt = output, reason, "waiting_approval", activity, time.Now().UTC()
				nr.RecoveryState = domain.RunRecoveryForError(err)
				markKnowledgeReadsCited(nr.KnowledgeReads, executionAttempt, output, frozen)
				e.event(r, node.ID, "gate.waiting", lang.Text("Agent 请求人工确认：", "The agent requested human confirmation: ")+clipHumanGateDetail(reason))
			}) {
				return
			}
			e.persistCitedKnowledgeReads(runID, node.ID, executionAttempt)
			return
		}
		if maxIterations > 1 && loopOnExhausted == "human" {
			if !commitWaiting(func(r *domain.Run) {
				nr := r.Nodes[node.ID]
				if !shouldCommitNodeOutcome(*r, nr, executionGeneration, executionAttempt, false) {
					return
				}
				reason := humanLoopExhaustedReason(lang, node, lastIteration, maxIterations, failedAction, err, execFailureOutput)
				activity := humanLoopExhaustedActivity(lang, lastIteration, maxIterations, failedAction)
				nr.Output, nr.Error, nr.Status, nr.Activity, nr.FinishedAt = output, reason, "waiting_approval", activity, time.Now().UTC()
				nr.RecoveryState = domain.RunRecoveryForError(err)
				markKnowledgeReadsCited(nr.KnowledgeReads, executionAttempt, output, frozen)
				e.event(r, node.ID, "agent.loop.exhausted", lang.Text("转人工判断：", "Human decision requested: ")+reason)
			}) {
				return
			}
			e.persistCitedKnowledgeReads(runID, node.ID, executionAttempt)
			return
		}
		e.markNodeKnowledgeReads(runID, node.ID, executionGeneration, executionAttempt, output, frozen)
		failNode(err, failedAction == "reject" || (failedAction == "" && allowRejectOnFailure(node, err, gateRejected)))
		return
	}
	manualGateName := ""
	for _, candidate := range gates {
		gate := candidate.gate
		if gate.Mode == "manual" && gate.Required {
			if manualGateName == "" {
				manualGateName = gate.Name
			}
			continue
		}
	}
	current, _ = e.repo.RunProgress(runID)
	artifacts, err := collectArtifactsMode(outputs, current, effectiveNode, output, false, func(warning string) {
		sink(domain.TelemetryEvent{Category: "artifact", Name: "artifact.optional.skipped", Phase: "finish", Level: "warn", Message: warning})
	})
	if err != nil {
		e.markNodeKnowledgeReads(runID, node.ID, executionGeneration, executionAttempt, output, nil)
		failNode(fmt.Errorf("artifact contract: %w", err), nodeRejects(node) && !isArtifactHandoffFailure(err))
		return
	}
	var route domain.RouteValues
	if nr := current.Nodes[node.ID]; nr != nil && nr.GateResult != nil {
		route = nr.GateResult.Route
	}
	if (node.Type == "script" || node.Type == "command") && len(routeLabels(wf, node.ID)) > 0 {
		routeFile := scriptRouteFile(current, node.ID, executionAttempt)
		raw, readErr := outputs.readFile(routeFile)
		if readErr == nil {
			var result struct {
				Route domain.RouteValues `json:"route"`
			}
			if err := json.Unmarshal(raw, &result); err != nil {
				failNode(fmt.Errorf(lang.Text("路由文件无效: %w", "Invalid route file: %w"), err), false)
				return
			}
			route = result.Route
		} else if !errors.Is(readErr, os.ErrNotExist) {
			failNode(fmt.Errorf(lang.Text("读取路由文件: %w", "Read the route file: %w"), readErr), false)
			return
		}
	}
	decision, routeErr := e.decideNodeRoute(ctx, runID, wf, node, route, artifacts)
	if routeErr != nil {
		failNode(routeErr, false)
		return
	}
	if !shouldCommitNodeOutcome(current, current.Nodes[node.ID], executionGeneration, executionAttempt, true) {
		return
	}
	var outcomeNode *domain.NodeRun
	commit := func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if !shouldCommitNodeOutcome(*r, nr, executionGeneration, executionAttempt, true) {
			return
		}
		outcomeNode = nr
		r.Artifacts = append(r.Artifacts, artifacts...)
		nr.RouteDecision = decision
		nr.Output = output
		nr.Error = ""
		markKnowledgeReadsCited(nr.KnowledgeReads, executionAttempt, output, artifacts)
		if manualGateName != "" {
			nr.Status = "waiting_approval"
			nr.RecoveryState = domain.RunRecoveryNone
			nr.Activity = lang.Text("等待人工验证：", "Waiting for manual verification: ") + manualGateName
			nr.FinishedAt = time.Now().UTC()
			e.event(r, node.ID, "gate.waiting", lang.Text("等待人工验证：", "Waiting for manual verification: ")+manualGateName)
		} else {
			nr.Status = "succeeded"
			nr.FinishedAt = time.Now().UTC()
			e.event(r, node.ID, "node.succeeded", node.Name+lang.Text(" 已完成", " completed"))
		}
	}
	commitErr := e.updateRunErr(runID, commit)
	if commitErr != nil && outcomeNode != nil && ctx.Err() == nil && !errors.Is(commitErr, repo.ErrRunLeaseLost) {
		required := requiredNodeArtifacts(wf, effectiveNode, artifacts)
		if len(required) < len(artifacts) {
			cause := commitErr
			artifacts = required
			outcomeNode = nil
			commitErr = e.updateRunErr(runID, commit)
			if commitErr == nil && outcomeNode != nil {
				sink(domain.TelemetryEvent{Category: "artifact", Name: "artifact.optional.skipped", Phase: "finish", Level: "warn",
					Message: fmt.Sprintf(lang.Text("可选产物归档失败，必需产物、路由依据和节点终态已保存：%v", "Could not archive optional artifacts. Required artifacts, routing evidence, and the node result were saved: %v"), cause)})
			}
		}
	}
	if outcomeNode == nil {
		return
	}
	if commitErr != nil {
		if ctx.Err() == nil && !errors.Is(commitErr, repo.ErrRunLeaseLost) {
			failure := fmt.Errorf("%w：%w", errNodeArtifactCommit, commitErr)
			e.observe(runID, node.ID, domain.TelemetryEvent{
				Category: "orchestration", Name: "node.commit.failed", Phase: "finish", Level: "error", Message: failure.Error(),
			})
			e.nodeFailedAt(runID, node, outcomeNode.Attempt, executionGeneration, failure, false)
		}
		return
	}
	e.persistCitedKnowledgeReads(runID, node.ID, executionAttempt)
	if decision != nil {
		var selected []domain.WorkflowEdge
		for i, edge := range wf.Edges {
			if edge.Source == node.ID && routeEdgeSelected(decision, edge, i) {
				selected = append(selected, edge)
			}
		}
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "orchestration", Name: "route.decided", Phase: "finish", Message: fmt.Sprintf(lang.Text("路由决策：%v", "Route decision: %v"), decision.Values), Attributes: map[string]any{"route": decision.Values, "selectedEdges": decision.SelectedEdges, "matchedEdges": selected}})
	}
	for _, artifact := range artifacts {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.published", Phase: "finish", Message: artifact.Name, Attributes: map[string]any{"artifactId": artifact.ID, "path": artifact.Path, "mediaType": artifact.MediaType, "size": artifact.Size, "sha256": artifact.SHA256}})
	}
	if manualGateName != "" {
		return
	}
	if domain.IsPreviewBuildNode(node.ID) {
		e.archivePreviewAfterBuild(runID)
	}
}

// archivePreviewAfterBuild publishes the static site as soon as the build
// node succeeds. Later gates, including demo confirmation, can open it while
// the run is still waiting.
func (e *Engine) archivePreviewAfterBuild(runID string) {
	if e.preview == nil {
		return
	}
	current, ok := e.repo.RunState(runID)
	if !ok || !current.WorkflowSnapshot.Preview.Static() {
		return
	}
	nr := current.Nodes[domain.PreviewBuildNodeID]
	if nr == nil || nr.Status != "succeeded" {
		return
	}
	e.preview.ArchiveBuiltPreview(current)
}

func (e *Engine) completeSkippedPreviewBuild(runID string, node domain.WorkflowNode, executionGeneration, executionAttempt int, current domain.Run, evidence string) {
	lang := locale.Language(current.ExecutionContext.Language)
	reason := lang.Text("工作区没有前端工程，已跳过预览", "Preview skipped because the workspace has no frontend project.")
	if extra := strings.TrimSpace(evidence); extra != "" {
		reason = reason + "（" + extra + "）"
	}
	if e.preview != nil {
		e.preview.Skip(current, reason)
	}
	output := lang.Text("# 前端预览\n\n已跳过：工作区没有可构建的前端工程。业务交付不受影响。\n", "# Frontend preview\n\nThe workspace has no buildable frontend project. The rest of delivery can continue.\n")
	if extra := strings.TrimSpace(evidence); extra != "" {
		output += "\n" + extra + "\n"
	}
	e.observe(runID, node.ID, domain.TelemetryEvent{
		Category: "preview", Name: "preview.skipped", Phase: "finish", Message: reason,
	})
	e.updateRun(runID, func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if !shouldCommitNodeOutcome(*r, nr, executionGeneration, executionAttempt, true) {
			return
		}
		nr.Output = output
		nr.Error = ""
		nr.Status = "succeeded"
		nr.FinishedAt = time.Now().UTC()
		e.event(r, node.ID, "node.succeeded", node.Name+lang.Text(" 已跳过（非前端仓库）", " skipped (no frontend project)"))
	})
}

func scriptLanguageLabel(language string) string {
	if language == "python" {
		return "Python"
	}
	return "Shell"
}

// dropLostCLISession forgets a resume target the executor can no longer
// open. Deploy and a move onto another machine both leave the previous
// session id behind. The CLI then exits with "No conversation found", which
// has no terminal result, and the missing submit_gate_result path would
// otherwise park the node on an empty human confirmation.
func (e *Engine) dropLostCLISession(lang locale.Language, runID, nodeID, output string, err error) bool {
	if !lostCLISession(output, err) {
		return false
	}
	dropped := false
	e.updateRun(runID, func(r *domain.Run) {
		nr := r.Nodes[nodeID]
		if nr == nil || (strings.TrimSpace(nr.SessionID) == "" && strings.TrimSpace(nr.ResumeSessionID) == "") {
			return
		}
		nr.SessionID = ""
		nr.ResumeSessionID = ""
		dropped = true
		e.event(r, nodeID, "agent.session.dropped", lang.Text("原来的 CLI 会话已不在这台执行机器上，本节点将重新开始", "The original CLI session is unavailable on this machine. Restarting the node."))
	})
	if dropped {
		e.observe(runID, nodeID, domain.TelemetryEvent{
			Category: "lifecycle", Name: "agent.session.dropped", Phase: "progress", Level: "warn",
			Message: lang.Text("CLI 会话不存在，已放弃续跑并重新开始本节点", "The CLI session is missing. The node will run from the start."),
		})
	}
	return dropped
}

// dsh prints this diagnostic on a failed --session-id resume. A successful
// response can quote the same text when explaining an earlier failure.
var missingDSHSession = regexp.MustCompile(`(?i)\bdsh: session "([^"\r\n]+)" does not exist; omit --session-id to start a new session\b`)

func lostCLISession(output string, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, runtime.ErrAgentExitUnconfirmed) || runtime.IsAgentTimeout(err) {
		return false
	}
	msg := strings.ToLower(output)
	if err != nil {
		msg += "\n" + strings.ToLower(err.Error())
		if missingDSHSession.MatchString(msg) {
			return true
		}
	}
	return strings.Contains(msg, "no conversation found") ||
		strings.Contains(msg, "session not found") ||
		strings.Contains(msg, "no such session") ||
		strings.Contains(msg, "conversation does not exist")
}

func (e *Engine) markNodeKnowledgeReads(runID, nodeID string, generation, attempt int, output string, artifacts []domain.Artifact) {
	e.updateRun(runID, func(r *domain.Run) {
		nr := r.Nodes[nodeID]
		if !shouldCommitNodeOutcome(*r, nr, generation, attempt, false) {
			return
		}
		if nr.Output == "" && output != "" {
			nr.Output = output
		}
		markKnowledgeReadsCited(nr.KnowledgeReads, attempt, output, artifacts)
	})
	e.persistCitedKnowledgeReads(runID, nodeID, attempt)
}

func (e *Engine) persistCitedKnowledgeReads(runID, nodeID string, attempt int) {
	if e.repo == nil {
		return
	}
	run, ok := e.repo.RunState(runID)
	if !ok {
		return
	}
	nr := run.Nodes[nodeID]
	if nr == nil {
		return
	}
	var citedReads []domain.KnowledgeRead
	for _, read := range nr.KnowledgeReads {
		if read.Attempt == attempt {
			citedReads = append(citedReads, read)
		}
	}
	if len(citedReads) > 0 {
		_ = knowledge.NewUsageCounter(e.repo).MarkCited(context.Background(), run.ExecutionContext.ResponsibleUserID, citedReads)
	}
}

func markKnowledgeReadsCited(reads []domain.KnowledgeRead, attempt int, output string, artifacts []domain.Artifact) {
	sources := make([]domain.KnowledgeCitationSource, 0, 1+len(artifacts))
	sources = append(sources, domain.KnowledgeCitationSource{Label: "节点输出", Content: output})
	for _, artifact := range artifacts {
		label := strings.TrimSpace(artifact.Path)
		if label == "" {
			label = strings.TrimSpace(artifact.Name)
		}
		sources = append(sources, domain.KnowledgeCitationSource{Label: label, Content: artifact.Content})
	}
	for i := range reads {
		if reads[i].Attempt != attempt {
			continue
		}
		domain.MarkKnowledgeReadCitedSources(&reads[i], sources)
	}
}

func clipHumanGateDetail(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	const limit = 300
	if len(detail) <= limit {
		return detail
	}
	return textclip.Prefix(detail, limit) + "…"
}

// agentLoopSkipMessage explains why a failed iteration does not self-correct.
// Only a gate configured with onFailure=loop retries; any other gate policy is
// named, and a failure no gate decided (the executor itself failed) says so
// instead of naming an empty policy.
func agentLoopSkipMessage(lang locale.Language, failedAction string) string {
	if failedAction == "" {
		return lang.Text("本轮执行失败（不是门禁未通过），不进入自修正", "The executor failed. No verification gate requested self-correction.")
	}
	return lang.Text("门禁失败策略为 ", "The gate failure policy is ") + failedAction + lang.Text("，跳过自修正", ". Skipping self-correction.")
}

// agentLoopHumanMessage prefixes the hand-off to a person when a looping role
// stops. It claims the self-correction budget is spent only when every
// iteration actually ran, and names the gate policy when a gate (rather than
// the executor) ended the loop early, matching agentLoopSkipMessage.
func agentLoopHumanMessage(lang locale.Language, iterations, maxIterations int, failedAction string) string {
	if iterations >= maxIterations {
		return lang.Text("Agent 自修正次数已耗尽，转人工判断：", "The agent reached its self-correction limit. Requesting a human decision: ")
	}
	if failedAction == "" {
		return fmt.Sprintf(lang.Text("Agent 第 %d 轮执行失败，未进入自修正，转人工判断：", "The agent failed on attempt %d. Requesting a human decision: "), iterations)
	}
	return fmt.Sprintf(lang.Text("Agent 第 %d 轮门禁未通过（失败策略为 %s），未进入自修正，转人工判断：", "The gate failed on attempt %d with failure policy %s. Requesting a human decision: "), iterations, failedAction)
}

// execFailureDetail keeps the last error line the executor wrote during one
// invocation so a human hand-off can name the failure (expired quota, missing
// credential, ...) instead of only the process exit status.
func execFailureDetail(event domain.TelemetryEvent) string {
	if event.Category != "process" || event.Level != "error" || event.Name == "process.finished" {
		return ""
	}
	msg := strings.Join(strings.Fields(event.Message), " ")
	if msg == "" || isBareExitStatus(msg) {
		return ""
	}
	const limit = 400
	if len(msg) > limit {
		msg = msg[:limit] + "…"
	}
	return msg
}

func isBareExitStatus(text string) bool {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "exit status ") {
		return false
	}
	code := strings.TrimPrefix(text, "exit status ")
	if code == "" {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func clipHumanWaitDetail(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	const limit = 800
	if len(detail) <= limit {
		return detail
	}
	return detail[:limit] + "…"
}

// summarizeExecError extracts the decisive detail from an execution error.
// Gate command failures embed the command output (findings JSON, stderr) after
// "exit status N (...)"; keeping only that detail avoids burying the reason
// behind the command line.
func summarizeExecError(err error) string {
	if err == nil {
		return ""
	}
	text := strings.Join(strings.Fields(err.Error()), " ")
	if i := strings.Index(text, "exit status "); i >= 0 {
		rest := text[i:]
		if j := strings.Index(rest, "("); j >= 0 && strings.HasSuffix(rest, ")") {
			detail := strings.TrimSpace(strings.TrimSuffix(rest[j+1:], ")"))
			if detail != "" && detail != "no command output" {
				return detail
			}
		}
	}
	return text
}

// waitErrorDetail picks the best available failure detail from the execution
// error and the executor's own error output.
func waitErrorDetail(lang locale.Language, err error, execDetail string) string {
	detail := summarizeExecError(err)
	if (detail == "" || isBareExitStatus(detail)) && execDetail != "" {
		detail = execDetail
	}
	if detail == "" {
		detail = lang.Text("未记录失败原因，请查看该节点的 Worker 日志", "No failure detail was recorded; check the step's Worker logs")
	}
	return clipHumanWaitDetail(detail)
}

// humanActionGuidance spells out what each approval action does to the run so
// the operator can choose deliberately.
func humanActionGuidance(lang locale.Language, node domain.WorkflowNode) string {
	text := lang.Text("可选操作：确认通过＝接受当前结果继续下游；重跑本节点＝重新执行本节点", "Available actions: Approve = accept the current result and continue downstream; Retry = run this step again")
	if strings.TrimSpace(node.RejectTo) != "" {
		text += fmt.Sprintf(lang.Text("；退回上游「%s」＝打回该步骤重做", "; Send back to “%s” = reopen that step"), node.RejectTo)
	}
	return text
}

func humanLoopExhaustedActivity(lang locale.Language, iterations, maxIterations int, failedAction string) string {
	switch {
	case failedAction == "":
		return fmt.Sprintf(lang.Text("第 %d 轮执行失败，等待人工判断", "Attempt %d failed; waiting for a human decision"), iterations)
	case failedAction == "loop" && iterations >= maxIterations:
		return fmt.Sprintf(lang.Text("门禁连续 %d 轮未通过，等待人工判断", "Gates failed %d times; waiting for a human decision"), maxIterations)
	default:
		return lang.Text("门禁未通过，等待人工判断", "Gate failed; waiting for a human decision")
	}
}

// humanLoopExhaustedReason explains why a looping Agent stopped for a person:
// which attempt failed, whether a gate or the executor failed, the decisive
// detail, and what each decision does next.
func humanLoopExhaustedReason(lang locale.Language, node domain.WorkflowNode, iterations, maxIterations int, failedAction string, err error, execDetail string) string {
	detail := waitErrorDetail(lang, err, execDetail)
	var reason string
	switch {
	case failedAction == "":
		reason = fmt.Sprintf(lang.Text("第 %d 轮执行失败（未进入自修正）：%s", "Attempt %d failed before self-correction: %s"), iterations, detail)
	case failedAction == "loop" && iterations >= maxIterations:
		reason = fmt.Sprintf(lang.Text("门禁连续 %d 轮未通过（自修正次数已耗尽）：%s", "Gates failed on %d consecutive attempts (self-correction limit reached): %s"), iterations, detail)
	default:
		reason = fmt.Sprintf(lang.Text("第 %d 轮门禁未通过（失败策略为 %s，未进入自修正）：%s", "The gate failed on attempt %d with policy %s before self-correction: %s"), iterations, failedAction, detail)
	}
	end := lang.Text("。", ". ")
	return reason + end + humanActionGuidance(lang, node) + end
}

// humanDecisionReason explains a human-decision hand-off: the Agent's pending
// question and assessment, plus any objective execution detail.
func humanDecisionReason(lang locale.Language, node domain.WorkflowNode, gate *domain.GateResult, err error, execDetail string) string {
	parts := make([]string, 0, 4)
	if gate != nil {
		if action := strings.TrimSpace(gate.ActionRequired); action != "" {
			parts = append(parts, lang.Text("需要确认：", "Needs your decision: ")+clipHumanGateDetail(action))
		}
		if reason := strings.TrimSpace(gate.Reason); reason != "" {
			parts = append(parts, lang.Text("Agent 说明：", "Agent note: ")+clipHumanWaitDetail(reason))
		}
		if summary := strings.TrimSpace(gate.Summary); summary != "" {
			parts = append(parts, lang.Text("摘要：", "Summary: ")+clipHumanWaitDetail(summary))
		}
	}
	detail := summarizeExecError(err)
	if (detail == "" || isBareExitStatus(detail)) && execDetail != "" {
		detail = execDetail
	}
	if detail != "" && !isBareExitStatus(detail) {
		parts = append(parts, lang.Text("执行信息：", "Execution detail: ")+clipHumanWaitDetail(detail))
	}
	if len(parts) == 0 {
		parts = append(parts, lang.Text("Agent 请求人工确认，未记录具体原因，请查看节点产物与日志", "The agent requested human confirmation without recording a reason; check the deliverables and logs"))
	}
	sep := lang.Text("；", "; ")
	end := lang.Text("。", ". ")
	return strings.Join(parts, sep) + end + humanActionGuidance(lang, node) + end
}
