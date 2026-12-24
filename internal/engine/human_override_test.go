package engine

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func approveForOverride(t *testing.T, id string, nr *domain.NodeRun) *domain.NodeRun {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	e := New(store, nil)
	wf := domain.WorkflowDefinition{ID: "wf", Nodes: []domain.WorkflowNode{{ID: "implement", Type: "agent"}}}
	run := domain.Run{ID: id, Status: "waiting", WorkflowSnapshot: wf, Nodes: map[string]*domain.NodeRun{"implement": nr}}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := e.Approve(run.ID, "implement", ""); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	got, _ := store.RunState(run.ID)
	return got.Nodes["implement"]
}

func TestApproveOverFailureRecordsHumanOverride(t *testing.T) {
	n := approveForOverride(t, "run-override-fail", &domain.NodeRun{Status: "waiting_approval", Attempt: 1,
		Error: "verification failed: go test exited 1", Activity: "Waiting for human confirmation",
		GateResult: &domain.GateResult{Decision: "pass", Reason: "done"}, Usage: domain.TokenUsage{TotalTokens: 10}})
	if n.Status != "succeeded" {
		t.Fatalf("status = %q", n.Status)
	}
	if n.HumanOverride == nil || n.HumanOverride.Kind != domain.HumanOverrideApprove || n.HumanOverride.Reason != "verification failed: go test exited 1" || n.HumanOverride.At.IsZero() {
		t.Fatalf("humanOverride = %+v", n.HumanOverride)
	}
}

func TestApproveAgentQuestionIsNotAnOverride(t *testing.T) {
	n := approveForOverride(t, "run-override-question", &domain.NodeRun{Status: "waiting_approval", Attempt: 1,
		Error: "agent requested human confirmation: release?", Activity: "Waiting for human confirmation",
		GateResult: &domain.GateResult{Decision: "human", Reason: "release?", ActionRequired: "approve the release"}})
	if n.Status != "succeeded" || n.HumanOverride != nil {
		t.Fatalf("node = status %q override %+v", n.Status, n.HumanOverride)
	}
}

func TestApproveCleanManualGateIsNotAnOverride(t *testing.T) {
	n := approveForOverride(t, "run-override-manual", &domain.NodeRun{Status: "waiting_approval", Attempt: 1})
	if n.Status != "succeeded" || n.HumanOverride != nil {
		t.Fatalf("node = status %q override %+v", n.Status, n.HumanOverride)
	}
}
