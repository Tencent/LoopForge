package httpapi

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestRunEvalCompletionDoesNotTrimHistory(t *testing.T) {
	h, job, rec, run := runEvalFactsFixture(t)
	// Fail the history query following a successful write, not the write itself.
	ready := false
	trims := 0
	if err := h.repo.DB.Callback().Query().After("gorm:query").Register("test:reject_trim", func(q *gorm.DB) {
		if ready && q.Statement.Table == "run_evals" && strings.Contains(q.Statement.SQL.String(), "OFFSET") {
			trims++
			if trims == 1 {
				q.AddError(errors.New("history query unavailable"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	setRunEvalExecForTest(func(context.Context, domain.RunEvalRecord, domain.Run, domain.User, func(string, any)) (domain.RunEvalResult, error) {
		ready = true
		return domain.RunEvalResult{Score: 93, Passed: true, Summary: "delivered"}, nil
	})
	h.runEvalJob(t.Context(), job, rec, run, domain.User{})
	saved, ok := h.repo.RunEval(rec.ID)
	last := job.events[len(job.events)-1]
	if trims != 0 || !ok || saved.Status != domain.RunEvalSucceeded || !saved.Passed || saved.Score != 93 || saved.Result.Summary != "delivered" || last.Type != "done" {
		t.Fatalf("post-result trims=%d status=%q score=%d summary=%q event=%s", trims, saved.Status, saved.Score, saved.Result.Summary, last.Type)
	}
}

func TestRunEvalLateWorkerDoesNotRewriteHistory(t *testing.T) {
	for _, action := range []string{"expired", "deleted", "completed", "different run"} {
		t.Run(action, func(t *testing.T) {
			h, job, rec, run := runEvalFactsFixture(t)
			before := rec
			if action == "completed" || action == "different run" {
				before.Status, before.Score = domain.RunEvalSucceeded, 97
				if action == "different run" {
					before.RunID = "other"
					before.Status = domain.RunEvalRunning
				}
				if err := h.repo.PutRunEval(before); err != nil {
					t.Fatal(err)
				}
			}
			called := false
			setRunEvalExecForTest(func(context.Context, domain.RunEvalRecord, domain.Run, domain.User, func(string, any)) (domain.RunEvalResult, error) {
				called = true
				switch action {
				case "expired":
					next := domain.RunEvalRecord{ID: "replacement", RunID: run.ID, Status: domain.RunEvalRunning, CreatedAt: time.Now().UTC().Add(time.Minute)}
					if ok, err := h.repo.StartRunEval(next, func(domain.RunEvalRecord) bool { return false }, "interrupted"); !ok || err != nil {
						t.Fatalf("replacement start: %t %v", ok, err)
					}
				case "deleted":
					if err := h.repo.DB.Exec("DELETE FROM run_evals WHERE id=?", rec.ID).Error; err != nil {
						t.Fatal(err)
					}
				}
				return domain.RunEvalResult{Score: 84, Passed: true, Summary: "late"}, nil
			})
			h.runEvalJob(t.Context(), job, rec, run, domain.User{})
			got, ok := h.repo.RunEval(rec.ID)
			last := job.events[len(job.events)-1]

			if last.Type != "error" || last.Payload.(map[string]string)["evalId"] != rec.ID {
				t.Error("late worker published completion")
			}
			switch action {
			case "expired":
				next, found := h.repo.RunEval("replacement")
				if !ok || got.Status != domain.RunEvalFailed || got.Error != "interrupted" || got.Facts.RunID != run.ID || !found || next.Status != domain.RunEvalRunning {
					t.Error("overwrote interrupted evaluation")
				}
			case "deleted":
				if ok {
					t.Error("recreated a deleted evaluation")
				}
			default:
				if called || !ok || got.RunID != before.RunID || got.Status != before.Status || got.Score != before.Score {
					t.Error("changed an unrelated or completed evaluation")
				}
			}
		})
	}
}
