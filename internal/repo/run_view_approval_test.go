package repo

import (
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunViewIncludesApprovalDecisions(t *testing.T) {
	s := queryTestStore(t)
	id := fmt.Sprintf("approval-view-%d", time.Now().UnixNano())
	alice := &domain.ApprovalIdentity{UserID: 3, Name: "alice", Duties: []string{"reviewer"}}
	run := domain.Run{ID: id, Status: "succeeded",
		Nodes: map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "succeeded"}},
		Events: []domain.RunEvent{
			{Type: "node.started", NodeID: "gate", Message: "started"},
			{Type: domain.RunEventGateRejected, NodeID: "gate", Message: "打回", Approver: alice},
			{Type: domain.RunEventGateApproved, NodeID: "gate", Message: "人工门禁已通过"},
			{Type: domain.RunEventGateApproved, NodeID: "gate", Message: "人工门禁已通过", Approver: alice},
		},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteRun(id) })
	view, ok := s.RunView(id)
	if !ok {
		t.Fatal("missing view")
	}
	if len(view.Events) != 2 {
		t.Fatalf("view events = %+v, want the two decisions that name an approver", view.Events)
	}
	if view.Events[0].Type != domain.RunEventGateRejected || view.Events[1].Type != domain.RunEventGateApproved {
		t.Fatalf("decisions out of order: %+v", view.Events)
	}
	for _, event := range view.Events {
		if event.Approver == nil || event.Approver.UserID != alice.UserID || event.Approver.Name != alice.Name {
			t.Fatalf("approver lost: %+v", event)
		}
	}
}
