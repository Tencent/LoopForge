package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"agentflow/internal/domain"
)

func TestTargetReviewTracksOnlyDeliveryChanges(t *testing.T) {
	_, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := RecordBaseline(dir, "main"); err != nil {
		t.Fatal(err)
	}
	git("checkout", "-q", "main")
	for _, p := range []string{"page.tpl", "ad.php", "guide.md", "spec.md"} {
		write(p, "upstream\n")
	}
	git("add", ".")
	git("commit", "-qm", "upstream work")
	base := git("rev-parse", "HEAD")
	git("checkout", "-q", "feature/existing")
	git("merge", "--ff-only", "main")
	write("one.go", "first\n")
	git("add", ".")
	git("commit", "-qm", "first feature commit")
	git("update-ref", "refs/remotes/origin/unrelated", git("rev-parse", "HEAD"))
	for _, p := range []string{"two.go", "three.go", "four.go", "five.go", "six.go", "seven.go"} {
		write(p, "第二次\n")
	}
	git("add", ".")
	git("commit", "-qm", "second feature commit")
	head := git("rev-parse", "HEAD")
	git("checkout", "-q", "main")
	write("more.tpl", "new upstream work\n")
	git("add", ".")
	git("commit", "-qm", "newer target")
	target := git("rev-parse", "HEAD")
	git("checkout", "-q", "feature/existing")
	write("untracked.go", "draft\n")
	write("two.go", "edited\n")
	write("pending.go", "staged-only\n")
	git("add", "pending.go")
	before := git("status", "--porcelain")
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing", BaseBranch: "main"}
	got := WorkspaceTargetReview(t.Context(), dir, rc, domain.ReviewTarget{SHA: target, MaxBytes: MaxPatchBytes})
	if got.Problem != "" || got.MergeBase != base || got.HeadSHA != head || len(got.Files) != 7 || got.Truncated || got.Uncommitted == nil || *got.Uncommitted != 3 || got.Untracked != 1 {
		t.Fatalf("target review: %+v", got)
	}
	if strings.Contains(got.Diff, "draft") || strings.Contains(got.Diff, "edited") || strings.Contains(got.Diff, "staged-only") || strings.Contains(got.Diff, ".tpl") || !strings.Contains(got.Diff, "first") {
		t.Fatal(got.Diff)
	}
	staged := WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes})
	if staged.Problem != "" || !strings.Contains(staged.Diff, "staged-only") || strings.Contains(staged.Diff, "upstream") || strings.Contains(staged.Diff, "draft") || strings.Contains(staged.Diff, "edited") {
		t.Fatal("staged comparison included target-only or unstaged changes", staged)
	}
	if before != git("status", "--porcelain") || git("rev-parse", "HEAD") != head {
		t.Fatal("checkout changed")
	}
	legacy := WorkspaceReviewDiff(t.Context(), dir, []domain.RepositoryContext{rc})
	if len(legacy) != 1 || strings.Count(legacy[0].Diff, "diff --git ") != 11 {
		t.Fatal("legacy comparison changed", legacy)
	}
	// The remote advanced, but a stale origin/main is not trusted.
	missing := strings.Repeat("a", 40)
	req := domain.ReviewTarget{SHA: missing, MaxBytes: MaxPatchBytes}
	if got := WorkspaceTargetReview(t.Context(), dir, rc, req); got.Problem != "history_unavailable" {
		t.Fatal(got)
	}
	req.Parents = map[string][]string{missing: {target}}
	if bridged := WorkspaceTargetReview(t.Context(), dir, rc, req); bridged.Diff != got.Diff || bridged.MergeBase != base {
		t.Fatal("could not bridge remote tip", bridged)
	}
	req.Parents[missing] = []string{target, strings.Repeat("b", 40)}
	if got := WorkspaceTargetReview(t.Context(), dir, rc, req); got.Problem != "history_unavailable" {
		t.Fatal("unproven ancestry", got)
	}
	rc.WorkBranch = "other"
	if got := WorkspaceTargetReview(t.Context(), dir, rc, req); got.Problem != "branch_changed" {
		t.Fatal("wrong checkout", got)
	}
}

func TestTargetReviewInventoryIndependentOfPatch(t *testing.T) {
	_, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	base := git("rev-parse", "HEAD")
	git("mv", "README.md", "renamed\tfile.md")
	for p, v := range map[string]string{".env": "not visible", "a.go": strings.Repeat("界", 500), "image.bin": "\x00\x01", "empty": ""} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "one")
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	req := domain.ReviewTarget{SHA: base, MaxBytes: MaxPatchBytes}
	all := WorkspaceTargetReview(t.Context(), dir, rc, req)
	if all.Problem != "" || len(all.Files) != 4 || all.Filtered != 1 || strings.Contains(all.Diff, "not visible") {
		t.Fatal(all)
	}
	files := map[string]ReviewFile{}
	for _, f := range all.Files {
		files[f.Path] = f
	}
	if !files["image.bin"].Binary || files["renamed\tfile.md"].From != "README.md" || files["a.go"].Added != 1 || files["empty"].Status != "A" {
		t.Fatal(files)
	}
	req.MaxBytes = strings.Index(all.Diff, "界") + 1
	part := WorkspaceTargetReview(t.Context(), dir, rc, req)
	if !part.Truncated || part.NextOffset == 0 || !utf8.ValidString(part.Diff) || len(part.Files) != 4 || part.Problem != "" {
		t.Fatal(part)
	}
	req.Offset = part.NextOffset
	req.MaxBytes = MaxPatchBytes
	rest := WorkspaceTargetReview(t.Context(), dir, rc, req)
	if part.Diff+rest.Diff != all.Diff || rest.NextOffset != 0 || rest.Problem != "" {
		t.Fatal(rest)
	}
	req = domain.ReviewTarget{SHA: git("rev-parse", "HEAD"), MaxBytes: MaxPatchBytes}
	if empty := WorkspaceTargetReview(t.Context(), dir, rc, req); empty.Problem != "" || empty.Files == nil || len(empty.Files) != 0 || empty.Diff != "" {
		t.Fatal(empty)
	}
}

func TestTargetReviewShallowCheckout(t *testing.T) {
	remote, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	git("commit", "--allow-empty", "-qm", "pushed feature")
	git("push", "-q", "origin", "feature/existing")
	base := git("rev-parse", "main")
	shallow := filepath.Join(t.TempDir(), "app")
	git("clone", "-q", "--no-local", "--single-branch", "--depth=1", "-b", "feature/existing", remote, shallow)
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	req := domain.ReviewTarget{SHA: base, MaxBytes: MaxPatchBytes}
	got := WorkspaceTargetReview(t.Context(), shallow, rc, req)
	if got.Problem != "history_unavailable" || got.Files != nil || got.Diff != "" {
		t.Fatal("missing history reported as clean", got)
	}
	if workBranchGit(t, shallow, "rev-parse", "--is-shallow-repository") != "true" {
		t.Fatal("modified checkout history")
	}
}
