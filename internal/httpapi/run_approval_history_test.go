package httpapi

import (
	"testing"

	"agentflow/internal/domain"
)

func TestPublicLiveRunKeepsApprovalDecisions(t *testing.T) {
	alice := &domain.ApprovalIdentity{UserID: 3, Name: "alice"}
	run := domain.Run{ID: "live-approval", Status: "running",
		Nodes: map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "succeeded"}},
		Events: []domain.RunEvent{
			{Type: "node.started", NodeID: "gate"},
			{Type: domain.RunEventGateApproved, NodeID: "gate"},
			{Type: domain.RunEventGateApproved, NodeID: "gate", Approver: alice},
		},
	}
	events := publicLiveRun(run).Events
	if len(events) != 1 || events[0].Approver == nil || events[0].Approver.UserID != alice.UserID {
		t.Fatalf("live events = %+v, want only the decision that names alice", events)
	}
}
