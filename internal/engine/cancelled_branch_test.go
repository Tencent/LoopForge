package engine

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestCancellationPreservesRemoteWorkBranches(t *testing.T) {
	e, _ := newRecoveryEngine(t)
	root := t.TempDir()
	testGit(t, root, "init", "-q", "--bare", "remote.git")
	remote := filepath.Join(root, "remote.git")
	endpoint := (&url.URL{Scheme: "file", Path: remote}).String()
	testGit(t, root, "init", "-q", "-b", "main", "author")
	author := filepath.Join(root, "author")
	testGit(t, author, "config", "user.name", "Test")
	testGit(t, author, "config", "user.email", "test@example.test")
	testGit(t, author, "commit", "--allow-empty", "-qm", "base")
	testGit(t, author, "push", "-q", endpoint, "HEAD:refs/heads/main")
	for _, tc := range []struct {
		name            string
		branch          string
		create, advance bool
	}{
		{"pre-existing", "feature/existing", false, false},
		{"author advanced", "feature/advanced", false, true},
		{"new name claimed by author", "feature/new", true, true},
		{"custom prefix", "dev/custom", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := "refs/heads/" + tc.branch
			if !tc.create {
				testGit(t, author, "push", "-q", endpoint, "HEAD:"+ref)
			}
			run := domain.Run{ID: "never-claimed", Status: "cancelled", WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf"},
				Repositories: []domain.RepositoryContext{{RepositoryID: "repo", Name: "repo", CloneURL: endpoint, BaseBranch: "main", WorkBranch: tc.branch, CreateNewWorkBranch: tc.create}}}
			if tc.advance {
				testGit(t, author, "commit", "--allow-empty", "-qm", "author work")
				testGit(t, author, "push", "-q", endpoint, "HEAD:"+ref)
			}
			want := testGit(t, author, "rev-parse", "HEAD")
			e.cleanupCancelledRunBranches(run)
			if got := testGit(t, remote, "rev-parse", "--verify", ref); got != want {
				t.Fatalf("remote tip=%s, want %s", got, want)
			}
		})
	}
}

func TestCancellationPreservesExistingBranchInSharedCheckout(t *testing.T) {
	e, _ := newRecoveryEngine(t)
	dir := filepath.Join(e.sandboxes.RunWorkspace("owner"), "src")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		return testGit(t, dir, append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.test"}, args...)...)
	}
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "base")
	git("checkout", "-qb", "feature/existing")
	git("commit", "--allow-empty", "-qm", "user commit")
	want := git("rev-parse", "HEAD")
	run := domain.Run{ID: "cancelled-child", Status: "cancelled", WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf"},
		ExecutionContext: domain.TelemetryContext{WorkspaceRunID: "owner"},
		Repositories:     []domain.RepositoryContext{{RepositoryID: "repo", Name: "repo", WorkspaceDir: "src", BaseBranch: "main", WorkBranch: "feature/existing"}}}
	e.cleanupCancelledRunBranches(run)
	// A runner can also have been asked to create this name before the user
	// committed to it. In both cases the unique commit must remain reachable.
	run.Repositories[0].CreateNewWorkBranch = true
	e.cleanupCancelledRunBranches(run)
	if got := git("rev-parse", "--verify", "refs/heads/feature/existing"); got != want {
		t.Fatalf("local tip=%s want %s", got, want)
	}
	git("checkout", "-qb", "feature/empty", "main")
	rc := &run.Repositories[0]
	rc.BaseBranch, rc.DefaultBranch, rc.WorkBranch = "", "main", "feature/empty"
	e.cleanupCancelledRunBranches(run)
	if got := git("branch", "--list", rc.WorkBranch); got != "" {
		t.Fatalf("empty branch based on default not reclaimed: %s", got)
	}
}
