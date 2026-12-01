package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestWorkspaceReviewDiffShowsCommittedChangesAgainstFrozenBaseline(t *testing.T) {
	_, checkout := workBranchFixture(t)
	if err := RecordBaseline(checkout, "main"); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"code.txt": "committed change\n", "mcporter.json": "local credential fixture\n"} {
		if err := os.WriteFile(filepath.Join(checkout, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	workBranchGit(t, checkout, "add", "code.txt", "mcporter.json")
	workBranchGit(t, checkout, "commit", "-qm", "Deliver code")
	if err := os.WriteFile(filepath.Join(checkout, "code.txt"), []byte("working tree draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := WorkspaceReviewDiff(t.Context(), checkout, []domain.RepositoryContext{
		{Name: "Application"}, {Name: "Outside workspace", WorkspaceDir: "../source"},
	})
	if len(got) != 2 || got[0].Problem != "" || got[1].Problem != "checkout_unavailable" {
		t.Fatalf("unexpected review diff: %+v", got)
	}
	if !strings.Contains(got[0].Diff, "+committed change") ||
		strings.Contains(got[0].Diff, "credential fixture") || strings.Contains(got[0].Diff, "working tree draft") {
		t.Fatalf("review diff compared the wrong content: %q", got[0].Diff)
	}
}

func TestWorkspaceReviewDiffUsesLinkedWorktreeFrozenBaseline(t *testing.T) {
	remote, mainCheckout := workBranchFixture(t)
	workspace := filepath.Dir(mainCheckout)
	linked := filepath.Join(workspace, "linked")
	workBranchGit(t, mainCheckout, "worktree", "add", "-q", "-b", "work", linked, "origin/main")
	if err := RecordBaseline(mainCheckout, "main"); err != nil {
		t.Fatal(err)
	}
	bound := WithWorkspaceCheckoutRoot(t.Context(), workspace)
	if exists, err := ExistingSOPCheckout(bound, linked, remote); err != nil || !exists {
		t.Fatalf("linked checkout was not recognized: existing=%t, err=%v", exists, err)
	}
	repositories := []domain.RepositoryContext{{Name: "Application", WorkspaceDir: "linked"}}
	if got := WorkspaceReviewDiff(t.Context(), workspace, repositories); len(got) != 1 || got[0].Problem != "baseline_unavailable" {
		t.Fatalf("another checkout's frozen baseline was reused: %+v", got)
	}
	if err := RecordBaselineContext(bound, linked, "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "code.txt"), []byte("linked change\n"), 0600); err != nil {
		t.Fatal(err)
	}
	workBranchGit(t, linked, "add", "code.txt")
	workBranchGit(t, linked, "commit", "-qm", "Deliver code")
	workBranchGit(t, linked, "update-ref", "refs/remotes/origin/main", "HEAD")
	if err := RecordBaselineContext(bound, linked, "main"); err != nil {
		t.Fatal(err)
	}
	workBranchGit(t, mainCheckout, "gc") // Exercise the shared object pack and packed refs.
	if got := WorkspaceReviewDiff(t.Context(), workspace, repositories); len(got) != 1 || got[0].Problem != "" || !strings.Contains(got[0].Diff, "+linked change") {
		t.Fatalf("review did not show the committed change against the frozen baseline: %+v", got)
	}
	if got := WorkspaceReviewDiff(t.Context(), linked, []domain.RepositoryContext{{Name: "Application"}}); len(got) != 1 || got[0].Problem != "checkout_unavailable" {
		t.Fatalf("review resolved metadata outside its workspace: %+v", got)
	}
}
