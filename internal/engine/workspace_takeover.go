package engine

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A handoff is a decision on one parked attempt, not a general-purpose
// checkout lock. In particular, it cannot pick a downstream delivery node.
type WorkspaceHandoff struct {
	MachineName string                       `json:"machineName,omitempty"`
	NodeID      string                       `json:"nodeId"`
	Attempt     int                          `json:"attempt"`
	ReworkCount int                          `json:"reworkCount"`
	Actions     []string                     `json:"actions"`
	Targets     domain.ApprovalReplayTargets `json:"targets"`
}

// An interrupted agent can have already read now-stale source code. Give
// its replacement a fresh prompt even when the workflow omits {{feedback}}.
const handoffRescan = "人工接管期间文件已变化。先重新读取各仓库当前代码、提交和 Git 差异（暂存、未暂存、新增），保留人工修改。以当前现场为准，重新核实相关测试和结论，不沿用旧结论。"

func (e *Engine) CancelWorkspaceTakeover(id string, revision int, actor int64, admin bool) error {
	if err := e.repo.CancelWorkspaceTakeover(id, revision, actor, admin); err != nil {
		return err
	}
	e.publish(id)
	e.PromoteQueuedRunsAsync()
	return nil
}

func WorkspaceHandoffFor(r domain.Run, actor int64, now time.Time) WorkspaceHandoff {
	var plan WorkspaceHandoff
	active := r.Status == "running" && !r.PauseRequested && r.WorkspaceTakeover == nil
	if actor <= 0 || r.IsWorkspace() || r.ExecutionContext.ParentRunID != "" || r.WorkflowID == domain.FreeCollaborationWorkflowID ||
		(!active && (r.Status != "waiting" || r.HasActiveNode())) || r.HistoricalGroup() || sharesWorkspace(r) || r.CancelRequested {
		return plan
	}
	for id, n := range r.Nodes {
		if n == nil {
			continue
		}
		if n.ChildRunID != "" {
			return WorkspaceHandoff{}
		}
		if active && (n.Status == "waiting_approval" || n.Status == "pending_input") {
			return WorkspaceHandoff{}
		}
		if (!active && n.Status != "waiting_approval") || (active && n.Status != "running") {
			continue
		}
		if plan.NodeID != "" || n.RecoveryKind() != "" || n.AwaitingRetryDecision() {
			return WorkspaceHandoff{}
		}
		plan.NodeID = id
		plan.Attempt, plan.ReworkCount = n.Attempt, n.ReworkCount
	}
	if plan.NodeID == "" {
		return plan
	}
	if r.PauseRequested || active {
		// A paused development step has not succeeded. Never skip over it
		// straight to review, and never resume a paused deploy from here.
		if (!active && !isUserPausedNode(r.Nodes[plan.NodeID])) || !slices.ContainsFunc(r.WorkflowSnapshot.Nodes, func(n domain.WorkflowNode) bool {
			return n.ID == plan.NodeID && n.Type == "agent" && (n.MetricStage == "development" || n.MetricStage == "testing")
		}) {
			return WorkspaceHandoff{}
		}
		if active {
			plan.Actions = []string{"pause_claim"}
			return plan
		}
	} else {
		plan.Targets = r.ApprovalReplayTargets(plan.NodeID)
		if plan.Targets.ReviewID == "" {
			return WorkspaceHandoff{}
		}
	}
	t := r.WorkspaceTakeover
	if !t.Protected(now) {
		plan.Actions = []string{"claim"}
	} else if t.OwnerID == actor && t.NodeID == plan.NodeID {
		plan.Actions = []string{"renew", "return"}
		if r.PauseRequested {
			plan.Actions = append(plan.Actions, "resume")
		} else {
			plan.Actions = append(plan.Actions, "review")
			if plan.Targets.EditID != "" {
				plan.Actions = append(plan.Actions, "develop")
			}
		}
	}
	return plan
}

