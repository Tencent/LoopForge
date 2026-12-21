package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestApprovalReplayPreservesWorkspaceAndReturnsToGate(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	agent := domain.AgentDefinition{ID: "approval-edit", Name: "Developer", ExecutorID: "mock", Prompt: "Inspect current changes. {{feedback}}"}
	if err := s.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "approval-review", Name: "Review", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "plan", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1},
		{ID: "edit", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MetricStage: "development", MaxAttempts: 1},
		{ID: "review", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MetricStage: "testing", RejectTo: "edit", MaxAttempts: 1},
		{ID: "accept", Type: "approval", RejectTo: "edit", MaxAttempts: 1},
		{ID: "deliver", Type: "script", ScriptLanguage: "shell", Script: "exit 1", MaxAttempts: 1},
	}, Edges: []domain.WorkflowEdge{
		{ID: "p", Source: "plan", Target: "edit", When: "success"},
		{ID: "e", Source: "edit", Target: "review", When: "success"},
		{ID: "r", Source: "review", Target: "accept", When: "success"},
		{ID: "a", Source: "accept", Target: "deliver", When: "success"},
	}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	sandboxes := runtime.NewManager(t.TempDir())
	e := New(s, sandboxes)
	run, err := e.Start(wf.ID, "keep this workspace")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "waiting")
	sentinel := filepath.Join(sandboxes.RunWorkspace(run.ID), "uncommitted.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for i, target := range []string{"edit", "review"} {
		want := NodeExpectation{NodeID: "accept", Status: "waiting_approval", Attempt: i + 1, ApprovalReplay: true}
		if err := e.Retry(run.ID, "deliver", "invalid", "", want); err == nil {
			t.Fatal("downstream retry accepted")
		}
		if err := e.Retry(run.ID, target, "refine", "a small adjustment", want); err != nil {
			t.Fatal(err)
		}
		waitFor(t, s, run.ID, "waiting")
		got, _ := s.RunState(run.ID)
		if got.Nodes["plan"].Attempt != 1 || got.Nodes["edit"].Attempt != 2 || got.Nodes["review"].Attempt != i+2 ||
			got.Nodes["accept"].Status != "waiting_approval" || got.Nodes["accept"].Attempt != i+2 || got.Nodes["deliver"].Attempt != 0 ||
			got.Nodes["edit"].ReworkCount != 0 || !strings.Contains(got.HumanContext, "a small adjustment") {
			t.Fatalf("unexpected replay state: %+v", got.Nodes)
		}
		if err := e.Retry(run.ID, target, "stale", "", want); err == nil {
			t.Fatal("older gate still active")
		}
		if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
			t.Fatalf("workspace lost: %q %v", data, err)
		}
	}
}
