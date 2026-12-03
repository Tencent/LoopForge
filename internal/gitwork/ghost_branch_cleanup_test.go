package gitwork

import (
	"context"
	"errors"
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

	// The checkout's own push is the platform's record of the branch head;
	// it must be read before the local cleanup removes the branch.
	pushed, err := PlatformPushedWorkBranchHead(ctx, work, remote, ghostBranch)
	if err != nil {
		t.Fatalf("PlatformPushedWorkBranchHead: %v", err)
	}
	if want := runGitTestCmd(t, work, "rev-parse", ghostBranch); pushed != want {
		t.Fatalf("pushed head=%q, want %q", pushed, want)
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
	deletedRemote, err := DeleteRemoteWorkBranch(ctx, remote, ghostBranch, pushed)
	if err != nil {
		t.Fatalf("DeleteRemoteWorkBranch failed: %v", err)
	}
	if !deletedRemote {
		t.Fatal("expected remote ghost branch to be deleted")
	}
	// A missing remote branch is a no-op, not a kept branch.
	deletedAgain, err := DeleteRemoteWorkBranch(ctx, remote, ghostBranch, pushed)
	if err != nil {
		t.Fatalf("second DeleteRemoteWorkBranch failed: %v", err)
	}
	if deletedAgain {
		t.Fatal("expected second DeleteRemoteWorkBranch to be a no-op")
	}
}

// pushedWorkBranch returns a bare remote whose branch holds the commit a
// platform checkout pushed, plus a second clone standing in for a person.
func pushedWorkBranch(t *testing.T, branch string) (remote, work, other, pushed string) {
	t.Helper()
	tmp := t.TempDir()
	remote, work, other = filepath.Join(tmp, "remote.git"), filepath.Join(tmp, "work"), filepath.Join(tmp, "other")
	runGitTestCmd(t, tmp, "init", "--bare", "-b", "main", remote)
	runGitTestCmd(t, tmp, "init", "-b", "main", work)
	runGitTestCmd(t, work, "remote", "add", "origin", remote)
	runGitTestCmd(t, work, "commit", "--allow-empty", "-m", "init")
	runGitTestCmd(t, work, "push", "origin", "main")
	runGitTestCmd(t, work, "checkout", "-b", branch)
	runGitTestCmd(t, work, "commit", "--allow-empty", "-m", "platform")
	runGitTestCmd(t, work, "push", "-u", "origin", branch)
	runGitTestCmd(t, tmp, "clone", "-b", branch, remote, other)
	pushed, err := PlatformPushedWorkBranchHead(context.Background(), work, remote, branch)
	if err != nil {
		t.Fatalf("PlatformPushedWorkBranchHead: %v", err)
	}
	return remote, work, other, pushed
}

func remoteBranchHead(t *testing.T, remote, branch string) string {
	t.Helper()
	return runGitTestCmd(t, remote, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
}

func TestDeleteRemoteWorkBranchKeepsBranchNotProvablyPlatforms(t *testing.T) {
	ctx := context.Background()
	const branch = "agentflow/issue-7-kept"

	t.Run("someone pushed after the platform", func(t *testing.T) {
		remote, _, other, pushed := pushedWorkBranch(t, branch)
		runGitTestCmd(t, other, "commit", "--allow-empty", "-m", "human")
		runGitTestCmd(t, other, "push", "origin", branch)
		human := runGitTestCmd(t, other, "rev-parse", "HEAD")
		deleted, err := DeleteRemoteWorkBranch(ctx, remote, branch, pushed)
		if deleted || !errors.Is(err, ErrRemoteWorkBranchKept) || !strings.Contains(err.Error(), human) || !strings.Contains(err.Error(), pushed) {
			t.Fatalf("deleted=%v err=%v, want kept naming %s and %s", deleted, err, human, pushed)
		}
		if got := remoteBranchHead(t, remote, branch); got != human {
			t.Fatalf("remote head=%q, want %q", got, human)
		}
	})

	t.Run("no record of the platform's push", func(t *testing.T) {
		remote, _, _, pushed := pushedWorkBranch(t, branch)
		deleted, err := DeleteRemoteWorkBranch(ctx, remote, branch, "")
		if deleted || !errors.Is(err, ErrRemoteWorkBranchKept) {
			t.Fatalf("deleted=%v err=%v, want kept", deleted, err)
		}
		if got := remoteBranchHead(t, remote, branch); got != pushed {
			t.Fatalf("remote head=%q, want %q", got, pushed)
		}
	})

	t.Run("remote moves between the check and the delete", func(t *testing.T) {
		remote, _, other, pushed := pushedWorkBranch(t, branch)
		runGitTestCmd(t, other, "commit", "--allow-empty", "-m", "racing human")
		human := runGitTestCmd(t, other, "rev-parse", "HEAD")
		afterRemoteHeadCheck = func() { runGitTestCmd(t, other, "push", "origin", branch) }
		defer func() { afterRemoteHeadCheck = func() {} }()
		deleted, err := DeleteRemoteWorkBranch(ctx, remote, branch, pushed)
		if deleted || !errors.Is(err, ErrRemoteWorkBranchKept) {
			t.Fatalf("deleted=%v err=%v, want kept", deleted, err)
		}
		if got := remoteBranchHead(t, remote, branch); got != human {
			t.Fatalf("remote head=%q, want %q", got, human)
		}
	})

	t.Run("a fetched head is not the platform's push", func(t *testing.T) {
		remote, work, other, _ := pushedWorkBranch(t, branch)
		runGitTestCmd(t, other, "commit", "--allow-empty", "-m", "human")
		runGitTestCmd(t, other, "push", "origin", branch)
		runGitTestCmd(t, work, "fetch", "origin")
		if sha, err := PlatformPushedWorkBranchHead(ctx, work, remote, branch); err == nil {
			t.Fatalf("fetched head %s accepted as the platform's push", sha)
		}
	})
}