// Reuse the bounded, checksum-verified checkpoint stream on existing Runners.
// Do not buffer an archive in memory, extract into the checkout or persist it.
func (e *Engine) takeoverFingerprint(ctx context.Context, r domain.Run) (string, error) {
	if e.defaultExecutionRunner(r) == "" && !e.foreignWorkspaceBind(r) {
		root, reason := e.LocalRunWorkspace(r)
		if reason != "" {
			return "", errors.New(reason)
		}
		return runtime.WorkspaceContentFingerprint(ctx, root)
	}
	response, err := e.requestCheckpointExport(ctx, r, nil, true)
	if err != nil {
		return "", err
	}
	if err = workspaceCheckpointResponseError(response); err != nil {
		return "", err
	}
	var result struct {
		Digest string `json:"contentFingerprint"`
	}
	if err = json.Unmarshal(response.Payload, &result); err != nil {
		return "", err
	}
	if result.Digest != "" {
		if !validWorkspaceFingerprint(result.Digest) {
			return "", errors.New("执行机器返回无效工作区摘要")
		}
		return result.Digest, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := e.readCheckpointExport(ctx, r, response, writer)
		_ = writer.CloseWithError(err)
		done <- err
	}()
	fingerprint, err := runtime.CheckpointContentFingerprint(ctx, reader)
	_ = reader.CloseWithError(err)
	if err != nil {
		cancel()
	}
	if transferErr := <-done; err == nil && transferErr != nil {
		return "", transferErr
	}
	return fingerprint, err
}

