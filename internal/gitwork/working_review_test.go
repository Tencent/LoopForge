package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestWorkingReviewKeepsIndexAndSeparatesChanges(t *testing.T) {
	_, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	head := git("rev-parse", "HEAD")
	write("README.md", "staged content\n")
	git("add", "README.md")
	write("README.md", "unstaged content\n")
	write("new.go", "package example\n")
	write(".env", "TOP_SECRET_TOKEN\n")
	write("image.bin", "\x00\x01\x02")
	git("add", "-N", "image.bin")
	beforeStatus := git("status", "--porcelain=v1", "--untracked-files=all")
	indexBefore, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	stage := WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes})
	if stage.Problem != "" || stage.HeadSHA != head || len(stage.Files) != 1 || stage.Files[0].Path != "README.md" || !strings.Contains(stage.Diff, "+staged content") || strings.Contains(stage.Diff, "unstaged content") || stage.State == "" {
		t.Fatalf("staged: %+v", stage)
	}
	pending := WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: "unstaged", MaxBytes: MaxPatchBytes})
	if pending.Problem != "" || pending.HeadSHA != head || len(pending.Files) != 3 || !strings.Contains(pending.Diff, "+unstaged content") || !strings.Contains(pending.Diff, "new.go") || strings.Contains(pending.Diff, "TOP_SECRET_TOKEN") || pending.Filtered < 1 || pending.State == "" {
		t.Fatalf("unstaged: %+v", pending)
	}
	indexAfter, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	if string(indexBefore) != string(indexAfter) || beforeStatus != git("status", "--porcelain=v1", "--untracked-files=all") {
		t.Fatal("viewer modified the real index or working tree")
	}
	write("image.bin", "\x00\x03\x04")
	changed := WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: "unstaged", MaxBytes: 1})
	if changed.Problem != "" || changed.State == pending.State {
		t.Fatal("binary content changes must alter the review state", changed.Problem)
	}
	if changed.State == WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: 1}).State {
		t.Fatal("scope must bind the state")
	}
}

func TestWorkingReviewLargePages(t *testing.T) {
	_, dir := workBranchFixture(t)
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	for _, scope := range []string{"unstaged", "staged"} {
		p := filepath.Join(dir, "large.txt")
		if err := os.WriteFile(p, []byte(strings.Repeat("a", 17<<20)+"THE-END\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if scope == "staged" {
			workBranchGit(t, dir, "add", "large.txt")
		}
		req := domain.WorkingReviewRequest{Scope: scope, MaxBytes: 65536}
		first := WorkspaceWorkingReview(t.Context(), dir, rc, req)
		if first.Problem != "" || len(first.Files) != 1 || len(first.Diff) != 65536 || first.NextOffset != 65536 || !first.Truncated || first.State == "" {
			t.Fatalf("%s: %s / %d files, next=%d", scope, first.Problem, len(first.Files), first.NextOffset)
		}
		req.Offset = 17 << 20
		last := WorkspaceWorkingReview(t.Context(), dir, rc, req)
		if last.Problem != "" || last.State != first.State || last.NextOffset != 0 || !strings.Contains(last.Diff, "THE-END") {
			t.Errorf("wrong tail %s: %s / %d", scope, last.Problem, last.NextOffset)
		}
	}
}

func TestWorkingReviewSplitIndex(t *testing.T) {
	_, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	head := git("rev-parse", "HEAD")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("staged")
	git("add", "README.md")
	req := domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes}
	normal := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	git("update-index", "--split-index")
	write("local")
	shared := filepath.Join(dir, git("rev-parse", "--shared-index-path"))
	read := func(name string) string {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	idx := filepath.Join(dir, ".git", "index")
	before, base := read(idx), read(shared)
	staged := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	req.Scope = "unstaged"
	work := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	target := WorkspaceTargetReview(t.Context(), dir, rc, domain.ReviewTarget{SHA: head, MaxBytes: 4096})
	if staged.Problem != "" || staged.State != normal.State || !strings.Contains(staged.Diff, "+staged") || !strings.Contains(work.Diff, "+local") || target.Uncommitted == nil || *target.Uncommitted != 1 {
		t.Fatalf("staged=%+v work=%+v target=%+v", staged, work, target)
	}
	if read(idx) != before || read(shared) != base {
		t.Fatal("modified real index")
	}
	if err := os.Rename(shared, shared+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared+".saved", shared); err != nil {
		t.Fatal(err)
	}
	if x := WorkspaceWorkingReview(t.Context(), dir, rc, req); x.Problem != "index_unavailable" || x.Diff != "" {
		t.Fatalf("accepted linked shared index: %+v", x)
	}
}

func TestWorkingReviewPagingAndBranchProof(t *testing.T) {
	_, dir := workBranchFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(strings.Repeat("变", 500)), 0600); err != nil {
		t.Fatal(err)
	}
	workBranchGit(t, dir, "add", "large.txt")
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	req := domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes}
	all := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	if all.Problem != "" || len(all.Files) != 1 {
		t.Fatal(all)
	}
	req.MaxBytes = strings.Index(all.Diff, "变") + 1
	first := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	if first.Problem != "" || !first.Truncated || first.NextOffset == 0 {
		t.Fatal(first)
	}
	req.Offset, req.MaxBytes = first.NextOffset, MaxPatchBytes
	second := WorkspaceWorkingReview(t.Context(), dir, rc, req)
	if first.Diff+second.Diff != all.Diff || first.State != second.State || second.NextOffset != 0 {
		t.Fatal("pages differ", second.Problem)
	}
	rc.WorkBranch = "unrelated"
	if got := WorkspaceWorkingReview(t.Context(), dir, rc, req); got.Problem != "branch_changed" || got.Diff != "" {
		t.Fatal(got)
	}
}

