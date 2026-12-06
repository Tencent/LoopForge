package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"

	"agentflow/internal/repo"
)

// The cleanup sweep lists failed runs — and the claim that frees their slot
// accepts them — so a failed run neither keeps its checkout nor its slot.
func TestFailedRunWorkspaceCleanupListedAndClaimable(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := leaseEngine(t, st, "failed-reclaim")
	now := time.Now().UTC()
	r := reproFailedRun("failed-listed-run", now)
	if err := st.PutRun(r); err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, run := range e.repo.TerminalWorkspaceCleanupRuns() {
		listed = listed || run.ID == r.ID
	}
	if !listed {
		t.Fatal("cleanup sweep does not list failed runs")
	}
	claimed, err := st.ClaimRunWorkspaceCleanup(r.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if !claimed {
		t.Fatal("cleanup cannot claim a failed run")
	}
	released, err := st.ReleaseCleanedRunAdmission(r.ID, "")
	if err != nil || !released {
		t.Fatalf("claimed failed run cannot release its slot: released=%v err=%v", released, err)
	}
}

func reproFailedRun(id string, now time.Time) domain.Run {
	wf := domain.WorkflowDefinition{ID: "wf-failed-cleanup", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "script", ScriptLanguage: "shell", Script: "exit 1"}}}
	return domain.Run{
		ID: id, Status: "failed", AdmissionState: "held", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
		Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed", Attempt: 1, StartedAt: now.Add(-time.Hour), FinishedAt: now.Add(-time.Hour)}},
	}
}
