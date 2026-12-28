package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestWorkspaceRepoDirRejectsTraversalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "repo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if dir, ok := workspaceRepoDir(root, "repo"); !ok || dir != filepath.Join(root, "repo") {
		t.Fatalf("valid dir = %q, %v", dir, ok)
	}
	if dir, ok := workspaceRepoDir(root, ""); !ok || dir != root {
		t.Fatalf("root dir = %q, %v", dir, ok)
	}
	for _, sub := range []string{"..", "../outside", "repo/../../outside", "/etc", "escape", "repo/../escape"} {
		if dir, ok := workspaceRepoDir(root, sub); ok {
			t.Fatalf("workspaceRepoDir(%q) accepted %q", sub, dir)
		}
	}
}

func TestCancelledRunCleanupSkipsTraversalWorkspaceDir(t *testing.T) {
	manager := runtime.NewManager(t.TempDir())
	ownerRoot := manager.RunWorkspace("cleanup-owner")
	if err := os.MkdirAll(ownerRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(ownerRoot), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", outside}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("-c", "user.name=Test", "-c", "user.email=test@example.test", "commit", "-q", "--allow-empty", "-m", "baseline")
	git("checkout", "-q", "-b", "feature/loop-cleanup")

	e := New(nil, manager)
	run := domain.Run{
		ID:               "cancelled-child",
		Status:           "cancelled",
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf"},
		ExecutionContext: domain.TelemetryContext{WorkspaceRunID: "cleanup-owner"},
		Repositories:     []domain.RepositoryContext{{RepositoryID: "repo", Name: "repo", WorkspaceDir: "../outside", WorkBranch: "feature/loop-cleanup", BaseBranch: "main", CreateNewWorkBranch: true}},
	}
	e.cleanupCancelledRunBranches(run)
	if out, err := exec.Command("git", "-C", outside, "show-ref", "--verify", "refs/heads/feature/loop-cleanup").CombinedOutput(); err != nil {
		t.Fatalf("branch outside workspace was deleted: %v: %s", err, out)
	}
}
