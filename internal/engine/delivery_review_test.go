package engine

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestDeliveryReviewApprovalAndDispatch(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.executeRuns = false
	wf := domain.WorkflowDefinition{ID: "delivery-review", Nodes: []domain.WorkflowNode{
		{ID: "clarify", Type: "approval"}, {ID: "develop", Type: "agent", MetricStage: "development"}, {ID: "accept", Type: "approval"}, {ID: "summary", Type: "agent"}, {ID: "mr", Type: "agent"},
	}, Edges: []domain.WorkflowEdge{{Source: "clarify", Target: "develop"}, {Source: "develop", Target: "accept"}, {Source: "accept", Target: "summary"}, {Source: "summary", Target: "mr"}}}
	if e.codeGate(wf, "clarify") || !e.codeGate(wf, "accept") {
		t.Fatal("incorrect approval scope")
	}
	rc := domain.RepositoryContext{Name: "app", RepositoryID: "repo", WorkspaceDir: "app", WorkBranch: "feature/test"}
	r := domain.Run{ID: "delivery-check", Status: "waiting", WorkflowID: wf.ID, WorkflowSnapshot: wf, Repositories: []domain.RepositoryContext{rc, {RepositoryID: "reference", ReadOnly: true}},
		Nodes: map[string]*domain.NodeRun{"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1}, "summary": {NodeID: "summary", Status: "pending"}, "mr": {NodeID: "mr", Status: "pending"}}}
	root := e.RunWorkspace(r.ID)
	dir := filepath.Join(root, rc.WorkspaceDir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if data, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.org"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	write := func(v string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "app.go"), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", rc.WorkBranch)
	git("commit", "--allow-empty", "-qm", "base")
	write("first")
	git("add", "app.go")
	pin, err := e.checkDelivery(t.Context(), r, nil, false)
	if err != nil || len(pin) != 1 {
		t.Fatal(err, pin)
	}
	r.Nodes["accept"].DeliveryReview = pin
	if err = s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	write("second")
	git("add", "app.go")
	if err = e.Approve(r.ID, "accept", ""); err == nil {
		t.Fatal("card approval ignored the gate snapshot")
	}
	if err = e.ApproveReviewed(t.Context(), r.ID, "accept", "", pin); err == nil {
		t.Fatal("stale browser proof was accepted")
	}
	if err = e.ApproveReviewed(t.Context(), r.ID, "accept", "", map[string]string{}); err == nil {
		t.Fatal("partial proof was accepted")
	}
	view := gitwork.WorkspaceWorkingReview(t.Context(), root, rc, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: 4096})
	proof := map[string]string{"repo": view.State}
	write("unstaged only")
	git("status", "--porcelain")
	if err = e.ApproveReviewed(t.Context(), r.ID, "accept", "", proof); err != nil {
		t.Fatal(err)
	}
	saved, _ := s.RunState(r.ID)
	if saved.Nodes["accept"].Status != "succeeded" || !maps.Equal(saved.Nodes["accept"].DeliveryReview, proof) {
		t.Fatalf("approved content not persisted: %+v", saved.Nodes["accept"])
	}
	saved.Nodes["summary"].Status = "succeeded"
	want, err := deliveryPins(saved, wf, wf.Nodes[4])
	if err != nil || !maps.Equal(want, proof) {
		t.Fatal("lost pin through summary", want, err)
	}
	if _, err = e.checkDelivery(t.Context(), saved, want, true); err != nil {
		t.Fatal(err)
	}
	git("commit", "-qm", "approved")
	if _, err = e.checkDelivery(t.Context(), saved, want, false); err == nil {
		t.Fatal("changed HEAD accepted at approval")
	}
	if _, err = e.checkDelivery(t.Context(), saved, want, true); err != nil {
		t.Fatal("retry rejected matching commit", err)
	}
	git("add", "app.go")
	if _, err = e.checkDelivery(t.Context(), saved, want, true); err == nil {
		t.Fatal("accepted added edits")
	}
	git("commit", "-qm", "different")
	if _, err = e.checkDelivery(t.Context(), saved, want, true); err == nil {
		t.Fatal("accepted extra commit")
	}
}

func TestDeliveryReviewLifecycle(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	root := t.TempDir()
	src := setupMultiRepoRemote(t, root, "app")
	wf := domain.WorkflowDefinition{ID: "review-flow", Name: "review-flow", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "develop", Type: "command", Name: "edit", MetricStage: "development", Command: "printf first > app/app.txt && git -C app add app.txt", MaxAttempts: 1},
		{ID: "accept", Type: "approval", Name: "accept", MaxAttempts: 1},
		{ID: "summary", Type: "command", Name: "summary", Command: "printf second > app/app.txt && git -C app add app.txt", MaxAttempts: 1},
		{ID: "mr", Type: "command", Name: "mr", Command: "echo must-not-execute", MaxAttempts: 1},
	}, Edges: []domain.WorkflowEdge{{ID: "e1", Source: "develop", Target: "accept", When: "success"}, {ID: "e2", Source: "accept", Target: "summary", When: "success"}, {ID: "e3", Source: "summary", Target: "mr", When: "success"}}}
	if err = s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManager(filepath.Join(root, "workspaces")))
	r, err := e.StartWithContext(wf.ID, "", domain.RepositoryContext{RepositoryID: "app", Name: "app", CloneURL: src, BaseBranch: "master", WorkBranch: "feature/test"})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	atGate, _ := s.RunState(r.ID)
	if len(atGate.Nodes["accept"].DeliveryReview) != 1 {
		t.Fatal("no gate snapshot")
	}
	if err = e.Approve(r.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "failed")
	after, _ := s.RunState(r.ID)
	if nr := after.Nodes["mr"]; nr.Status != "failed" || !strings.Contains(nr.Error, "暂存") || strings.Contains(nr.Output, "must-not-execute") {
		t.Fatalf("delivery did not stop: %+v", nr)
	}
}

func TestDeliveryReviewRunnerCheck(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	r := domain.Run{ID: "remote", ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: "r"}, Repositories: []domain.RepositoryContext{{RepositoryID: "app", Name: "app", WorkBranch: "work", WorkspaceDir: "app"}}}
	state := strings.Repeat("1", 64)
	e.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		if req.Operation != domain.RunnerWorkspaceOperationWorkingReview || req.WorkingReview == nil || !req.WorkingReview.VersionOnly || req.WorkingReview.Scope != "staged" || req.RunID != r.ID {
			t.Fatal("wrong runner check")
		}
		out, _ := json.Marshal(gitwork.WorkingReview{ReviewDiff: gitwork.ReviewDiff{Repository: "app"}, Scope: "staged", State: state, HeadSHA: strings.Repeat("b", 40)})
		return domain.RunnerWorkspaceResponse{Payload: out}, nil
	}
	pins, err := e.checkDelivery(t.Context(), r, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	state = strings.Repeat("2", 64)
	if _, err := e.checkDelivery(t.Context(), r, pins, false); err == nil {
		t.Fatal("stale runner proof")
	}
}
