package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

// Compare the complete checkpoint, not git diff HEAD or the list of dirty
// files. This includes previously staged edits, binaries, untracked files,
// commits, index and branch refs across all repositories. A metadata-only
// change can conservatively require review. Never download a chunked archive
// from a Runner just to compare it; the existing export manifest has its SHA.
func (e *Engine) takeoverFingerprint(ctx context.Context, r domain.Run) (string, error) {
	if e.defaultExecutionRunner(r) != "" || e.foreignWorkspaceBind(r) {
		res, err := e.beginCheckpointExport(ctx, r)
		if err != nil {
			return "", err
		}
		if err = workspaceCheckpointResponseError(res); err != nil {
			return "", err
		}
		var m struct {
			domain.WorkspaceCheckpointTransfer
			Checkpoint []byte `json:"checkpoint"`
		}
		if err = json.Unmarshal(res.Payload, &m); err != nil {
			return "", err
		}
		if m.ID != "" {
			defer e.closeCheckpointTransfer(ctx, r, m.ID)
			if _, err = hex.DecodeString(m.SHA256); err == nil && len(m.SHA256) == 64 && m.Size > 0 && m.Size <= runtime.WorkspaceCheckpointArchiveMaxBytes {
				return m.SHA256, nil
			}
		} else if len(m.Checkpoint) > 0 && len(m.Checkpoint) <= runtime.WorkspaceCheckpointMaxBytes {
			sum := sha256.Sum256(m.Checkpoint)
			return hex.EncodeToString(sum[:]), nil
		}
		return "", errors.New("执行机器未返回有效工作区摘要")
	}
	root, reason := e.LocalRunWorkspace(r)
	if reason != "" {
		return "", errors.New(reason)
	}
	ok, err := runtime.WorkspaceDirHasContent(root)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("未找到已有工作区文件，请先检查工作区")
	}
	digest := sha256.New()
	if err = runtime.CreateWorkspaceCheckpointToContext(ctx, root, digest); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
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
