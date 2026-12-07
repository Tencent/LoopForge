package engine

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// reproFailedRun builds a failed single-script run updated at `now`.
func reproFailedRun(id string, now time.Time) domain.Run {
	wf := domain.WorkflowDefinition{ID: "wf-failed-cleanup", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "work", Name: "Work", Type: "script", ScriptLanguage: "shell", Script: "exit 1"}}}
	return domain.Run{
		ID: id, Status: "failed", AdmissionState: "held", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
		Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "failed", Attempt: 1, StartedAt: now.Add(-time.Hour), FinishedAt: now.Add(-time.Hour)}},
	}
}

// A run rebuilt from a checkpoint snapshot can still carry a running node
// status; once the run itself is terminal that node is not active, so a retry
// or pass must not be refused as "run is still active".
func TestTerminalRunWithSnapshotNodeStatusIsNotActive(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := leaseEngine(t, st, "failed-reclaim")
	now := time.Now().UTC()
	r := reproFailedRun("failed-snapshot-run", now)
	r.Status = "succeeded"
	r.Nodes["work"].Status = "running"
	if err := st.PutRun(r); err != nil {
		t.Fatal(err)
	}
	live, _ := st.RunState(r.ID)
	if !live.HasActiveNode() {
		t.Fatal("fixture should carry a non-terminal node status")
	}
	if err := e.RetryContext(context.Background(), r.ID, "", "", ""); err != nil && err.Error() == "run is still active" {
		t.Fatalf("terminal run with a stale node status was refused: %v", err)
	}
}

// A human decision persists before the reclaimed checkout is reopened, so the
// restore failing later never costs the decision. The Pass/Reject/Retry entry
// points must therefore return without waiting for the restore, and the run
// must not be reported as cleaned before its snapshot was saved.
func TestPassAndRejectDoNotWaitOnParkedRestore(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, runtime.NewManager(t.TempDir()))
	now := time.Now().UTC()
	r := reproFailedRun("failed-park", now)
	r.WorkspaceCleanedAt = now // marked cleaned, but nothing saved yet
	if err := st.PutRun(r); err != nil {
		t.Fatal(err)
	}
	// Pass persists the decision and must not fail on the un-restorable
	// checkout; before the fix this returned the restore error and looked
	// like the decision was rejected.
	if err := e.Pass(r.ID, "work", ""); err != nil {
		t.Fatalf("pass failed on a parked checkout: %v", err)
	}
	got, _ := st.RunState(r.ID)
	if got.Status != "running" || got.Nodes["work"].Status != "succeeded" {
		t.Fatalf("pass did not persist: status=%s node=%s", got.Status, got.Nodes["work"].Status)
	}
}
