package engine

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/repo"
)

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
