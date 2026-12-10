package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

// A cached workspace keeps the work branch of its run when it is resumed after
// the remote base branch moved on: the base ref moves with the remote, the
// checkout does not switch branch and nothing already committed or left
// uncommitted in the tree is dropped.
func TestResumedWorkspaceKeepsWorkBranchWhenBaseMoved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	source, remote := selectedBranchTestRemote(t)
	mustGit(t, source, "push", remote, "master:master")
	workspace := filepath.Join(root, "workspace")
	repository := domain.RepositoryContext{RepositoryID: "repo", CloneURL: remote, DefaultBranch: "master", WorkBranch: "feature/work"}
	if err := prepareRepository(ctx, workspace, repository); err != nil {
		t.Fatal(err)
	}
	mustGit(t, workspace, "config", "user.name", "Test")
	mustGit(t, workspace, "config", "user.email", "test@example.com")
	gitCommitFile(t, workspace, "committed.txt", "committed\n")
	if err := os.WriteFile(filepath.Join(workspace, "uncommitted.txt"), []byte("pending\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCommitFile(t, source, "base-moved-again.txt", "again\n")
	mustGit(t, source, "push", remote, "master")

	if err := prepareRepository(ctx, workspace, repository); err != nil {
		t.Fatal(err)
	}
	if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); branch != "feature/work" {
		t.Fatalf("resume switched the checkout to %q, want feature/work", branch)
	}
	if got, err := os.ReadFile(filepath.Join(workspace, "uncommitted.txt")); err != nil || string(got) != "pending\n" {
		t.Fatalf("resume dropped the uncommitted file: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "committed.txt")); err != nil {
		t.Fatalf("resume dropped the committed work: %v", err)
	}
	moved, ok := gitRevParse(ctx, workspace, "agentflow-base")
	if !ok {
		t.Fatal("agentflow-base is missing")
	}
	if got, _ := gitC(ctx, workspace, "rev-parse", "origin/master"); moved != got {
		t.Fatalf("agentflow-base = %q, want the refreshed base %q", moved, got)
	}
	if _, err := gitC(ctx, workspace, "show", "agentflow-base:base-moved-again.txt"); err != nil {
		t.Fatalf("agentflow-base does not follow the moved base: %v", err)
	}
}
