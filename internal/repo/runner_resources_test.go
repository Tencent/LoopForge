package repo

import (
	"agentflow/internal/domain"
	"testing"
	"time"
)

func TestFailedArchiveCleanupClaim(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	now := time.Now().UTC().Truncate(time.Second)
	old := now.Add(-2 * time.Hour)
	row := runRow{ID: "run-legacy", Kind: domain.RunKindWorkspace, Status: "waiting", Updated: &old, Revision: 2}
	if err = s.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	token, err := s.BeginWorkspaceCheckpointSave(row.ID, old)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FinishWorkspaceCheckpointSave(row.ID, token, old, now, "archive too large"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginWorkspaceCheckpointSave(row.ID, now); err == nil {
		t.Fatal("automatic backoff lost")
	}
	token, err = s.BeginManualCheckpointSave(row.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginManualCheckpointSave(row.ID, now); err == nil {
		t.Fatal("overlapping lease")
	}
	if claimed, _ := s.ClaimCheckpointWorkspaceCleanup(row.ID, token, 2, now); claimed {
		t.Fatal("automatic cleanup discarded failed archive")
	}
	if claimed, _ := s.ClaimFailedArchiveCleanup(row.ID, token, 1, now); claimed {
		t.Fatal("stale revision")
	}
	if claimed, _ := s.ClaimFailedArchiveCleanup(row.ID, "wrong", 2, now); claimed {
		t.Fatal("invalid lease")
	}
	if claimed, err := s.ClaimFailedArchiveCleanup(row.ID, token, 2, now); err != nil || !claimed {
		t.Fatal("expected claim", err)
	}
}

func TestRunnerResourceHistoryRecordsActualCleanup(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	r := domain.Runner{ID: "runner-history", OwnerUserID: 5}
	if err = s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	task := domain.RunnerTask{ID: "rt-cleanup-run-test", Provider: "terminal", RunID: "run-test", RunnerID: r.ID, Action: domain.RunnerTaskActionCleanupRun}
	if err = s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, ok, err := s.ClaimRunnerTask(r.ID, []string{"terminal"}, now, time.Minute); err != nil || !ok {
		t.Fatal("claim", err)
	}
	if err = s.CompleteRunnerTask(task.ID, r.ID, domain.RunnerTaskSuccess, nil, "", "", nil, nil, now); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []int64{0, 5} {
		events, err := s.ResourceEvents(r.ID, owner)
		if err != nil || owner == 0 && len(events) != 0 || owner == 5 && (len(events) != 1 || events[0].Action != "cleanup" || events[0].Outcome != "success") {
			t.Fatal(owner, events, err)
		}
	}
}
