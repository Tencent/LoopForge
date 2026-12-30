package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

func TestTaskRepositoryContextPreservesCacheForBorrowedCheckout(t *testing.T) {
	previousCacheRoot := runtime.RepositoryCacheRoot()
	if err := runtime.SetRepositoryCacheRoot(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = runtime.SetRepositoryCacheRoot(previousCacheRoot)
	})
	wantRoot := runtime.RepositoryCacheRoot()

	task := domain.RunnerTask{
		ID: "task-borrowed",
		Sandbox: &domain.RunnerSandboxSpec{
			Profile: domain.SandboxProfile{Driver: domain.SandboxDriverDocker},
		},
	}
	inv := &domain.RunnerInvocation{
		Repositories: []domain.RunnerRepository{
			{RepositoryID: "repo-1", PreserveCheckout: true},
		},
	}

	ctx := taskRepositoryContext(context.Background(), task, nil, inv)
	if !gitwork.HasWorkspaceExecutor(ctx) {
		t.Fatal("expected sandbox workspace executor for borrowed checkout")
	}
	if got := gitwork.RepositoryCacheFrom(ctx); got != wantRoot {
		t.Fatalf("RepositoryCacheFrom = %q, want %q", got, wantRoot)
	}
}

func TestCheckoutRepositoryForPreparationBorrowedColdCloneUsesCacheAndExistingUsesSandbox(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	cacheRoot := t.TempDir()
	workspace := t.TempDir()

	var sandboxCalls [][]string
	ctx := gitwork.WithRepositoryCache(context.Background(), cacheRoot)
	ctx = gitwork.WithWorkspaceExecutor(ctx, func(callCtx context.Context, dir string, command gitwork.WorkspaceCommand) (string, error) {
		sandboxCalls = append(sandboxCalls, slices.Clone(command.Args))
		return gitwork.RunWorkspaceCommand(gitwork.WithWorkspaceExecutor(callCtx, nil), dir, command)
	})

	coldRepo := &domain.RunnerRepository{
		RepositoryID:        "repo-runner-cold",
		CloneURL:            remote,
		Ref:                 "master",
		WorkBranch:          "feature/cold",
		CreateNewWorkBranch: true,
		ShallowClone:        true,
		PreserveCheckout:    true,
	}
	if err := checkoutRepositoryForPreparation(ctx, workspace, coldRepo, false); err != nil {
		t.Fatalf("checkoutRepositoryForPreparation cold borrowed clone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheRoot, "repo-runner-cold.git", "objects")); err != nil {
		t.Fatalf("cold borrowed clone did not populate host repository cache: %v", err)
	}
	if len(sandboxCalls) != 0 {
		t.Fatalf("cold borrowed clone should run on host cache without sandbox executor, got calls=%+v", sandboxCalls)
	}

	warmRepo := *coldRepo
	warmRepo.WorkBranch = "feature/warm"
	if err := checkoutRepositoryForPreparation(ctx, workspace, &warmRepo, false); err != nil {
		t.Fatalf("checkoutRepositoryForPreparation existing borrowed checkout: %v", err)
	}
	sawSandboxCheckout := false
	for _, args := range sandboxCalls {
		if strings.Contains(strings.Join(args, " "), "checkout --quiet -b feature/warm") {
			sawSandboxCheckout = true
			break
		}
	}
	if !sawSandboxCheckout {
		t.Fatalf("existing borrowed checkout did not use sandbox executor, calls=%+v", sandboxCalls)
	}
}
