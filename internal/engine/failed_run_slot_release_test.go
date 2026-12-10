package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// failedSlotFixture stores a failed top-level LOOP that still holds its
// admission slot, and ages the stored row so the idle grace has passed, as it
// has for a run nobody looked at for an hour.
func failedSlotFixture(t *testing.T, st *repo.Store, run domain.Run, failedAt time.Time) domain.Run {
	t.Helper()
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	// PutRun stamps updated_at itself.
	if err := st.DB.Exec("UPDATE runs SET updated_at = ? WHERE id = ?", failedAt, run.ID).Error; err != nil {
		t.Fatal(err)
	}
	stored, ok := st.RunState(run.ID)
	if !ok {
		t.Fatalf("run %s missing", run.ID)
	}
	return stored
}

func assertSlotReleased(t *testing.T, st *repo.Store, id string) {
	t.Helper()
	run, ok := st.RunState(id)
	if !ok {
		t.Fatalf("run %s missing", id)
	}
	if run.AdmissionState != "released" || run.WorkspaceCleanedAt.IsZero() {
		t.Fatalf("%s still holds its slot: admission=%q workspaceCleaned=%v", id, run.AdmissionState, !run.WorkspaceCleanedAt.IsZero())
	}
}

// A failed top-level LOOP that failed before its first checkpoint keeps no
// workspace on disk. Batched runs settle inside the sweep window without a
// checkpoint row, so the idle sweep never lists them, and they used to hold
// their admission slot with no workspace to reclaim: once enough failed, every
// later run stayed queued until someone manually retried and succeeded.
func TestFailedRunReleasesSlotWithoutWorkspace(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("slot-release", "slot-release-host", time.Minute, true)

	now := time.Now().UTC()
	failedAt := now.Add(-2 * time.Hour)
	stored := failedSlotFixture(t, st, domain.Run{ID: "slot-nocheckpoint", Status: "failed", AdmissionState: "held", WorkflowID: "wf-1"}, failedAt)

	e.cleanupWorkspace(stored, now)
	assertSlotReleased(t, st, stored.ID)

	// The slot-release path only covers failed runs; a waiting LOOP keeps its
	// slot until it is continued.
	if admissionHoldBlocksQueue(domain.Run{ID: "slot-waiting", Status: "waiting", WorkflowID: "wf-4"}) {
		t.Fatal("a waiting run must not be released by the failed-run slot path")
	}
	waiting := failedSlotFixture(t, st, domain.Run{ID: "slot-waiting", Status: "waiting", AdmissionState: "held", WorkflowID: "wf-4"}, now)
	e.cleanupWorkspace(waiting, now)
	if got, _ := st.RunState(waiting.ID); got.AdmissionState == "released" {
		t.Fatal("a waiting run released its slot without continuing or cancelling")
	}
}

// A preview hold (workspace_cleanup_not_before) postpones archiving and the
// slot release together. Releasing the slot while the hold runs used to mark
// the workspace cleaned without a saved checkpoint, so retry answered "run
// workspace has been cleaned or scheduled for cleanup" and the failed run
// could never be retried until the preview ended.
func TestHeldFailedRunKeepsSlotAndRetryable(t *testing.T) {
	e, st := newRecoveryEngine(t)
	ec := domain.TelemetryContext{ProjectID: "held", ExecutionMode: domain.ExecutionModeCloud}
	run := stoppedSOPForReclaim(t, st, ec, "failed", false)
	root := e.RunWorkspace(run.ID)
	writeSOPIdleFile(t, root)
	now := time.Now().UTC()
	hold := now.Add(15 * time.Minute)
	if err := e.repo.SetRunWorkspaceCleanupHold(run.ID, hold); err != nil {
		t.Fatal(err)
	}

	e.reconcileTerminalWorkspaceCleanup()
	e.cleanupWorkspace(run, now)
	got, _ := st.RunState(run.ID)
	if !got.WorkspaceCleanedAt.IsZero() || got.AdmissionState == "released" {
		t.Fatalf("hold released the slot: cleaned=%v admission=%q", !got.WorkspaceCleanedAt.IsZero(), got.AdmissionState)
	}
	if !got.WorkspaceCleanupNotBefore.Equal(hold) {
		t.Fatalf("cleanup cleared the preview hold: notBefore=%v", got.WorkspaceCleanupNotBefore)
	}
	if body, err := os.ReadFile(filepath.Join(root, "kept.txt")); err != nil || string(body) != sopIdleFile {
		t.Fatalf("held cleanup changed the workspace: %q, %v", body, err)
	}
	if err := e.Retry(run.ID, "", "", ""); err != nil {
		t.Fatalf("retry during the preview hold: %v", err)
	}
}

// Once the hold expires the ordinary idle sweep reclaims the workspace and
// hands the slot back with a saved checkpoint, so a later restore still works.
func TestHeldFailedRunReclaimedAfterHoldExpires(t *testing.T) {
	e, st := newRecoveryEngine(t)
	ec := domain.TelemetryContext{ProjectID: "held", ExecutionMode: domain.ExecutionModeCloud}
	run := stoppedSOPForReclaim(t, st, ec, "failed", false)
	writeSOPIdleFile(t, e.RunWorkspace(run.ID))
	now := time.Now().UTC()
	run = setSOPIdleTime(t, st, run, now.Add(-2*time.Hour))
	hold := now.Add(15 * time.Minute)
	if err := e.repo.SetRunWorkspaceCleanupHold(run.ID, hold); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range st.IdleReclaimableSOPRuns(now.Add(-ConversationWorkspaceIdleTimeout())) {
		if candidate.ID == run.ID {
			t.Fatal("a live hold must keep the run out of the idle sweep")
		}
	}

	later := hold.Add(time.Minute)
	run, _ = st.RunState(run.ID)
	e.cleanupWorkspace(run, later)
	assertSOPReclaimed(t, st, run.ID)
	for _, candidate := range st.IdleReclaimableSOPRuns(later.Add(-ConversationWorkspaceIdleTimeout())) {
		if candidate.ID == run.ID {
			t.Fatal("a reclaimed run must leave the idle sweep")
		}
	}
}
