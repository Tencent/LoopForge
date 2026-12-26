package engine

import (
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A triage node with several allowed targets must reject to the target named
// in submit_gate_result, not to its static default.
func TestSubmitReworkUsesChosenTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "chosen-target-triager", Name: "chosen-target-triager", ExecutorID: "mock",
		Prompt: "[[mock:gate=pass,rework,pass]][[mock:target=design]]",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "chosen-target-checker", Name: "chosen-target-checker", ExecutorID: "mock",
		Prompt: "[[mock:gate=rework,pass]]",
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID: "chosen-rework-target", Name: "chosen rework target", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{
			{ID: "design", Name: "design", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1},
			{ID: "backend", Name: "backend", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1},
			{ID: "frontend", Name: "frontend", Type: "script", ScriptLanguage: "shell", Script: "true", MaxAttempts: 1},
			{ID: "triage", Name: "triage", Type: "agent", AgentID: "chosen-target-triager", ExecutorID: "mock",
				MaxAttempts: 1, MaxReworks: 3, RejectTo: "backend", ReworkTargets: []string{"design"}},
			{ID: "check", Name: "check", Type: "agent", AgentID: "chosen-target-checker", ExecutorID: "mock",
				MaxAttempts: 2, MaxReworks: 3, RejectTo: "triage"},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "e1", Source: "design", Target: "backend", When: "success"},
			{ID: "e2", Source: "backend", Target: "frontend", When: "success"},
			{ID: "e3", Source: "frontend", Target: "triage", When: "success"},
			{ID: "e4", Source: "triage", Target: "check", When: "success"},
		},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManager(filepath.Join(dir, "workspaces")))
	run, err := e.Start(wf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "succeeded")
	current, _ := s.Run(run.ID)
	if design := current.Nodes["design"]; design.ReworkCount != 1 {
		t.Fatalf("chosen target design reworkCount=%d, want 1", design.ReworkCount)
	}
	if backend := current.Nodes["backend"]; backend.ReworkCount != 0 {
		t.Fatalf("default target backend must not be reworked: %d", backend.ReworkCount)
	}
	found := false
	for _, event := range current.Telemetry {
		if event.Name == "gate.rejected" && event.NodeID == "triage" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("chosen-target rework must emit gate.rejected")
	}
}
