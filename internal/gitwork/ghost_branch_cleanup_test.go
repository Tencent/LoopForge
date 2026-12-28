package gitwork

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGitTestCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func TestCleanupEmptyBranchWhileSharedCheckoutMoved(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string { return runGitTestCmd(t, dir, args...) }
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "first")
	git("branch", "unrelated")
	git("commit", "--allow-empty", "-qm", "base")
	git("branch", "feature/empty")
	git("checkout", "-q", "unrelated")
	head := git("rev-parse", "HEAD")
	if ok, err := CleanupLocalSOPBranch(t.Context(), dir, "feature/empty", "main"); err != nil || !ok {
		t.Fatalf("empty branch retained: %v", err)
	}
	if git("branch", "--list", "feature/empty") != "" || git("symbolic-ref", "--short", "HEAD") != "unrelated" || git("rev-parse", "HEAD") != head {
		t.Fatal("unexpected shared checkout state")
	}
	git("worktree", "add", "-q", "-b", "in-use", filepath.Join(t.TempDir(), "peer"), "main")
	if ok, _ := CleanupLocalSOPBranch(t.Context(), dir, "in-use", "main"); ok || git("branch", "--list", "in-use") == "" {
		t.Fatal("branch checked out elsewhere was removed")
	}
}

func TestDeleteRemoteWorkBranchAndCleanupLocalSOPBranch(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	remote := filepath.Join(tmp, "remote.git")
	work := filepath.Join(tmp, "work")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, remote, "init", "--bare", "-b", "main")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, work, "init", "-b", "main")
	runGitTestCmd(t, work, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, work, "add", "README.md")
	runGitTestCmd(t, work, "commit", "-m", "init")
	runGitTestCmd(t, work, "push", "-u", "origin", "main")

	// Create SOP branch locally, push to remote, and also leave an uncommitted file.
	const ghostBranch = "agentflow/issue-99-ghost"
	if err := ContinueSOPCheckout(ctx, work, ghostBranch); err != nil {
		t.Fatal(err)
	}
	runGitTestCmd(t, work, "push", "-u", "origin", ghostBranch)
	if err := os.WriteFile(filepath.Join(work, "draft.txt"), []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Local cleanup switches back to main, preserves uncommitted draft.txt, and deletes ghostBranch.
	deletedLocal, err := CleanupLocalSOPBranch(ctx, work, ghostBranch, "main")
	if err != nil {
		t.Fatalf("CleanupLocalSOPBranch failed: %v", err)
	}
	if !deletedLocal {
		t.Fatal("expected local ghost branch to be deleted")
	}
	if head := runGitTestCmd(t, work, "symbolic-ref", "--short", "HEAD"); head != "main" {
		t.Fatalf("HEAD=%q, want main", head)
	}
	if branches := runGitTestCmd(t, work, "branch", "--list", ghostBranch); branches != "" {
		t.Fatalf("ghost branch still exists locally: %q", branches)
	}
	if raw, err := os.ReadFile(filepath.Join(work, "draft.txt")); err != nil || string(raw) != "user edit\n" {
		t.Fatalf("expected uncommitted user edit to survive cleanup, err=%v raw=%q", err, string(raw))
	}

	// Remote cleanup deletes refs/heads/agentflow/issue-99-ghost and is idempotent.
	deletedRemote, err := DeleteRemoteWorkBranch(ctx, remote, ghostBranch)
	if err != nil {
		t.Fatalf("DeleteRemoteWorkBranch failed: %v", err)
	}
	if !deletedRemote {
		t.Fatal("expected remote ghost branch to be deleted")
	}
	deletedAgain, err := DeleteRemoteWorkBranch(ctx, remote, ghostBranch)
	if err != nil {
		t.Fatalf("second DeleteRemoteWorkBranch failed: %v", err)
	}
	if deletedAgain {
		t.Fatal("expected second DeleteRemoteWorkBranch to be a no-op")
	}
}
