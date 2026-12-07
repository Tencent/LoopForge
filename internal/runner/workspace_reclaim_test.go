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

// The reclaim request the platform sends for a foreign bind carries only the
// run id and the lease; both layouts must resolve to the run's own directory,
// remove it whole, and leave sibling runs alone.
func TestRunnerWorkspaceReclaimResolvesBothLayouts(t *testing.T) {
	base := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: base}, runSandboxes: map[string]*runSandbox{}}
	for _, layout := range []string{"", domain.RunnerWorkspaceLayoutShared} {
		runID := "run-layout-" + layout
		dir := filepath.Join(base, "runs", runID)
		if layout != "" {
			dir = filepath.Join(dir, "workspace")
		}
		if err := os.MkdirAll(filepath.Join(dir, "repo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "repo", "f.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		sibling := filepath.Join(base, "runs", runID+"-keep")
		if err := os.MkdirAll(filepath.Join(sibling, "repo"), 0o755); err != nil {
			t.Fatal(err)
		}
		request := domain.RunnerWorkspaceRequest{RunID: runID, WorkspaceLayout: layout, RunStatus: "failed", Operation: domain.RunnerWorkspaceOperationReclaim, CheckpointLease: "lease"}
		response := d.readRunnerWorkspace(context.Background(), request)
		if response.Status != 200 || response.Error != "" {
			t.Fatalf("layout %q: reclaim answered %d %q", layout, response.Status, response.Error)
		}
		if _, err := os.Lstat(filepath.Join(base, "runs", runID)); !os.IsNotExist(err) {
			t.Fatalf("layout %q: run directory kept: %v", layout, err)
		}
		if _, err := os.Stat(sibling); err != nil {
			t.Fatalf("layout %q: sibling run directory touched: %v", layout, err)
		}
	}
}
