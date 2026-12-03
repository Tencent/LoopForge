package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// A previous run pushed its work branch, so the shared checkout cache learned
// it from the remote. The cache never prunes, so it still holds the branch
// after it is merged and deleted. A later checkout of the base branch from
// that cache therefore gets origin/<base> at the previous run's tip. A new
// requirement must still start from the current base branch, not from the
// already-delivered code.
func TestPrepareRepositoryStartsFromCurrentBaseDespiteStaleCachedTrackingRef(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source, remote := selectedBranchTestRemote(t)
	mustGit(t, source, "push", remote, "master")
	ctx := context.Background()

	// A previous run branched off master and pushed its work branch.
	previous := filepath.Join(root, "previous-run")
	previousRepo := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, DefaultBranch: "master", WorkBranch: "feature/previous"}
	if err := prepareRepository(ctx, previous, previousRepo); err != nil {
		t.Fatal(err)
	}
	// Clones do not inherit the source's local config; give the run workspace a
	// commit identity so the test does not depend on the runner's global config.
	mustGit(t, previous, "config", "user.name", "Test")
	mustGit(t, previous, "config", "user.email", "test@example.com")
	gitCommitFile(t, previous, "delivered.txt", "already delivered\n")
	mustGit(t, previous, "push", remote, "feature/previous")

	// The cache already fetched the work branch while it existed.
	cacheRoot := t.TempDir()
	cache := gitwork.RepositoryCachePath(cacheRoot, "repo")
	tempRemote := filepath.Join(root, "remote-snapshot.git")
	mustGit(t, "", "clone", "--bare", remote, tempRemote)
	mustGit(t, "", "clone", "--bare", tempRemote, cache)

	// The work branch is merged and deleted, and the base branch moves on.
	mustGit(t, source, "fetch", remote, "+refs/heads/*:refs/remotes/previous/*")
	mustGit(t, source, "checkout", "-b", "feature/previous", "previous/feature/previous")
	mustGit(t, source, "checkout", "master")
	mustGit(t, source, "merge", "--no-ff", "-m", "merge previous", "feature/previous")
	mustGit(t, source, "push", remote, "master")
	mustGit(t, source, "push", remote, "--delete", "feature/previous")
	gitCommitFile(t, source, "base-moved.txt", "base moved on\n")
	mustGit(t, source, "push", remote, "master")
	want, err := gitC(ctx, source, "rev-parse", "master")
	if err != nil {
		t.Fatal(err)
	}
	if gone, _ := gitC(ctx, source, "ls-remote", "--heads", remote, "feature/previous"); gone != "" {
		t.Fatalf("work branch still on the remote: %q", gone)
	}

	// The next requirement clones the base branch from the cache.
	ctx = gitwork.WithRepositoryCache(ctx, cacheRoot)
	workspace := filepath.Join(root, "next-run")
	repository := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, DefaultBranch: "master", WorkBranch: "feature/next"}
	if err := prepareRepository(ctx, workspace, repository); err != nil {
		t.Fatal(err)
	}
	baseline, ok := gitRevParse(ctx, workspace, "agentflow-base")
	if !ok || baseline != want {
		t.Fatalf("baseline = %q (ok=%v), want current master %q", baseline, ok, want)
	}
	if _, err := os.Stat(filepath.Join(workspace, "base-moved.txt")); err != nil {
		t.Fatalf("new run does not start from the current base branch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "delivered.txt")); err != nil {
		t.Fatalf("previous work branch content missing from the new baseline: %v", err)
	}
	branch, err := gitC(ctx, workspace, "branch", "--show-current")
	if err != nil || branch != "feature/next" {
		t.Fatalf("work branch = %q, err=%v", branch, err)
	}
}
