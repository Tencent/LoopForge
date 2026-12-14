package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func idleFailedSOPRun(id string, updatedAt time.Time) domain.Run {
	wf := domain.WorkflowDefinition{ID: "wf-idle-failed", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "script", ScriptLanguage: "shell", Script: "exit 1"}}}
	return domain.Run{
		ID: id, Status: "failed", AdmissionState: "held", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		CreatedAt: updatedAt, UpdatedAt: updatedAt,
		Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed", Attempt: 1}},
	}
}

// A freshly failed run stays retryable: the sweep neither lists it for
// immediate cleanup nor lets an immediate claim take its checkout away, while
// a run idle past the SOP grace is listed and claimable so its slot frees.
func TestFailedRunCleanupWaitsForIdleGrace(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	now := time.Now().UTC()
	fresh := idleFailedSOPRun("failed-fresh", now.Add(-10*time.Minute))
	stale := idleFailedSOPRun("failed-stale", now.Add(-3*time.Hour))
	for _, r := range []domain.Run{fresh, stale} {
		if err := st.PutRun(r); err != nil {
			t.Fatal(err)
		}
		// PutRun stamps its own updated_at; the idle age is the fixture here.
		if err := st.DB.Model(&runRow{}).Where("id = ?", r.ID).Update("updated_at", r.UpdatedAt).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, id := range st.PendingWorkspaceCleanupIDs() {
		r, _ := st.RunState(id)
		if r.ID == fresh.ID || r.ID == stale.ID {
			t.Fatalf("failed run %s listed for immediate cleanup", r.ID)
		}
	}
	if claimed, err := st.ClaimRunWorkspaceCleanup(fresh.ID, now); err != nil || claimed {
		t.Fatalf("fresh failed run claimed for immediate cleanup: %v %v", claimed, err)
	}

	listed := map[string]bool{}
	for _, r := range st.IdleReclaimableSOPRuns(now.Add(-time.Hour)) {
		listed[r.ID] = true
	}
	if listed[fresh.ID] {
		t.Fatal("fresh failed run listed for idle reclamation")
	}
	if !listed[stale.ID] {
		t.Fatal("idle failed run not listed for reclamation")
	}
	// A foreground use of an idle parked checkout takes its lease, which is
	// what the retry path relies on before restoring it.
	if _, err := st.BeginWorkspaceUse(stale.ID, now); err != nil {
		t.Fatalf("idle failed run cannot take a workspace lease: %v", err)
	}
	// Neither run may be claimed for immediate cleanup.
	if claimed, err := st.ClaimRunWorkspaceCleanup(stale.ID, now); err != nil || claimed {
		t.Fatalf("idle failed run claimed for immediate cleanup: %v %v", claimed, err)
	}
}
