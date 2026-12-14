package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

// A failed run left on a Runner is reclaimed only with the cleanup lease the
// platform reserved after saving the snapshot, and the whole run directory
// goes away so a retry no longer looks like a checkout on another instance.
func TestRunnerWorkspaceReclaimRemovesRunDirectoryWithLease(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "runs", "run-failed")
	if err := os.MkdirAll(filepath.Join(workspace, "numkit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "numkit", "index.js"), []byte("module.exports = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}, runSandboxes: map[string]*runSandbox{}}
	request := domain.RunnerWorkspaceRequest{
		RunID:     "run-failed",
		RunStatus: "failed",
		Operation: domain.RunnerWorkspaceOperationReclaim,
	}

	reserved := d.readRunnerWorkspace(context.Background(), request)
	if reserved.Status != 409 {
		t.Fatalf("reclaim without a lease answered %d %q", reserved.Status, reserved.Error)
	}
	if _, err := os.Stat(workspace); err != nil {
		t.Fatalf("workspace removed without a cleanup lease: %v", err)
	}

	request.CheckpointLease = "lease-token"
	response := d.readRunnerWorkspace(context.Background(), request)
	if response.Error != "" || response.Status != 200 {
		t.Fatalf("reclaim answered %d %q", response.Status, response.Error)
	}
	if _, err := os.Lstat(filepath.Join(root, "runs", "run-failed")); !os.IsNotExist(err) {
		t.Fatalf("run directory kept after reclaim: %v", err)
	}
}

func TestRunnerWorkspaceReclaimRejectsUnsafeOwner(t *testing.T) {
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, runSandboxes: map[string]*runSandbox{}}
	response := d.readRunnerWorkspace(context.Background(), domain.RunnerWorkspaceRequest{
		RunID:           "../escape",
		WorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
		Operation:       domain.RunnerWorkspaceOperationReclaim,
		CheckpointLease: "lease-token",
	})
	if response.Status == 200 || response.Error == "" {
		t.Fatalf("unsafe owner was reclaimed: %d %q", response.Status, response.Error)
	}
}
