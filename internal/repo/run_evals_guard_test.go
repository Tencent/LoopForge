package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestRunEvalStartReadFailureDoesNotAdmitAnotherJob(t *testing.T) {
	s := cvEStore(t)
	r := domain.Run{ID: "checked", Status: "succeeded"}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	active := domain.RunEvalRecord{ID: "existing", RunID: r.ID, Status: domain.RunEvalRunning}
	if err := s.PutRunEval(active); err != nil {
		t.Fatal(err)
	}
	fault := errors.New("active read unavailable")
	injected := false
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:active_read", func(q *gorm.DB) {
		if !injected && q.Statement.Table == "run_evals" {
			injected = true
			q.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	started, err := s.StartRunEval(domain.RunEvalRecord{ID: "new", RunID: r.ID, Status: domain.RunEvalRunning}, func(domain.RunEvalRecord) bool { return true }, "interrupted")
	rows := s.ListRunEvals(r.ID)
	if !injected || started || !errors.Is(err, fault) || len(rows) != 1 || rows[0].ID != active.ID || rows[0].Status != domain.RunEvalRunning {
		t.Fatalf("read failed=%t admitted=%t error=%v rows=%d", injected, started, err, len(rows))
	}
}

func TestRunEvalStartNeverReplacesAnotherRun(t *testing.T) {
	s := cvEStore(t)
	if err := s.PutRun(domain.Run{ID: "incoming", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	old := domain.RunEvalRecord{ID: "same-id", RunID: "original", Status: domain.RunEvalSucceeded, Score: 97, Passed: true, CreatedAt: time.Now().UTC()}
	if err := s.PutRunEval(old); err != nil {
		t.Fatal(err)
	}
	started, err := s.StartRunEval(domain.RunEvalRecord{ID: old.ID, RunID: "incoming", Status: domain.RunEvalRunning}, func(domain.RunEvalRecord) bool { return true }, "interrupted")
	got, ok := s.RunEval(old.ID)
	if started || err == nil || !ok || got.RunID != old.RunID || got.Status != old.Status || got.Score != old.Score {
		t.Fatalf("admitted=%t err=%v run=%s status=%s score=%d", started, err, got.RunID, got.Status, got.Score)
	}
}
