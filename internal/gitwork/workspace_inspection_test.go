package gitwork

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestOfflineWorkspaceGitOverridesFSMonitor(t *testing.T) {
	dir := t.TempDir()
	cvSRunGit(t, "init", "-q", dir)
	cvSRunGit(t, "-C", dir, "config", "core.fsmonitor", "true")
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "unused.git"))
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.fsmonitor")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")

	out, err := RunOfflineWorkspaceGit(t.Context(), dir, "config", "--get", "core.fsmonitor")
	if err != nil || string(out) != "\n" {
		t.Fatalf("offline Git fsmonitor setting = %q, err = %v", out, err)
	}
}

func TestWorkspaceInspectionSupportsLinkedCheckout(t *testing.T) {
	_, mainCheckout := workBranchFixture(t)
	root := filepath.Dir(mainCheckout)
	linked := filepath.Join(root, "linked-inspection")
	workBranchGit(t, mainCheckout, "worktree", "add", "-q", "-b", "linked-inspection", linked, "origin/main")
	ctx := WithWorkspaceCheckoutRoot(t.Context(), root)
	if err := RecordBaselineContext(ctx, linked, "main"); err != nil {
		t.Fatal(err)
	}
	if WorkspaceHasRepoWork(ctx, linked) {
		t.Fatal("clean linked checkout has workspace changes")
	}
	if err := os.WriteFile(filepath.Join(linked, "notes.txt"), []byte("notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !WorkspaceHasRepoWork(ctx, linked) {
		t.Fatal("workspace inspection missed the untracked file")
	}
	inventory, err := PatchInventoryContext(ctx, linked)
	if err != nil || !strings.Contains(string(inventory), "notes.txt") {
		t.Fatalf("linked checkout inventory = %q, err = %v", inventory, err)
	}
}

func TestWorkspaceInspectionRejectsMetadataOutsideRun(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	cvSRunGit(t, "init", "-q", other)
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: "+filepath.Join(other, ".git")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RunOfflineWorkspaceGit(t.Context(), root, "status", "--porcelain"); err == nil {
		t.Fatal("workspace inspection accepted Git metadata outside its root")
	}
}

func watchHistoryCommands(t *testing.T) func() {
	t.Helper()
	if os.PathSeparator != '/' {
		t.Skip("requires a POSIX executable wrapper")
	}
	bin := t.TempDir()
	// Observe the commands even if a failed lookup would silently fall back
	// to the recorded SHA and produce the same inventory.
	const wrapper = `#!/bin/sh
for arg do
  case "$arg" in
    for-each-ref|merge-base|rev-list) echo "$arg" >> "${0%/*}/scan" ;;
  esac
done
PATH="${PATH#*:}"
exec git "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return func() {
		t.Helper()
		if scan, err := os.ReadFile(filepath.Join(bin, "scan")); !os.IsNotExist(err) {
			t.Fatalf("unexpected history queries: %s (err=%v)", scan, err)
		}
	}
}

func TestPatchInventoryDoesNotScanRemoteRefs(t *testing.T) {
	_, dir := workBranchFixture(t)
	if err := RecordBaseline(dir, "main"); err != nil {
		t.Fatal(err)
	}
	checkHistory := watchHistoryCommands(t)
	check := func(names ...string) {
		t.Helper()
		inventory, err := PatchInventoryForRepository(context.Background(), dir, domain.RepositoryContext{BaseBranch: "main", WorkBranch: "work"})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			if !strings.Contains(string(inventory), name) {
				t.Fatalf("missing %s in %q", name, inventory)
			}
		}
		checkHistory()
	}
	if err := os.WriteFile(filepath.Join(dir, "first.txt"), []byte("first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check("first.txt")
	workBranchGit(t, dir, "add", "first.txt")
	workBranchGit(t, dir, "commit", "-qm", "first")
	// A remote tracking ref pointing at our first commit must not hide it.
	workBranchGit(t, dir, "update-ref", "refs/remotes/origin/other", "HEAD")
	workBranchGit(t, dir, "commit", "--allow-empty", "-qm", "second")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	check("first.txt", "README.md")
}

func TestDeliveredHeadDoesNotWalkRemoteHistory(t *testing.T) {
	_, dir := workBranchFixture(t)
	checkHistory := watchHistoryCommands(t)
	for _, detached := range []bool{false, true} {
		if detached {
			workBranchGit(t, dir, "checkout", "--detach", "-q", "origin/main")
		}
		if got, err := DetectUndeliveredWork(dir); err != nil || !got.Empty() {
			t.Fatalf("delivered checkout: %+v, %v", got, err)
		}
		checkHistory()
	}
}

func TestLocalUpstreamIsNotDelivery(t *testing.T) {
	_, dir := workBranchFixture(t)
	workBranchGit(t, dir, "commit", "--allow-empty", "-qm", "local only")
	workBranchGit(t, dir, "branch", "local-copy")
	workBranchGit(t, dir, "branch", "--set-upstream-to=local-copy")
	got, err := DetectUndeliveredWork(dir)
	if err != nil || got.UnpushedCommits != 1 || got.BaseRef != "origin/main" {
		t.Fatalf("local upstream masked an unpushed commit: %+v, %v", got, err)
	}
}
