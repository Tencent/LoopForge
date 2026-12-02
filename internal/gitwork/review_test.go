package gitwork

import (
	"os"
	"path/filepath"
	"slices"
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
	workBranchGit(t, checkout, "gc")
	for _, detached := range []bool{false, true} {
		if detached {
			workBranchGit(t, checkout, "checkout", "--detach")
		}
		packed := WorkspaceReviewDiff(t.Context(), checkout, []domain.RepositoryContext{{Name: "Application"}})
		if len(packed) != 1 || packed[0].Problem != "" || packed[0].Diff != got[0].Diff {
			t.Fatalf("review of packed checkout (detached=%t) = %+v", detached, packed)
		}
	}
}

func TestReviewSnapshotUsesOnlyGitObjectFilesAndFreshMetadata(t *testing.T) {
	_, checkout := workBranchFixture(t)
	workspace, err := os.OpenRoot(checkout)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	metadata, err := workspaceCheckoutMetadata(workspace, ".")
	if err != nil {
		t.Fatal(err)
	}
	if err = RecordBaseline(checkout, "main"); err != nil {
		t.Fatal(err)
	}
	baseline, err := reviewBaseline(workspace, metadata.dir)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, head, err := reviewSnapshot(t.Context(), workspace, metadata, baseline)
	if err != nil || head != baseline {
		t.Fatalf("snapshot HEAD = %q, err = %v", head, err)
	}
	defer os.RemoveAll(snapshot)
	entries, err := os.ReadDir(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, []string{"HEAD", "config", "objects", "refs"}) {
		t.Fatalf("snapshot metadata = %v", names)
	}
	config, err := os.ReadFile(filepath.Join(snapshot, "config"))
	if err != nil || string(config) != "[core]\nattributesFile = "+os.DevNull+"\n" {
		t.Fatalf("snapshot config = %q, err = %v", config, err)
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
