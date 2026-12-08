package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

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
	cases := []struct {
		name string
		run  domain.Run
	}{
		{
			name: "failed before its first checkpoint",
			run:  domain.Run{ID: "slot-nocheckpoint", Status: "failed", WorkflowID: "wf-1", UpdatedAt: now},
		},
		{
			name: "cleanup deferred by a not-before hold",
			run:  domain.Run{ID: "slot-held", Status: "failed", WorkflowID: "wf-2", UpdatedAt: now.Add(-2 * time.Hour), WorkspaceCleanupNotBefore: now.Add(time.Hour)},
		},
	}
	var failed []string
	var tcHold time.Time
	for _, tc := range cases {
		// PutRun stamps updated_at itself; age the stored row so the idle grace
		// has passed, as it has for a run nobody looked at for an hour.
		if err := st.PutRun(tc.run); err != nil {
			t.Fatal(err)
		}
		stored, _ := st.RunState(tc.run.ID)
		if tc.run.ID == "slot-held" {
			tcHold = tc.run.WorkspaceCleanupNotBefore
		}
		if err := st.DB.Exec("UPDATE runs SET updated_at = ? WHERE id = ?", tc.run.UpdatedAt, stored.ID).Error; err != nil {
			t.Fatal(err)
		}
		failed = append(failed, stored.ID)
	}
	// Bring the clock to where the idle sweep starts listing them: an hour
	// after they failed, which is why their slots must not outlive it.
	now = now.Add(ConversationWorkspaceIdleTimeout() + time.Minute)

	if got := st.IdleReclaimableSOPRuns(now.Add(-ConversationWorkspaceIdleTimeout())); len(got) == 0 {
		t.Fatal("fixtures should be eligible for the idle sweep")
	}
	for _, id := range failed {
		run, _ := st.RunState(id)
		e.cleanupWorkspace(run, now)
	}
	for _, id := range failed {
		run, ok := st.RunState(id)
		if !ok {
			t.Fatalf("run %s missing", id)
		}
		if run.AdmissionState != "released" {
			t.Fatalf("%s still holds its slot: admission=%q workspaceCleaned=%v", id, run.AdmissionState, !run.WorkspaceCleanedAt.IsZero())
		}
	}

	// The slot-release path only covers failed runs; a waiting LOOP either keeps
	// its slot until it is continued, or its workspace stays under a preview
	// hold that the idle sweep respects.
	if admissionHoldBlocksQueue(domain.Run{ID: "slot-waiting", Status: "waiting", WorkflowID: "wf-4"}) {
		t.Fatal("a waiting run must not be released by the failed-run slot path")
	}
	waiting := domain.Run{ID: "slot-waiting", Status: "waiting", WorkflowID: "wf-4", UpdatedAt: now, WorkspaceCleanupNotBefore: now.Add(time.Hour)}
	if err := st.PutRun(waiting); err != nil {
		t.Fatal(err)
	}
	got, _ := st.RunState(waiting.ID)
	e.cleanupWorkspace(got, now)
	if got, _ = st.RunState(waiting.ID); got.AdmissionState == "released" {
		t.Fatal("a waiting run released its slot without continuing or cancelling")
	}
	// The hold only postpones the preview; releasing the slot must not drop it
	// (the preview still needs the archived workspace).
	held, _ := st.RunState("slot-held")
	if !held.WorkspaceCleanupNotBefore.Equal(tcHold) {
		t.Fatalf("released slot cleared the preview hold: notBefore=%v", held.WorkspaceCleanupNotBefore)
	}
}
