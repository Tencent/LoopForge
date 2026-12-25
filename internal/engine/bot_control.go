package engine

import (
	"errors"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

var ErrNodeDecisionChanged = errors.New("本轮节点状态已变化，请刷新页面或查看最新消息后再操作")

// NodeExpectation binds chat-card actions to the exact attempt displayed. The
// existing engine state lock and persistence conflict checks still apply.
type NodeExpectation struct {
	NodeID, Status       string
	Attempt, ReworkCount int
	// ApprovalReplay binds a targeted upstream retry to the current human gate.
	ApprovalReplay bool
	// Old clients don't send a snapshot. They can decide the initial
	// attempt only, never a later attempt of the same node.
	InitialApproval bool
	FromCard        bool
	// Constructed only by the handback path, never decoded from a request.
	handback *repo.HandbackGuard
}

func checkNodeExpectation(run domain.Run, expected []NodeExpectation) error {
	if run.WorkspaceTakeover != nil {
		if len(expected) == 0 || expected[0].handback == nil {
			return repo.ErrWorkspaceTaken
		}
		g := expected[0].handback
		if g.Revision != run.Revision || g.ActorID != run.WorkspaceTakeover.OwnerID || run.WorkspaceTakeover.NodeID != expected[0].NodeID {
			return ErrNodeDecisionChanged
		}
	} else if len(expected) > 0 && expected[0].handback != nil {
		return ErrNodeDecisionChanged
	}
	if len(expected) == 0 {
		return nil
	}
	want := expected[0]
	if want.FromCard && run.CardRetired(want.NodeID, want.Attempt) {
		return ErrNodeDecisionChanged
	}
	node := run.Nodes[want.NodeID]
	if want.InitialApproval {
		// No displayed snapshot: an ineligible node is a bad request, not
		// a stale approval. Never infer a later attempt for a legacy client.
		if node == nil || node.Status != "waiting_approval" {
			return errors.New("node is not waiting for approval")
		}
		if node.Attempt > 1 || node.ReworkCount != 0 {
			return ErrNodeDecisionChanged
		}
		return nil
	}
	if node == nil || node.Status != want.Status || node.Attempt != want.Attempt || node.ReworkCount != want.ReworkCount {
		// Failed-script overrides and other non-approval requests keep
		// their existing validation error rather than APPROVAL_CHANGED.
		if want.Status != "waiting_approval" {
			return errors.New("通知对应的节点状态已变化，请查看最新消息")
		}
		return ErrNodeDecisionChanged
	}
	return nil
}