func TestWorkingReviewExcludesSecretsAndDoesNotFollowSymlinks(t *testing.T) {
	_, dir := workBranchFixture(t)
	git := func(args ...string) string { return workBranchGit(t, dir, args...) }
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".env", "fixture-secret-staged\n")
	git("add", "-f", ".env")
	write(".pypirc", "fixture-secret-untracked\n")
	write("local-only.txt", "fixture-ignored-private\n")
	if err := os.MkdirAll(filepath.Join(dir, ".test-home", "config"), 0700); err != nil {
		t.Fatal(err)
	}
	write(".test-home/config/local.json", "fixture-temporary-secret\n")
	git("add", "-N", ".test-home/config/local.json")
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "exclude"), []byte("local-only.txt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	victimDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(victimDir, "data"), []byte("fixture-outside-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victimDir, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "external-diff-ran")
	git("config", "diff.external", "touch "+marker)
	rc := domain.RepositoryContext{Name: "app", WorkBranch: "feature/existing"}
	for _, scope := range []string{"staged", "unstaged"} {
		result := WorkspaceWorkingReview(t.Context(), dir, rc, domain.WorkingReviewRequest{Scope: scope, MaxBytes: MaxPatchBytes})
		if result.Problem != "" || strings.Contains(result.Diff, "fixture-secret") || strings.Contains(result.Diff, "fixture-outside-secret") || strings.Contains(result.Diff, "fixture-ignored-private") || strings.Contains(result.Diff, "fixture-temporary-secret") || strings.Contains(result.Diff, ".pypirc") || strings.Contains(result.Diff, ".env") {
			t.Fatalf("%s exposed a restricted path or failed: %+v", scope, result)
		}
		if result.Filtered == 0 {
			t.Fatalf("%s did not report restricted paths", scope)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("untrusted checkout configuration was executed")
	}
}

func TestWorkingReviewLinkedWorktreeUsesItsOwnIndex(t *testing.T) {
	_, mainCheckout := workBranchFixture(t)
	workspace := filepath.Dir(mainCheckout)
	linked := filepath.Join(workspace, "linked")
	workBranchGit(t, mainCheckout, "worktree", "add", "-q", "-b", "work", linked, "origin/main")
	if err := os.WriteFile(filepath.Join(linked, "linked.go"), []byte("linked change\n"), 0600); err != nil {
		t.Fatal(err)
	}
	workBranchGit(t, linked, "add", "linked.go")
	before := workBranchGit(t, linked, "status", "--porcelain")
	rc := domain.RepositoryContext{Name: "linked", WorkspaceDir: "linked", WorkBranch: "work"}
	got := WorkspaceWorkingReview(t.Context(), workspace, rc, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes})
	if got.Problem != "" || !strings.Contains(got.Diff, "+linked change") || before != workBranchGit(t, linked, "status", "--porcelain") {
		t.Fatal("linked worktree review failed or modified state", got)
	}
	if denied := WorkspaceWorkingReview(t.Context(), linked, domain.RepositoryContext{Name: "linked", WorkBranch: "work"}, domain.WorkingReviewRequest{Scope: "staged", MaxBytes: MaxPatchBytes}); denied.Problem != "checkout_unavailable" {
		t.Fatal("accepted metadata outside workspace", denied)
	}
}
