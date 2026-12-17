package gitwork

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
