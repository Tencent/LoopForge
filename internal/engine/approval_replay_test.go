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

func TestApprovalReviewOnlyParksReworkButRefinementStillReworks(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, role := range []domain.AgentDefinition{
		{ID: "edit-role", Name: "Developer", ExecutorID: "mock", Prompt: "Develop"},
		{ID: "review-role", Name: "Reviewer", ExecutorID: "mock", Prompt: "[[mock:gate=pass,rework,rework,pass]]"},
	} {
		if err := s.PutAgent(role); err != nil {
			t.Fatal(err)
		}
	}
	wf := domain.WorkflowDefinition{ID: "review-request", Name: "Review request", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "edit", Type: "agent", AgentID: "edit-role", ExecutorID: "mock", MetricStage: "development", MaxAttempts: 1},
		{ID: "review", Type: "agent", AgentID: "review-role", ExecutorID: "mock", MetricStage: "testing", RejectTo: "edit", MaxReworks: 2, MaxAttempts: 3},
		{ID: "accept", Type: "approval", RejectTo: "edit", MaxAttempts: 1},
		{ID: "deliver", Type: "script", ScriptLanguage: "shell", Script: "exit 1"},
	}, Edges: []domain.WorkflowEdge{
		{ID: "e", Source: "edit", Target: "review", When: "success"},
		{ID: "r", Source: "review", Target: "accept", When: "success"},
		{ID: "a", Source: "accept", Target: "deliver", When: "success"},
	}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManager(t.TempDir()))
	r, err := e.Start(wf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	want := NodeExpectation{NodeID: "accept", Status: "waiting_approval", Attempt: 1, ApprovalReplay: true}
	if err = e.Retry(r.ID, "review", "review only", "inspect headers", want); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	got, _ := s.RunState(r.ID)
	review := got.Nodes["review"]
	if review.Status != "waiting_approval" || !review.ApprovalReviewOnly || review.Attempt != 2 ||
		review.GateResult == nil || review.GateResult.Decision != "rework" || got.Nodes["edit"].Attempt != 1 ||
		got.Nodes["edit"].ReworkCount != 0 || got.Nodes["accept"].Status != "pending" || got.HumanContext != "" {
		t.Fatalf("review started repair or lost the verdict: review=%+v, edit=%+v", review, got.Nodes["edit"])
	}
	if err := e.Approve(r.ID, "review", ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	got, _ = s.RunState(r.ID)
	if got.Nodes["accept"].Status != "waiting_approval" || got.Nodes["deliver"].Attempt != 0 {
		t.Fatal("skipped the human gate")
	}
	want.Attempt = 2
	if err = e.Retry(r.ID, "edit", "refine", "adjust headers", want); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	got, _ = s.RunState(r.ID)
	if got.Nodes["review"].ApprovalReviewOnly || got.Nodes["review"].Attempt != 4 || got.Nodes["edit"].ReworkCount != 1 ||
		got.Nodes["edit"].Attempt != 3 || got.Nodes["accept"].Status != "waiting_approval" || got.Nodes["deliver"].Attempt != 0 {
		t.Fatalf("refinement failed to restore normal review: %+v %+v", got.Nodes["review"], got.Nodes["edit"])
	}
}

func TestApprovalReviewOnlyRejectFence(t *testing.T) {
	e, _ := cvEEngine(t)
	e.executeRuns = false
	review := domain.WorkflowNode{ID: "review", Type: "agent", RejectTo: "work", MaxReworks: 2}
	r := domain.Run{ID: "isolated-review", Status: "running", WorkflowID: "review-wf",
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "review-wf", Nodes: []domain.WorkflowNode{{ID: "work", Type: "agent"}, review}},
		Nodes: map[string]*domain.NodeRun{
			"work":   {NodeID: "work", Status: "succeeded", Attempt: 2, ReworkCount: 1},
			"review": {NodeID: "review", Status: "running", Attempt: 3, ApprovalReviewOnly: true, GateResult: &domain.GateResult{Decision: "rework"}},
		}}
	cvEPutRun(t, e, r)
	e.nodeFailed(r.ID, review, os.ErrInvalid, true)
	got, _ := e.repo.RunState(r.ID)
	if got.Nodes["review"].Status != "waiting_approval" || got.Nodes["work"].ReworkCount != 1 || got.Nodes["work"].Status != "succeeded" {
		t.Fatal("automatic rejection after a review-only retry")
	}
	if err := e.Reject(r.ID, domain.RejectRequest{NodeID: "review", Reason: "confirmed manual change"}); err != nil {
		t.Fatal(err)
	}
	got, _ = e.repo.RunState(r.ID)
	if got.Nodes["review"].ApprovalReviewOnly || got.Nodes["work"].Status != "pending" {
		t.Fatal("manual rejection did not restart development")
	}
}
