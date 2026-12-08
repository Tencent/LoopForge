package engine

import (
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
// checkpoint row, so the idle sweep never lists them; a not-before hold (set
// while a preview is pending) keeps the slot past the idle sweep the same way.
// Each of them used to hold its admission slot with no workspace to reclaim:
// once enough failed, every later run stayed queued until someone manually
// retried and succeeded.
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
	// The hold runs past the moment the sweep looks at the run, so the run is
	// only reachable through the released-row sweep it is listed in.
	hold := time.Now().UTC().Add(2 * time.Hour)
	cases := []struct {
		name string
		run  domain.Run
	}{
		{
			name: "failed before its first checkpoint",
			run:  domain.Run{ID: "slot-nocheckpoint", Status: "failed", AdmissionState: "held", WorkflowID: "wf-1", WorkspaceCleanupNotBefore: hold},
		},
		{
			name: "cleanup deferred by a not-before hold",
			run:  domain.Run{ID: "slot-held", Status: "failed", AdmissionState: "held", WorkflowID: "wf-2", WorkspaceCleanupNotBefore: hold},
		},
	}
	var failed []string
	for _, tc := range cases {
		failed = append(failed, failedSlotFixture(t, st, tc.run, failedAt).ID)
	}
	now = time.Now().UTC()

	for _, id := range st.IdleReclaimableSOPRuns(now) {
		if id.ID == "slot-held" {
			t.Fatalf("a hold should keep %s out of the idle sweep", id.ID)
		}
	}
	for _, id := range failed {
		run, _ := st.RunState(id)
		e.cleanupWorkspace(run, now)
	}
	for _, id := range failed {
		assertSlotReleased(t, st, id)
	}

	// The slot-release path only covers failed runs; a waiting LOOP either keeps
	// its slot until it is continued, or its workspace stays under a preview
	// hold that the idle sweep respects.
	if admissionHoldBlocksQueue(domain.Run{ID: "slot-waiting", Status: "waiting", WorkflowID: "wf-4"}) {
		t.Fatal("a waiting run must not be released by the failed-run slot path")
	}
	waiting := failedSlotFixture(t, st, domain.Run{ID: "slot-waiting", Status: "waiting", AdmissionState: "held", WorkflowID: "wf-4", WorkspaceCleanupNotBefore: now.Add(time.Hour)}, now)
	e.cleanupWorkspace(waiting, now)
	if got, _ := st.RunState(waiting.ID); got.AdmissionState == "released" {
		t.Fatal("a waiting run released its slot without continuing or cancelling")
	}
	// The hold only postpones the preview; releasing the slot must not drop it
	// (the preview still needs the archived workspace).
	held, _ := st.RunState("slot-held")
	if !held.WorkspaceCleanupNotBefore.Equal(hold) {
		t.Fatalf("released slot cleared the preview hold: notBefore=%v", held.WorkspaceCleanupNotBefore)
	}
}

// The idle sweep lists only runs whose hold already expired, so it can never
// hand the slot back while a preview still owns the files. The periodic sweep
// therefore has to list a held failed LOOP by its hold itself, or nothing
// releases it before the preview ends.
func TestTerminalSweepListsHeldFailedRun(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("slot-release", "slot-release-host", time.Minute, true)

	now := time.Now().UTC()
	hold := now.Add(10 * time.Minute)
	failedAt := now.Add(-2 * time.Hour)
	stored := failedSlotFixture(t, st, domain.Run{ID: "sweep-held", Status: "failed", AdmissionState: "held", WorkflowID: "wf-sweep"}, failedAt)
	if err := e.repo.SetRunWorkspaceCleanupHold(stored.ID, hold); err != nil {
		t.Fatal(err)
	}
	if !containsRun(st.HeldSlotReleaseRuns(), stored.ID) {
		t.Fatal("the sweep cannot see a held failed run")
	}
	for _, run := range st.IdleReclaimableSOPRuns(now) {
		if run.ID == stored.ID {
			t.Fatal("a hold must keep the run out of the idle sweep")
		}
	}
}

// A slot handed back under a hold must not become a reclaim of the workspace:
// the preview still owns those files. While the hold runs and after it expires,
// the files stay and only the slot is gone, so a continue or retry can still
// restore them.
func TestHeldFailedRunKeepsWorkspaceWhenSlotReleased(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("slot-release", "slot-release-host", time.Minute, true)

	now := time.Now().UTC()
	hold := now.Add(10 * time.Minute)
	failedAt := now.Add(-2 * time.Hour)
	// Both flavours of hold entry: a plain failed LOOP without a checkpoint row,
	// and the released metadata row a preview puts under a hold.
	cases := []struct {
		id         string
		checkpoint bool
	}{
		{id: "slot-keep-plain"},
		{id: "slot-keep-released", checkpoint: true},
	}
	for i, tc := range cases {
		// The hold was set while the preview was pending; PutRun only stamps
		// updated_at, so set it through the same write the preview uses.
		stored := failedSlotFixture(t, st, domain.Run{ID: tc.id, Status: "failed", AdmissionState: "held", WorkflowID: "wf-" + tc.id}, failedAt)
		if err := e.repo.SetRunWorkspaceCleanupHold(stored.ID, hold); err != nil {
			t.Fatalf("hold %d: %v", i, err)
		}
		stored, _ = st.RunState(stored.ID)
		if tc.checkpoint {
			releasedAt := hold.Add(-time.Hour)
			row := repo.WorkspaceCheckpoint{RunID: stored.ID, LastUsedAt: failedAt, ReleasedAt: &releasedAt, Error: "runner offline", SaveFailures: 1}
			row.SaveRetryAt = &hold
			if err := st.DB.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, tc := range cases {
		run, _ := st.RunState(tc.id)
		e.cleanupWorkspace(run, now)
		assertSlotReleased(t, st, tc.id)
		if run, _ := st.RunState(tc.id); !run.WorkspaceCleanupNotBefore.Equal(hold) {
			t.Fatalf("%s: slot release dropped the preview hold: notBefore=%v", tc.id, run.WorkspaceCleanupNotBefore)
		}
	}

	// Sweeping again while the hold runs must not reclaim the files.
	for _, tc := range cases {
		run, _ := st.RunState(tc.id)
		e.cleanupWorkspace(run, now.Add(time.Minute))
		if run, _ := st.RunState(tc.id); !run.WorkspaceCleanupNotBefore.Equal(hold) || run.AdmissionState != "released" {
			t.Fatalf("%s: a second pass changed the held run: notBefore=%v admission=%q", tc.id, run.WorkspaceCleanupNotBefore, run.AdmissionState)
		}
	}

	// After the hold expires the files are still there and the slot stays back:
	// the workspace is reclaimed, and the run does not re-hold its slot.
	later := hold.Add(time.Minute)
	for _, tc := range cases {
		run, _ := st.RunState(tc.id)
		e.cleanupWorkspace(run, later)
		run, _ = st.RunState(tc.id)
		if run.AdmissionState != "released" {
			t.Fatalf("%s: expired hold re-held the slot: admission=%q", tc.id, run.AdmissionState)
		}
		if run.WorkspaceCleanedAt.IsZero() {
			t.Fatalf("%s: expired hold left the workspace unreclaimed: cleaned=%v", tc.id, run.WorkspaceCleanedAt)
		}
	}
}

func containsRun(runs []domain.Run, id string) bool {
	for _, run := range runs {
		if run.ID == id {
			return true
		}
	}
	return false
}
