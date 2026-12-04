package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

// A cached checkout that is still on agentflow-base (a read-only repository or
// one without a work branch checks the base out) is resumed after the remote
// base moved on: the base ref moves with it even though it is the checked-out
// branch, and a file left in the tree survives.
func TestResumedBaseCheckoutFollowsMovedBase(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		repository domain.RepositoryContext
	}{
		{name: "read-only", repository: domain.RepositoryContext{RepositoryID: "repo", DefaultBranch: "master", ReadOnly: true}},
		{name: "no-work-branch", repository: domain.RepositoryContext{RepositoryID: "repo", DefaultBranch: "master", WorkBranch: ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			root := t.TempDir()
			source, remote := selectedBranchTestRemote(t)
			mustGit(t, source, "push", remote, "master:master")
			workspace := filepath.Join(root, "workspace")
			repository := tc.repository
			repository.CloneURL = remote
			if err := prepareRepository(ctx, workspace, repository); err != nil {
				t.Fatal(err)
			}
			if branch, _ := gitC(ctx, workspace, "branch", "--show-current"); branch != "agentflow-base" {
				t.Fatalf("fixture checked out %q, want agentflow-base", branch)
			}
			if err := os.WriteFile(filepath.Join(workspace, "scratch.txt"), []byte("scratch\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			gitCommitFile(t, source, "base-moved.txt", "moved\n")
			mustGit(t, source, "push", remote, "master")

			if err := prepareRepository(ctx, workspace, repository); err != nil {
				t.Fatalf("resume after the base moved: %v", err)
			}
			moved, ok := gitRevParse(ctx, workspace, "agentflow-base")
			if !ok {
				t.Fatal("agentflow-base is missing")
			}
			if got, _ := gitC(ctx, workspace, "rev-parse", "origin/master"); moved != got {
				t.Fatalf("agentflow-base = %q, want the refreshed base %q", moved, got)
			}
			if _, err := gitC(ctx, workspace, "show", "agentflow-base:base-moved.txt"); err != nil {
				t.Fatalf("agentflow-base does not follow the moved base: %v", err)
			}
			if got, err := os.ReadFile(filepath.Join(workspace, "scratch.txt")); err != nil || string(got) != "scratch\n" {
				t.Fatalf("resume dropped the file left in the tree: %q %v", got, err)
			}
		})
	}
}
