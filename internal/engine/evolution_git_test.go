package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Exercise real Git and the real control-plane admission path. A separate
// invocation of materializeGitReplay tests the worker checkout without
// requiring a Docker daemon, sending credentials or invoking a model.
func TestGitReplayCapturesInitialRevisionAndExportsOnlyThatTree(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	root, cache, sourceDir := t.TempDir(), t.TempDir(), t.TempDir()
	e := New(store, runtime.NewManager(root))
	e.ConfigureExecution("control-only", "test", time.Minute, false)
	ctx := gitwork.WithRepositoryCache(t.Context(), cache)
	gitInit(t, sourceDir)
	gitCommitFile(t, sourceDir, "readme.md", "source")
	sha, ok := gitRevParse(ctx, sourceDir, "HEAD")
	if !ok {
		t.Fatal("cannot read source commit")
	}
	p := domain.Project{ID: "git-p", Name: "Git project"}
	if err := store.PutProject(p); err != nil {
		t.Fatal(err)
	}
	def := domain.Repository{ID: "fixture", Name: "fixture", ProjectID: p.ID, CloneURL: sourceDir, DefaultBranch: "master"}
	if err := store.PutRepository(def); err != nil {
		t.Fatal(err)
	}
	role := domain.AgentDefinition{ID: "sample", Name: "Sample", ProjectID: p.ID, ExecutorID: "mock"}
	if err := store.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "sample-workflow", Name: "Sample", ProjectID: p.ID, SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "agent", Name: "Role", Type: "agent", AgentID: role.ID, ExecutorID: "mock"}}}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	rc := domain.RepositoryContext{RepositoryID: def.ID, Name: def.Name, CloneURL: sourceDir, BaseBranch: "master", WorkBranch: "business", PipelineProjectID: 92}
	source := domain.Run{ID: "git-sample", WorkflowID: wf.ID, WorkflowSnapshot: wf, Repository: rc, Repositories: []domain.RepositoryContext{rc}, Status: "running", Input: "implement theme https://private.example.com/path\nperson@example.com\nTOKEN=supersecret", HumanContext: "private", CreatedAt: time.Now().UTC(), Nodes: map[string]*domain.NodeRun{"agent": {NodeID: "agent", Status: "running", Attempt: 1}}, ExecutionContext: domain.TelemetryContext{ProjectID: p.ID, ExecutionMode: domain.ExecutionModeCloud}}
	if err := store.PutRun(source); err != nil {
		t.Fatal(err)
	}
	e.captureCheckoutPins(ctx, source, sourceDir)
	source, ok = store.RunState(source.ID)
	if !ok || source.Repository.CheckoutCommit != sha || source.Repositories[0].CheckoutCommit != sha {
		t.Fatalf("pin lost %+v", source.Repositories)
	}
	gitCommitFile(t, sourceDir, "readme.md", "moved")
	e.captureCheckoutPins(ctx, source, sourceDir)
	source, ok = store.RunState(source.ID)
	if !ok || source.Repository.CheckoutCommit != sha {
		t.Fatal("overwrote pin")
	}
	source.Status = "succeeded"
	source.Nodes["agent"].Status = "succeeded"
	if err := store.PutRun(source); err != nil {
		t.Fatal(err)
	}
	source, _ = store.RunState(source.ID)
	if output, err := exec.Command("git", "clone", "--bare", "--no-hardlinks", sourceDir, gitwork.RepositoryCachePath(cache, def.ID)).CombinedOutput(); err != nil {
		t.Fatalf("cache %s: %v", output, err)
	}
	repos := evolution.ReplayRepositories(source, "r1")
	ec := domain.TelemetryContext{ProjectID: p.ID, ResponsibleUserID: 1, EvolutionReplayID: "r1"}
	forged := append([]domain.RepositoryContext(nil), repos...)
	forged[0].CheckoutCommit = strings.Repeat("a", 40)
	if _, _, err = e.StartEvolutionReplay(source, forged, ec, nil); err == nil {
		t.Fatal("caller changed frozen commit")
	}
	if _, _, err = e.StartEvolutionReplay(source, nil, ec, nil); err == nil {
		t.Fatal("caller dropped frozen repo")
	}
	if _, _, err = e.StartEvolutionReplay(source, repos, domain.TelemetryContext{ProjectID: "other"}, nil); err == nil {
		t.Fatal("cross-project replay")
	}
	replay, reused, err := e.StartEvolutionReplay(source, repos, ec, map[string]bool{"agent": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(reused) != 0 || replay.HumanContext != "" || !replay.ExecutionContext.ExecutionPinned || replay.ExecutionContext.ExecutionMode != domain.ExecutionModeCloud || replay.WorkflowSnapshot.SandboxProfileID != repo.DefaultSandboxProfileID || replay.Repository.WorkBranch != "" || replay.Repository.CloneURL != "" || replay.Repository.PipelineProjectID != 0 {
		t.Fatalf("unisolated result %+v", replay.Repository)
	}
	if strings.Contains(replay.Input, "supersecret") || strings.Contains(replay.Input, "example.com") || !strings.Contains(replay.Input, "implement theme") {
		t.Fatalf("input was not sanitized: %q", replay.Input)
	}
	if err := e.validateEvolutionReplayDefinition(replay.WorkflowSnapshot, replay.RepositoryContexts(), replay.ExecutionContext); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	if err := e.materializeGitReplay(ctx, replay, output); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(output, replay.Repository.WorkspaceDir, "readme.md"))
	if err != nil || string(data) != "source" {
		t.Fatalf("expected pinned revision: %s %v", data, err)
	}
	if err := e.materializeGitReplay(t.Context(), replay, t.TempDir()); err == nil {
		t.Fatal("missing cache must not fetch")
	}
	if _, err := e.StartWithRepositoriesContext(wf.ID, "direct", repos, replay.ExecutionContext); err == nil {
		t.Fatal("direct replay injection")
	}
	def.CloneURL = "https://different.example.com/repo"
	if err := store.PutRepository(def); err != nil {
		t.Fatal(err)
	}
	if err := e.ValidateEvolutionReplay(source); err == nil {
		t.Fatal("changed origin was accepted")
	}
}
