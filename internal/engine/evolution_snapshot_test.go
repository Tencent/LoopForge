package engine

import (
	"agentflow/internal/domain"
	"testing"
)

func TestEvolutionPinnedSnapshotSurvivesRetryAndRefresh(t *testing.T) {
	for _, kind := range []string{"flow", "replay", "ordinary"} {
		t.Run(kind, func(t *testing.T) {
			e, s := newRecoveryEngine(t)
			e.executeRuns = false
			old := domain.WorkflowDefinition{ID: "audit", Name: "test", Version: 1, Revision: 1,
				Nodes: []domain.WorkflowNode{{ID: "work", Name: "review", Type: "agent", AgentID: "reviewer", NodePrompt: "frozen"}}}
			next := old
			next.Version = 2
			next.Nodes = []domain.WorkflowNode{{ID: "work", Name: "implement", Type: "agent", AgentID: "developer", NodePrompt: "latest"}}
			if err := s.PutWorkflow(next); err != nil {
				t.Fatal(err)
			}
			run := domain.Run{ID: "audit-" + kind, WorkflowID: old.ID, WorkflowSnapshot: old, Status: "failed",
				Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed", Attempt: 1}}}
			if kind == "replay" {
				run.ExecutionContext.Purpose = domain.RunPurposeEvolutionReplay
				run.ExecutionContext.EvolutionReplayID = "flowcheck-control"
			}
			if err := s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if kind == "flow" {
				if err := s.PutRunAssetPins([]domain.RunAssetPin{{RunID: run.ID, AssetKind: "flow", AssetID: "inactive-release", Hash: "v1"}}); err != nil {
					t.Fatal(err)
				}
			}
			frozen := kind != "ordinary"
			if err := e.RefreshRunSOP(run.ID); (err != nil) != frozen {
				t.Fatalf("unexpected explicit refresh: %v", err)
			}
			if err := e.Retry(run.ID, "work", "test", ""); err != nil {
				t.Fatal(err)
			}
			current, _ := s.RunState(run.ID)
			node := current.WorkflowSnapshot.Nodes[0]
			if frozen && (node.NodePrompt != "frozen" || node.AgentID != "reviewer" || current.WorkflowSnapshot.Version != 1) {
				t.Fatal("changed pinned prompt or role")
			}
			if !frozen && (node.NodePrompt != "latest" || node.AgentID != "developer" || current.WorkflowSnapshot.Version != 2) {
				t.Fatal("ordinary run lost explicit refresh")
			}
		})
	}
}
