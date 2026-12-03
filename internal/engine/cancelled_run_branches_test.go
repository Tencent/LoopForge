package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// A cancelled child LOOP drops its local work branch from the shared
// checkout but leaves the pushed remote branch alone: nothing records which
// commit the platform pushed, so the remote head may be somebody else's.
func TestCancelledRunKeepsRemoteWorkBranch(t *testing.T) {
	root := t.TempDir()
	source, remote := filepath.Join(root, "source"), filepath.Join(root, "remote.git")
	if err := os.MkdirAll(source, 0o700); err != nil {
		t.Fatal(err)
	}
	testGit(t, source, "init", "-b", "master")
	testGit(t, source, "config", "user.email", "test@example.com")
	testGit(t, source, "config", "user.name", "Test")
	testGit(t, source, "commit", "--allow-empty", "-m", "base")
	if out, err := exec.Command("git", "clone", "--bare", source, remote).CombinedOutput(); err != nil {
		t.Fatalf("bare: %v %s", err, out)
	}

	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(filepath.Join(root, "workspaces")))

	const branch = domain.DefaultWorkBranchPrefix + "cancelled-child"
	// Same clone shape as prepareRepository: single branch of the base.
	checkout := filepath.Join(e.sandboxes.RunWorkspace("run-owner"), "app")
	if out, err := exec.Command("git", "clone", "--no-hardlinks", "--single-branch", "--branch", "master", remote, checkout).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	testGit(t, checkout, "config", "user.email", "test@example.com")
	testGit(t, checkout, "config", "user.name", "Test")
	testGit(t, checkout, "checkout", "-b", branch)
	testGit(t, checkout, "commit", "--allow-empty", "-m", "agent work")
	testGit(t, checkout, "push", "-u", "origin", branch)
	pushed := testGit(t, checkout, "rev-parse", "HEAD")

	child := domain.Run{
		ID:               "run-child",
		Status:           "cancelled",
		ExecutionContext: domain.TelemetryContext{WorkspaceRunID: "run-owner"},
		Repositories:     []domain.RepositoryContext{{RepositoryID: "repo-1", Name: "app", CloneURL: remote, BaseBranch: "master", WorkBranch: branch, CreateNewWorkBranch: true, WorkspaceDir: "app"}},
	}
	e.cleanupCancelledRunBranches(child)

	if out := testGit(t, checkout, "branch", "--list", branch); out != "" {
		t.Fatalf("local work branch survived cleanup: %q", out)
	}
	if head := testGit(t, checkout, "symbolic-ref", "--short", "HEAD"); head != "master" {
		t.Fatalf("checkout HEAD = %q, want master", head)
	}
	if got := testGit(t, remote, "rev-parse", "refs/heads/"+branch); got != pushed {
		t.Fatalf("remote work branch = %q, want kept at %s", got, pushed)
	}
}
