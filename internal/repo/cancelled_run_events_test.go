package repo

import (
	"sort"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// CancelledRunIDsAwaitingEvent finds the runs whose last retry notice was not
// followed by a closing event, without a time window on the notice itself.
func TestCancelledRunIDsAwaitingEvent(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Now().UTC().Truncate(time.Millisecond)
	put := func(id, status string, cleanedAt time.Time, types ...string) {
		t.Helper()
		run := domain.Run{ID: id, Status: status, WorkspaceCleanedAt: cleanedAt, Nodes: map[string]*domain.NodeRun{}}
		for i, typ := range types {
			run.Events = append(run.Events, domain.RunEvent{ID: id + "-" + typ, RunID: id, Type: typ, Message: typ, Timestamp: now.Add(time.Duration(i) * time.Second)})
		}
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	const retry, settled, kept = "workspace.branch_retry", "workspace.branch_settled", "workspace.branch_kept"
	put("run-pending-recent", "cancelled", now.Add(-10*time.Minute), "run.cancelled", retry)
	put("run-pending-old", "cancelled", now.Add(-5*time.Hour), "run.cancelled", retry, "workspace.cleaned")
	put("run-retried-again", "cancelled", now.Add(-3*time.Hour), retry, settled, retry)
	put("run-settled", "cancelled", now.Add(-3*time.Hour), retry, settled)
	put("run-kept", "cancelled", now.Add(-3*time.Hour), retry, kept)
	put("run-never-retried", "cancelled", now.Add(-3*time.Hour), "run.cancelled")
	put("run-not-cancelled", "failed", now.Add(-3*time.Hour), retry)
	put("run-not-cleaned", "cancelled", time.Time{}, retry)
	put("run-beyond-lookback", "cancelled", now.Add(-40*24*time.Hour), retry)

	ids, err := s.CancelledRunIDsAwaitingEvent(now.Add(-30*24*time.Hour), retry, settled, kept)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(ids)
	want := []string{"run-pending-old", "run-pending-recent", "run-retried-again"}
	if len(ids) != len(want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids = %v, want %v", ids, want)
		}
	}
}
