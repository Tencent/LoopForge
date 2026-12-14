package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

// A run resumed on its own work branch fetches that branch from the remote
// when it starts; its base branch was fetched during an earlier run. The
// remote moves master on, and the resumed workspace still tracks origin/master
// at the previous run's tip, which already contains its own delivered work. A
// new requirement must start from the current base branch, not from the
// already-delivered code.
func TestPrepareRepositoryStartsFromCurrentBaseDespiteStaleCachedTrackingRef(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source, remote := selectedBranchTestRemote(t)
	for _, branch := range []string{"master", "feature/continue"} {
		mustGit(t, source, "push", remote, branch+":"+branch)
	}
	ctx := context.Background()
	masterTip := func() string {
		t.Helper()
		out, err := gitC(ctx, source, "rev-parse", "master")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// A previous run branched off master and pushed its work branch.
	previous := filepath.Join(root, "previous-run")
	// Once the previous requirement's own work branch exists, a run of it
	// fetches that branch next to the base branch it fetched earlier, instead
	// of cloning afresh.
	previousRepo := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, DefaultBranch: "master", WorkBranch: "feature/previous", CreateNewWorkBranch: true}
	if err := prepareRepository(ctx, previous, previousRepo); err != nil {
		t.Fatal(err)
	}
	// Clones do not inherit the source's local config; give the run workspace a
	// commit identity so the test does not depend on the runner's global config.
	mustGit(t, previous, "config", "user.name", "Test")
	mustGit(t, previous, "config", "user.email", "test@example.com")
	gitCommitFile(t, previous, "delivered.txt", "already delivered\n")
	mustGit(t, previous, "push", remote, "feature/previous")
	// The same requirement is retried while its work branch still exists: the
	// cached workspace is resumed and fetches the work branch next to the base
	// branch, so origin/master keeps the tip fetched during the first run.
	if err := prepareRepository(ctx, previous, previousRepo); err != nil {
		t.Fatal(err)
	}
	staleBase := masterTip()

	// The work branch is merged and deleted on the remote.
	mustGit(t, source, "fetch", remote, "+refs/heads/feature/previous:refs/remotes/previous/feature/previous")
	mustGit(t, source, "checkout", "master")
	mustGit(t, source, "merge", "--no-ff", "-m", "merge previous", "previous/feature/previous")
	mustGit(t, source, "push", remote, "master")
	mustGit(t, source, "push", remote, "--delete", "feature/previous")

	// The base branch moves on after the run workspace last fetched it.
	gitCommitFile(t, source, "base-moved.txt", "base moved on\n")
	mustGit(t, source, "push", remote, "master")
	want := masterTip()
	if want == staleBase {
		t.Fatal("base branch did not move")
	}
	// The workspace still tracks origin/master at the stale tip and does not
	// have the new base commit.
	if got, _ := gitRevParse(ctx, previous, "refs/remotes/origin/master"); got != staleBase {
		t.Fatalf("workspace origin/master = %q, want the stale tip %q", got, staleBase)
	}
	if _, err := os.Stat(filepath.Join(previous, "base-moved.txt")); err == nil {
		t.Fatal("fixture: the reused workspace already has the new base commit")
	}

	// A new requirement reuses the workspace.
	repository := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, DefaultBranch: "master"}
	if err := prepareRepository(ctx, previous, repository); err != nil {
		t.Fatal(err)
	}
	baseline, ok := gitRevParse(ctx, previous, "agentflow-base")
	if !ok || baseline != want {
		t.Fatalf("baseline = %q (ok=%v), want current master %q", baseline, ok, want)
	}
	// The cache stays on the previous run's work branch; its content is not the
	// new run's starting point. The base each run branches from is the moved
	// ref recorded as the baseline.
	if _, err := gitC(ctx, previous, "merge-base", "--is-ancestor", want, "agentflow-base"); err != nil {
		t.Fatalf("agentflow-base does not contain the current base commit: %v", err)
	}
	if _, err := gitC(ctx, previous, "show", "agentflow-base:base-moved.txt"); err != nil {
		t.Fatalf("agentflow-base does not start from the current base branch: %v", err)
	}
	if _, err := gitC(ctx, previous, "checkout", "--quiet", "-B", "feature/probe", "agentflow-base"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(previous, "base-moved.txt")); err != nil {
		t.Fatalf("a new work branch does not start from the current base branch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(previous, "delivered.txt")); err != nil {
		t.Fatalf("a new work branch is missing the base content: %v", err)
	}
	if branch, _ := gitC(ctx, previous, "branch", "--show-current"); branch != "feature/probe" {
		t.Fatalf("work branch = %q, want feature/probe", branch)
	}
}
