package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestBorrowedCheckoutWithoutHostCacheKeepsExecutor(t *testing.T) {
	remote := newBranchRemote(t)
	denied := errors.New("sandbox reports authentication failed")
	broken := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(broken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"", broken} {
		calls := 0
		ctx := gitwork.WithWorkspaceExecutor(gitwork.WithRepositoryCache(t.Context(), root), func(ctx context.Context, dir string, cmd gitwork.WorkspaceCommand) (string, error) {
			if slices.Contains(cmd.Args, "clone") {
				calls++
				return "", denied
			}
			return gitwork.RunWorkspaceCommand(gitwork.WithWorkspaceExecutor(ctx, nil), dir, cmd)
		})
		rc := domain.RepositoryContext{RepositoryID: "ordinary", Name: "ordinary", CloneURL: remote, BaseBranch: "master", ExplicitBaseBranch: true}
		err := prepareSharedRepository(ctx, filepath.Join(t.TempDir(), "repo"), rc)
		if !errors.Is(err, denied) || calls != 1 {
			t.Errorf("cache=%q sandbox clone calls=%d, err=%v", root, calls, err)
		}
	}
}

func TestBorrowedCheckoutCachesOnlyMissingRepository(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	repository := func(id string) domain.RepositoryContext {
		return domain.RepositoryContext{
			RepositoryID: id, Name: id, WorkspaceDir: id, CloneURL: newBranchRemote(t),
			BaseBranch: "master", WorkBranch: "feature/" + id, CreateNewWorkBranch: true,
		}
	}
	cold, warm := repository("cold"), repository("warm")
	if err := prepareRepository(t.Context(), filepath.Join(root, warm.WorkspaceDir), warm); err != nil {
		t.Fatal(err)
	}
	draft := filepath.Join(root, warm.WorkspaceDir, "README.md")
	if err := os.WriteFile(draft, []byte("draft"), 0o600); err != nil {
		t.Fatal(err)
	}
	warm.WorkBranch = "feature/next"
	calls := map[string]int{}
	ctx := gitwork.WithWorkspaceExecutor(gitwork.WithRepositoryCache(t.Context(), cache), func(ctx context.Context, dir string, cmd gitwork.WorkspaceCommand) (string, error) {
		rel, err := filepath.Rel(root, dir)
		if err != nil || !filepath.IsLocal(rel) || slices.Contains(cmd.Args, "clone") {
			t.Errorf("unexpected sandbox command in %q: %v", dir, cmd.Args)
			return "", errors.New("unexpected sandbox command")
		}
		calls[filepath.Base(dir)]++
		return gitwork.RunWorkspaceCommand(gitwork.WithWorkspaceExecutor(ctx, nil), dir, cmd)
	})
	e := &Engine{}
	ctx = withRepositoryProgress(ctx, e.executionSink("run", "build", 1, 1))
	if err := prepareRepositories(ctx, root, []domain.RepositoryContext{cold, warm}, true); err != nil {
		t.Fatal(err)
	}
	phases := map[string]string{}
	for _, item := range e.takePendingObservations("run") {
		if item.nodeID == "build" && shouldRecordLog(item.event) {
			phases[item.event.Name] = item.event.Phase
		}
	}
	if phases["workspace.clone.started"] != "start" || phases["workspace.clone.completed"] != "finish" {
		t.Errorf("missing node checkout log events: %v", phases)
	}
	if calls["warm"] == 0 || calls["cold"] == 0 {
		t.Errorf("workspace commands should run in the sandbox: %v", calls)
	}
	if got, err := os.ReadFile(draft); err != nil || string(got) != "draft" {
		t.Errorf("lost existing changes: %q (%v)", got, err)
	}
	for _, rc := range []domain.RepositoryContext{cold, warm} {
		dir := filepath.Join(root, rc.WorkspaceDir)
		origin, err := gitwork.C(t.Context(), dir, "remote", "get-url", "origin")
		if err != nil || origin != rc.CloneURL {
			t.Errorf("wrong remote in %s: %q (%v)", rc.RepositoryID, origin, err)
		}
		if got, err := gitwork.C(t.Context(), dir, "branch", "--show-current"); err != nil || got != rc.WorkBranch {
			t.Errorf("wrong branch in %s: %q (%v)", rc.RepositoryID, got, err)
		}
	}
	if _, err := gitwork.C(t.Context(), gitwork.RepositoryCachePath(cache, "cold"), "rev-parse", "HEAD"); err != nil {
		t.Errorf("cold cache not populated: %v", err)
	}
	if _, err := os.Stat(gitwork.RepositoryCachePath(cache, "warm")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("existing checkout touched host cache: %v", err)
	}
}
