package httpapi

import (
	"testing"

	"agentflow/internal/domain"
)

func TestRunReworkByNode(t *testing.T) {
	run := domain.Run{
		WorkflowSnapshot: domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{
			{ID: "review", Type: "agent", RejectTo: "work", MaxReworks: 2},
			{ID: "accept", Type: "approval", RejectTo: "work", MaxReworks: 2},
			{ID: "missing", RejectTo: "gone"},
		}},
		Nodes: map[string]*domain.NodeRun{"work": {ReworkCount: 102, ManualReworkCount: 101}},
	}
	got := runReworkByNode(run)
	if len(got) != 2 || got["review"]["automaticCount"] != 1 || got["review"]["automaticRemaining"] != 1 ||
		got["accept"]["manualCount"] != 101 || got["accept"]["manualUnlimited"] != true || got["accept"]["automaticLimit"] != nil {
		t.Fatalf("unexpected control payload: %+v", got)
	}
}
