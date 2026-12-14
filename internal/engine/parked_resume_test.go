package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// parkedSOPFixture parks a stopped LOOP the way the idle sweep does: its
// snapshot is saved, the cleanup is claimed and the checkout is gone while the
// run still waits for a human to pass or retry it in place.
func parkedSOPFixture(t *testing.T, id string, status string) (*Engine, *repo.Store, domain.Run, string) {
	t.Helper()
	e, s := newRecoveryEngine(t)
	run := stoppedSOPForReclaim(t, s, domain.TelemetryContext{ProjectID: "parked"}, status, false)
	root := e.RunWorkspace(id)
	writeSOPIdleFile(t, root)
	run = setSOPIdleTime(t, s, run, time.Now().UTC().Add(-ConversationWorkspaceIdleTTL))
	e.reconcileTerminalWorkspaceCleanup()
	run, _ = s.RunState(id)
	if run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("fixture did not park the checkout")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("fixture left the checkout on disk: %v", err)
	}
	return e, s, run, root
}

// A decision on a LOOP whose checkout the sweep already parked must reopen it
// from the saved snapshot. The resume takes the cleanup lease itself and
// restores under that lease; asking for a second one is refused, and the only
// trace was a log line while the next node bound an empty directory.
func TestRetryOnParkedCheckoutReopensIt(t *testing.T) {
	e, s, run, root := parkedSOPFixture(t, "idle-sop", "failed")
	if err := e.RestoreConversationWorkspaceIfNeeded(t.Context(), run.ID); err != nil {
		t.Fatalf("resume parked checkout: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(root, "kept.txt"))
	if err != nil || string(body) != sopIdleFile {
		t.Fatalf("parked checkout not restored: %q, %v", body, err)
	}
	if meta, _ := s.WorkspaceCheckpoint(run.ID); meta.LeaseToken != "" {
		t.Fatalf("reopened checkout kept a lease: %q", meta.LeaseToken)
	}
	if _, err := e.BeginConversationWorkspaceUse(run.ID); err != nil {
		t.Fatalf("foreground use after resume: %v", err)
	}
}

// A failed LOOP on the platform's own machine records no workspace_host; its
// checkout is still this instance's own, not a remote worker's. Treating it
// as foreign sent every save to a control URL that does not exist, so the idle
// sweep never got the snapshot it waits for and the parked checkout kept its
// lease until it expired.
func TestFailedLocalRunIsNotAForeignWorkspaceBind(t *testing.T) {
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("local-instance", "local-host", time.Minute, true)
	run := stoppedSOPForReclaim(t, s, domain.TelemetryContext{ProjectID: "local"}, "failed", false)
	// The platform binds a run to the root it ran in and leaves workspace_host
	// empty when that is its own machine. PutRun never rewrites bindings, so
	// the column is written the way production writes it.
	if err := s.DB.Table("runs").Where("id = ?", run.ID).UpdateColumns(map[string]any{"workspace_host": "", "workspace_root": e.sandboxes.Root()}).Error; err != nil {
		t.Fatal(err)
	}
	root := e.RunWorkspace(run.ID)
	writeSOPIdleFile(t, root)
	run, _ = s.RunWithNodes(run.ID)
	if run.WorkspaceRoot != e.sandboxes.Root() || run.WorkspaceHost != "" {
		t.Fatalf("fixture did not record the local checkout: host=%q root=%q", run.WorkspaceHost, run.WorkspaceRoot)
	}
	if e.foreignWorkspaceBind(run) {
		t.Fatalf("local checkout %q on host %q treated as foreign", run.WorkspaceRoot, run.WorkspaceHost)
	}
	run = setSOPIdleTime(t, s, run, time.Now().UTC().Add(-ConversationWorkspaceIdleTTL))
	e.reconcileTerminalWorkspaceCleanup()
	run, _ = s.RunState(run.ID)
	if run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("idle failed run never parked")
	}
	if meta, _ := s.WorkspaceCheckpoint(run.ID); meta.SavedAt == nil || meta.Error != "" || meta.LeaseToken != "" {
		t.Fatalf("parked snapshot: saved=%v error=%q lease=%q", meta.SavedAt != nil, meta.Error, meta.LeaseToken)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("checkout of %s still on disk: %v", run.ID, err)
	}
}
