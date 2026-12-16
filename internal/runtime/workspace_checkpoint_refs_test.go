package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestWorkspaceCheckpointScopesOnlyManagedOriginRefs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "repo")
	testRuntimeGit(t, root, "init", "-q", "-b", "main", dir)
	git := func(args ...string) string { return testRuntimeGit(t, dir, args...) }
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-qm", "base")
	git("branch", "local/keep")
	git("update-ref", "refs/remotes/origin/packed", "HEAD")
	git("pack-refs", "--all")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	for _, name := range []string{"origin/main", "origin/release", "origin/team/base", "origin/team/work", "origin/team/extra", "origin/extra", "other/keep"} {
		git("update-ref", "--create-reflog", "refs/remotes/"+name, "HEAD")
	}
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "work.txt")
	repo := domain.RepositoryContext{WorkspaceDir: "repo", DefaultBranch: "main", BaseBranch: "team/base", IntegrateBranch: "release", WorkBranch: "team/work"}
	check := func(scoped bool, repos ...domain.RepositoryContext) {
		t.Helper()
		archive, err := CreateWorkspaceCheckpointContext(t.Context(), root, repos...)
		if err != nil {
			t.Fatal(err)
		}
		restored := t.TempDir()
		if err := RestoreWorkspaceCheckpoint(restored, archive); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(restored, "repo")
		for _, prefix := range []string{"refs/remotes/", "logs/refs/remotes/"} {
			for _, name := range []string{"origin/main", "origin/release", "origin/team/base", "origin/team/work", "other/keep"} {
				if _, err := os.Stat(filepath.Join(dst, ".git", prefix+name)); err != nil {
					t.Fatalf("lost %s%s: %v", prefix, name, err)
				}
			}
			for _, name := range []string{"origin/team/extra", "origin/extra"} {
				_, err := os.Stat(filepath.Join(dst, ".git", prefix+name))
				if scoped && !os.IsNotExist(err) || !scoped && err != nil {
					t.Fatalf("scoped=%t, %s%s: %v", scoped, prefix, name, err)
				}
			}
		}
		testRuntimeGit(t, dst, "rev-parse", "origin/HEAD", "origin/packed", "local/keep")
		if got := testRuntimeGit(t, dst, "show", ":work.txt"); got != "local" {
			t.Fatalf("lost staged contents: %q", got)
		}
	}
	check(false, repo) // An ordinary clone has no run marker.
	if err := gitwork.RecordBaseline(dir, "main"); err != nil {
		t.Fatal(err)
	}
	check(true, repo)
	check(false) // Conversation and retry snapshots still capture every ref.
}
