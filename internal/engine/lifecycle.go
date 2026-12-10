package engine

import (
	"context"
	"log"
	"strings"
	"time"

	"agentflow/internal/domain"
)

type graphFinishReason uint8

const (
	finishOther graphFinishReason = iota
	finishFailedNode
	finishAllSinksSkipped
)

const allSinksSkippedMessage = "所有终点节点均被跳过，流程无法完成"

func continuingInterruptedAttempt(nr *domain.NodeRun) bool {
	if nr == nil || nr.Attempt <= 0 || strings.TrimSpace(nr.Error) != "" {
		return false
	}
	return strings.Contains(nr.Activity, "等待恢复")
}

func resetNodeForResume(r *domain.Run, nr *domain.NodeRun, activity string) {
	if nr == nil {
		return
	}
	switch nr.Status {
	case "running", "pending_input":
	default:
		return
	}
	nr.Status = "pending"
	nr.Error = ""
	nr.Activity = activity
	script := false
	for _, node := range r.WorkflowSnapshot.Nodes {
		if node.ID == nr.NodeID && isScriptNode(node) {
			script = true
			break
		}
	}
	if script {
		nr.ResumeSessionID = ""
		return
	}
	if sid := strings.TrimSpace(nr.SessionID); sid != "" {
		nr.ResumeSessionID = sid
	}
}

func resetInFlightNodesForResume(r *domain.Run, activity string) {
	if r == nil {
		return
	}
	for _, nr := range r.Nodes {
		resetNodeForResume(r, nr, activity)
	}
}

// settleStatusForCompletedGraph reports the terminal run status when every
// snapshot node is already finished and nothing is in flight. An empty graph
// is not settled: ResumeInterruptedRuns uses that case to recover orphans
// whose workflow snapshot was never frozen.
func settleStatusForCompletedGraph(wf domain.WorkflowDefinition, r domain.Run) (status, msg string, reason graphFinishReason, ok bool) {
	if wf.CollaborationMode == "group" || len(wf.Nodes) == 0 || r.HasActiveNode() {
		return "", "", finishOther, false
	}
	if allSucceeded(wf, r) {
		return "succeeded", "流水线执行完成", finishOther, true
	}
	if allRoutingFinished(wf, r) {
		return "failed", allSinksSkippedMessage, finishAllSinksSkipped, true
	}
	if hasWaiting(wf, r) {
		return "", "", finishOther, false
	}
	if hasFailed(wf, r) {
		return "failed", pipelineFailedMessage, finishFailedNode, true
	}
	return "", "", finishOther, false
}

// pipelineFailedMessage is the settle reason used when a node is still failed
// and nothing is left to run. A rework can clear that failure before the
// settle is written; callers must drop the settle in that case.
const pipelineFailedMessage = "流水线执行失败"

// scheduledIntegratePending reports that a scheduled run still has to merge its
// work branch into the integration branch. Node success is not the end of that
// run: integrateScheduledRun performs the merge afterwards. Marking the run
// succeeded in that window deletes the checkout while the push is using it.
func scheduledIntegratePending(r domain.Run) bool {
	if strings.TrimSpace(r.ExecutionContext.ScheduleJobID) == "" {
		return false
	}
	for _, rc := range r.RepositoryContexts() {
		if strings.TrimSpace(rc.IntegrateBranch) != "" && strings.TrimSpace(rc.WorkBranch) != "" {
			return true
		}
	}
	return false
}

func canSettleUnowned(r domain.Run, status string) bool {
	if status == "succeeded" && scheduledIntegratePending(r) {
		return false
	}
	got, _, _, ok := settleStatusForCompletedGraph(workflowForRun(nil, r), r)
	return ok && got == status
}

func (e *Engine) stopRunScheduler(runID string) {
	e.mu.Lock()
	cancel := e.running[runID]
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (e *Engine) isRunSchedulerActive(runID string) bool {
	e.mu.Lock()
	_, ok := e.running[runID]
	e.mu.Unlock()
	return ok
}

// forceTerminate settles a run whose aggregate status disagrees with in-flight
// workers, for example after a partial failure or split-brain recovery.
func (e *Engine) forceTerminate(runID, status, msg string) {
	e.stopRunScheduler(runID)
	e.updateRun(runID, func(r *domain.Run) {
		now := time.Now().UTC()
		for _, nr := range r.Nodes {
			if nr == nil {
				continue
			}
			switch nr.Status {
			case "running", "pending_input", "waiting_approval":
				if status == "cancelled" {
					nr.Status = "cancelled"
					nr.Error = ""
					nr.Activity = "已由用户取消"
				} else {
					nr.Status = "failed"
					nr.Error = msg
					nr.RecoveryState = domain.RunRecoveryNone
				}
				nr.FinishedAt = now
			}
		}
		if status == "cancelled" || !domain.TerminalRunStatus(r.Status) {
			r.Status = status
			e.event(r, "", "run."+status, msg)
		}
	})
	if status == "succeeded" || status == "cancelled" {
		if status == "succeeded" && e.preview != nil {
			if current, ok := e.repo.RunState(runID); ok && e.preview.BeginFinalization(current) {
				return
			}
		}
		e.cleanupRunWorkspace(runID)
	}
}

func orphanSettleStatus(reason string) string {
	if strings.Contains(reason, "手动终止") || strings.Contains(reason, "取消") {
		return "cancelled"
	}
	return "failed"
}

// deliveryMRsFromRun resolves one delivery MR per run repository: Gongfeng
// lookup by work branch first, MR-bearing artifacts of the same project next.
func (e *Engine) deliveryMRsFromRun(run domain.Run) []domain.DeliveryMR {
	run = e.withMRArtifactBodies(run)
	var byBranch func(domain.RepositoryContext) (domain.DeliveryMR, bool)
	if e.FindBranchMR != nil {
		// Resolve delivery MRs with the credentials the run pushed with, so
		// repositories in projects whose Owner has no stored credential (for
		// example an ownerless project) still resolve their delivery MR. A
		// bare engine without a store (unit tests) resolves none and the
		// lookup falls back to its own identity.
		credentials := map[string]domain.GitHTTPExecutionCredential{}
		if e.repo != nil {
			credentials = e.repo.GitHTTPCredentialSecrets(context.Background(), run.ExecutionContext.ResponsibleUserID)
		}
		byBranch = func(rc domain.RepositoryContext) (domain.DeliveryMR, bool) {
			mr, ok, err := e.FindBranchMR(rc.GongfengProjectID, rc.WorkBranch, gitRunToken(credentials, rc))
			if err != nil {
				log.Printf("resolve delivery MR run=%s project=%s branch=%s: %v", run.ID, rc.GongfengProjectID, rc.WorkBranch, err)
				return domain.DeliveryMR{}, false
			}
			return mr, ok
		}
	}
	return domain.ResolveRunDeliveryMRs(run, byBranch)
}

// withMRArtifactBodies loads the stored bodies of MR-bearing artifacts that
// arrive without content (blob-backed or summary loads), since MR links are
// parsed from those bodies.
func (e *Engine) withMRArtifactBodies(run domain.Run) domain.Run {
	run.Artifacts = append([]domain.Artifact(nil), run.Artifacts...)
	for i, artifact := range run.Artifacts {
		if artifact.Content != "" || domain.MRArtifactPriority(artifact.Name, artifact.Path, artifact.NodeID) <= 0 {
			continue
		}
		if stored, ok := e.repo.Artifact(run.ID, artifact.ID); ok {
			run.Artifacts[i] = stored
		}
	}
	return run
}
