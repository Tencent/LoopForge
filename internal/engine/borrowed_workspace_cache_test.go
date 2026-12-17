package engine

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type borrowedCheckoutTestSandbox struct {
	runtime.Sandbox
	driver string
	calls  [][]string
}

func (s *borrowedCheckoutTestSandbox) Driver() string { return s.driver }

func (s *borrowedCheckoutTestSandbox) Exec(ctx context.Context, command runtime.CommandSpec, sink runtime.EventSink) (string, error) {
	s.calls = append(s.calls, slices.Clone(command.Argv))
	return s.Sandbox.Exec(ctx, command, sink)
}

func TestBorrowedWorkspaceColdCloneUsesRepositoryCacheAndRecordsProgress(t *testing.T) {
	remote := newBranchRemote(t)
	previousCacheRoot := runtime.RepositoryCacheRoot()
	cacheDir := t.TempDir()
	if err := runtime.SetRepositoryCacheRoot(cacheDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = runtime.SetRepositoryCacheRoot(previousCacheRoot)
	})
	activeCacheRoot := runtime.RepositoryCacheRoot()

	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	mgr := runtime.NewManager(t.TempDir())
	e := New(store, mgr)
	runID := "run-borrowed-cold-cache"
	if err := store.PutRun(domain.Run{
		ID:         runID,
		WorkflowID: "wf-borrowed-cache",
		Status:     "running",
		Nodes: map[string]*domain.NodeRun{
			"impl": {NodeID: "impl", Status: "running"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	realSB, err := mgr.AcquireRun(
		context.Background(),
		runID,
		domain.SandboxProfile{Driver: domain.SandboxDriverBwrap},
		runtime.SandboxRequirements{},
		runtime.RunCredentials{},
		runtime.SandboxResources{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer realSB.Close(context.Background())

	rawSB := realSB.(interface{ Unwrap() runtime.Sandbox }).Unwrap()
	sb := &borrowedCheckoutTestSandbox{Sandbox: rawSB, driver: domain.SandboxDriverBwrap}
	workspace := sb.Workspace()

	checkoutCtx := runtime.WithRepositoryCacheIn(context.Background(), sb)
	checkoutCtx = runtime.WithSandboxGit(checkoutCtx, sb, runtime.RunCredentials{})
	checkoutCtx = e.withNodePreparationProgress(checkoutCtx, runID, "impl")

	if got := gitwork.RepositoryCacheFrom(checkoutCtx); got != activeCacheRoot {
		t.Fatalf("RepositoryCacheFrom = %q, want %q", got, activeCacheRoot)
	}
	if !gitwork.HasWorkspaceExecutor(checkoutCtx) {
		t.Fatal("expected sandbox git executor to be attached for borrowed checkout")
	}

	repoID := "repo-cold-cache"
	coldRepo := domain.RepositoryContext{
		RepositoryID:        repoID,
		Name:                "cold-repo",
		CloneURL:            remote,
		BaseBranch:          "master",
		DefaultBranch:       "master",
		WorkBranch:          "feature/cold-borrowed",
		CreateNewWorkBranch: true,
		WorkspaceDir:        "cold-repo",
	}

	if err := prepareRepositories(checkoutCtx, workspace, []domain.RepositoryContext{coldRepo}, true); err != nil {
		t.Fatalf("prepareRepositories cold borrowed checkout: %v", err)
	}

	if _, err := os.Stat(filepath.Join(activeCacheRoot, repoID+".git", "objects")); err != nil {
		t.Fatalf("cold borrowed clone did not populate host repository cache: %v", err)
	}
	if len(sb.calls) != 0 {
		t.Fatalf("cold clone should run on host cache without sandbox git exec, got calls: %+v", sb.calls)
	}
	repoDir := filepath.Join(workspace, "cold-repo")
	if branch, err := gitC(context.Background(), repoDir, "branch", "--show-current"); err != nil || strings.TrimSpace(branch) != "feature/cold-borrowed" {
		t.Fatalf("cold cloned branch = %q, err = %v", branch, err)
	}

	run, ok := store.Run(runID)
	if !ok {
		t.Fatal("run missing from store")
	}
	hasEvent := false
	for _, ev := range run.Events {
		if strings.HasPrefix(ev.Type, "workspace.clone.") {
			hasEvent = true
			break
		}
	}
	if !hasEvent {
		t.Fatalf("expected workspace.clone.* run event, got %+v", run.Events)
	}
	hasStartedTelemetry, hasCompletedTelemetry := false, false
	for _, tel := range run.Telemetry {
		if tel.NodeID != "impl" || tel.Category != "sandbox" {
			continue
		}
		if tel.Name == "workspace.clone.started" && tel.Phase == "start" {
			hasStartedTelemetry = true
		}
		if tel.Name == "workspace.clone.completed" && tel.Phase == "finish" {
			hasCompletedTelemetry = true
		}
	}
	if !hasStartedTelemetry || !hasCompletedTelemetry {
		t.Fatalf("expected clone start/completed node telemetry, got %+v", run.Telemetry)
	}
	hasCloneLog := false
	for _, entry := range run.Logs {
		if entry.Context.NodeID == "impl" && entry.Stream == "platform" && entry.Body != "" {
			hasCloneLog = true
			break
		}
	}
	if !hasCloneLog {
		t.Fatalf("expected node platform log entries from clone progress, got %+v", run.Logs)
	}

	// Subsequent turn where checkout already exists must continue inside the sandbox.
	warmRepo := coldRepo
	warmRepo.WorkBranch = "feature/warm-borrowed"
	if err := prepareRepositories(checkoutCtx, workspace, []domain.RepositoryContext{warmRepo}, true); err != nil {
		t.Fatalf("prepareRepositories existing borrowed checkout: %v", err)
	}
	sawSandboxCheckout := false
	for _, argv := range sb.calls {
		joined := strings.Join(argv, " ")
		if strings.Contains(joined, "checkout --quiet -b feature/warm-borrowed") {
			sawSandboxCheckout = true
			break
		}
	}
	if !sawSandboxCheckout {
		t.Fatalf("existing borrowed checkout did not use sandbox git executor, calls=%+v", sb.calls)
	}
}
