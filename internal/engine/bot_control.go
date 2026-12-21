package engine

import (
	"errors"

	"agentflow/internal/domain"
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
}

func checkNodeExpectation(run domain.Run, expected []NodeExpectation) error {
	if len(expected) == 0 {
		return nil
	}
	want := expected[0]
	node := run.Nodes[want.NodeID]
	if want.InitialApproval && node != nil && node.Status == "waiting_approval" && node.Attempt <= 1 && node.ReworkCount == 0 {
		return nil
	}
	if node == nil || node.Status != want.Status || node.Attempt != want.Attempt || node.ReworkCount != want.ReworkCount {
		return ErrNodeDecisionChanged
	}
	return nil
}
