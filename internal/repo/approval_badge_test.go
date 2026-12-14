package repo

import (
	"agentflow/internal/domain"
	"fmt"
	"testing"
	"time"
)

func TestApprovalBadgeWaitingGate(t *testing.T) {
	s := queryTestStore(t)
	tx := s.DB.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	st := newStore(tx)
	id := fmt.Sprintf("badge-%d", time.Now().UnixNano())
	run := domain.Run{ID: id, Status: "waiting", Input: "private", ExecutionContext: domain.TelemetryContext{ResponsibleUserID: 283, ProjectID: "p"}, WorkflowSnapshot: domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{{ID: "start", Type: "agent", NodePrompt: "private"}, {ID: "approval", Type: "approval", Approvers: &domain.NodeApprovers{Roles: []string{"responsible"}}}}}, Nodes: map[string]*domain.NodeRun{"approval": {NodeID: "approval", Status: "waiting_approval", Output: "private"}}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ApprovalBadgeRuns(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID != id {
			continue
		}
		n := r.Nodes["approval"]
		if n == nil || !n.Approvers.Allows(283, domain.Project{}, r.ExecutionContext.ResponsibleUserID) || n.Output != "" || r.Input != "" || len(r.WorkflowSnapshot.Nodes) != 0 {
			t.Fatal("projection lost an assigned gate or returned private data")
		}
		return
	}
	t.Fatal("missing waiting run")
}