func validWorkspaceFingerprint(value string) bool {
	raw, ok := strings.CutPrefix(value, "content-v1:")
	if !ok || len(raw) != 64 {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

func (e *Engine) storedWorkspaceFingerprint(ctx context.Context, run domain.Run) (string, error) {
	if meta, ok := e.repo.WorkspaceCheckpoint(run.ID); ok && meta.RunnerLocal() {
		return e.accessRunnerCheckpoint(ctx, run, meta, domain.RunnerWorkspaceOperationCheckpointRead, true)
	}
	source, err := e.repo.OpenWorkspaceCheckpointArchive(run.ID)
	if err != nil {
		return "", err
	}
	defer source.Close()
	return runtime.CheckpointContentFingerprint(ctx, workspaceCheckpointContextReader{ctx, source})
}

// A non-empty directory can be an interrupted restore, or just a file an
// external editor recreated after reclamation. Never unmark a partial checkout.
// Existing completed conversation restores still preserve subsequent edits.
func (e *Engine) verifySurvivingWorkspace(ctx context.Context, r domain.Run) error {
	if (r.Status != "waiting" && !r.RetainsCancelledWorkspace()) || r.IsWorkspace() || sharesWorkspace(r) {
		return e.verifyStoredCheckpoint(ctx, r.ID)
	}
	expected, err := e.storedWorkspaceFingerprint(ctx, r)
	if err != nil {
		return err
	}
	current, err := e.takeoverFingerprint(ctx, r)
	if err != nil {
		return err
	}
	if expected != current {
		return errors.New("工作区残留文件与已保存快照不一致，已保留快照和原目录。请先将残留目录移出工作区，再重试恢复")
	}
	return nil
}

func (e *Engine) pauseForHandoff(ctx context.Context, r domain.Run, node string, actor int64) (domain.Run, error) {
	paused, err := e.repo.RequestHandoffPause(r.ID, r.Revision)
	if err != nil {
		return domain.Run{}, err
	}
	if err = e.interruptForPause(paused); err != nil {
		return domain.Run{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for {
		cur, err := e.repo.RunWithNodes(r.ID)
		if err != nil {
			return domain.Run{}, err
		}
		n := cur.Nodes[node]
		if !cur.PauseRequested || cur.CancelRequested || n == nil || n.Attempt != r.Nodes[node].Attempt || n.ReworkCount != r.Nodes[node].ReworkCount {
			return domain.Run{}, ErrNodeDecisionChanged
		}
		if cur.Status == "waiting" && e.sopWorkspaceTreeIdle(cur) {
			p := WorkspaceHandoffFor(cur, actor, time.Now())
			if p.NodeID != node || !slices.Contains(p.Actions, "claim") {
				return domain.Run{}, ErrNodeDecisionChanged
			}
			return cur, nil
		}
		select {
		case <-ctx.Done():
			return domain.Run{}, errors.New("已请求暂停，执行机器仍在停止。尚未接管，请在暂停后重新接管")
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (e *Engine) HandoffWorkspace(ctx context.Context, runID string, revision int, actor int64, name, action, note string) error {
	r, readErr := e.repo.RunWithNodes(runID)
	if readErr != nil || revision <= 0 || revision != r.Revision {
		return ErrNodeDecisionChanged
	}
	plan := WorkspaceHandoffFor(r, actor, time.Now())
	if !slices.Contains(plan.Actions, action) || !e.RunUsesNativeSandbox(r) {
		return ErrNodeDecisionChanged
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if action == "pause_claim" {
		paused, err := e.pauseForHandoff(ctx, r, plan.NodeID, actor)
		if err != nil {
			return err
		}
		r, revision, action = paused, paused.Revision, "claim"
	}
	// Serialize inspection with IDE saves, chat turns and cleanup. The short
	// checkpoint lease is distinct from the durable eight-hour reservation.
	token, err := e.repo.BeginWorkspaceHandoff(runID, time.Now().UTC())
	if err != nil {
		return err
	}
	defer func() {
		if token != "" {
			_ = e.repo.FinishWorkspaceUse(runID, token, time.Now().UTC(), nil, "")
		}
	}()
	ctx = WithConversationWorkspaceToken(ctx, token, runID)
	if current, found := e.repo.RunRevision(runID); !found || current != revision {
		return ErrNodeDecisionChanged
	}
	if !r.WorkspaceCleanedAt.IsZero() && action == "claim" && e.defaultExecutionRunner(r) != "" && e.hasSavedWorkspaceCheckpoint(runID) {
		// Only retract a queued cleanup for this exact checkout. Other tasks
		// (including a cleanup already taken by the Runner) remain a fence.
		if err = e.cancelQueuedRunnerWorkspaceCleanup(runID); err != nil {
			return err
		}
	}
	if !e.sopWorkspaceTreeIdle(r) || e.conversationGenerationRunning(r) {
		return errors.New("工作区仍在使用中，请关闭平台终端，等待执行机器停止后再试")
	}
	if !r.WorkspaceCleanedAt.IsZero() {
		if action != "claim" || !e.hasSavedWorkspaceCheckpoint(runID) {
			return errors.New("工作区已回收，未找到可恢复的快照")
		}
		if err = e.EnsureConversationWorkspace(ctx, runID, token); err != nil {
			return err
		}
		// Publishing the restored binding advances the revision exactly once.
		r, readErr = e.repo.RunWithNodes(runID)
		if readErr != nil || r.Revision != revision+1 || !r.WorkspaceCleanedAt.IsZero() {
			return ErrNodeDecisionChanged
		}
	}
	g := repo.HandbackGuard{ActorID: actor, Revision: r.Revision, Action: action, Token: token}
	fingerprint := ""
	if action != "renew" {
		fingerprint, err = e.takeoverFingerprint(ctx, r)
		if err != nil {
			return fmt.Errorf("未能检查原工作区：%w", err)
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	switch action {
	case "claim", "renew", "return":
		if err = e.repo.ChangeWorkspaceTakeover(runID, g, action, name, plan.NodeID, fingerprint); err != nil {
			return err
		}
		e.publish(runID)
		return nil
	}
	n := r.Nodes[plan.NodeID]
	expected := NodeExpectation{NodeID: plan.NodeID, Status: n.Status, Attempt: n.Attempt, ReworkCount: n.ReworkCount, handback: &g}
	if action == "resume" {
		g.Modified, err = e.repo.HandoffChanged(runID, g, fingerprint)
		if err != nil {
			return err
		}
		err = e.ResumePausedContext(ctx, runID, note, expected)
	} else {
		expected.ApprovalReplay = true
		target := plan.Targets.ReviewID
		reason := "人工接管后仅复审：以当前各仓库的实际文件、提交、暂存、未暂存及新增文件为准，复核相关测试。不要修改业务代码或推送，仍需人工验收。"
		if action == "develop" {
			target = plan.Targets.EditID
			reason = "人工接管后继续开发：保留工作区已有改动，按补充说明完成开发与自测，交由下游复审。不要推送、创建 MR 或发布。"
		}
		err = e.RetryContext(ctx, runID, target, reason, note, expected)
	}
	// The activation transaction also releases the short workspace lease.
	if err == nil {
		token = ""
	}
	return err
}
