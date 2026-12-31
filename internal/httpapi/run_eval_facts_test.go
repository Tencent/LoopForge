package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runeval"
	"github.com/gin-gonic/gin"
)

func runEvalFactsFixture(t *testing.T) (*runsHandlers, *runEvalJob, domain.RunEvalRecord, domain.Run) {
	t.Helper()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := &runsHandlers{deps: &deps{repo: s}, evalJobs: newRunEvalHub()}
	run := domain.Run{ID: "trace-run", Status: "succeeded", WorkflowID: "check", Input: "复核交付", ToolCalls: 3,
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "check", Name: "复核", Nodes: []domain.WorkflowNode{{ID: "review", Name: "Review", MaxAttempts: 2}}},
		Nodes:            map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "succeeded", Attempt: 2}},
		Telemetry:        []domain.TelemetryEvent{{Sequence: 1, NodeID: "review", Category: "lifecycle", Name: "node.start", Phase: "start"}},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	rec := domain.RunEvalRecord{ID: "eval-run", RunID: run.ID, Model: "fixture", Status: domain.RunEvalRunning, Policy: domain.DefaultRunEvalPolicy()}
	if err := s.PutRunEval(rec); err != nil {
		t.Fatal(err)
	}
	job := &runEvalJob{runID: run.ID, evalID: rec.ID, subs: map[chan runEvalJobEvent]struct{}{}, done: make(chan struct{})}
	h.evalJobs.jobs[run.ID] = job
	t.Cleanup(func() { setRunEvalExecForTest(nil) })
	return h, job, rec, run
}

func TestRunEvalFactsSurviveAssessment(t *testing.T) {
	for _, tc := range []struct{ name, raw, wantError string }{
		{"missing summary", `{"dimensions":{"control":95}}`, "eval summary is required"},
		{"executor error", "", "fixture interrupted"},
		{"success", `{"summary":"ok","dimensions":{"control":95,"latency":95,"tools":95,"tokens":95,"recovery":95,"delivery":95}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, job, rec, run := runEvalFactsFixture(t)
			setRunEvalExecForTest(func(_ context.Context, active domain.RunEvalRecord, _ domain.Run, _ domain.User, _ func(string, any)) (domain.RunEvalResult, error) {
				saved, ok := h.repo.RunEval(active.ID)
				if !ok || saved.Status != domain.RunEvalRunning || saved.Facts.RunID != run.ID {
					t.Errorf("facts unavailable during evaluation: status=%q facts.runId=%q", saved.Status, saved.Facts.RunID)
				}
				if tc.raw == "" {
					return domain.RunEvalResult{}, errors.New(tc.wantError)
				}
				return runeval.ParseModelResult(tc.raw, active.Policy)
			})
			h.runEvalJob(t.Context(), job, rec, run, domain.User{})
			// Read the public history after the job has left the hub.
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Params = gin.Params{{Key: "id", Value: run.ID}}
			h.listRunEvals(c)
			var rows []domain.RunEvalRecord
			if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
				t.Fatalf("history rows=%d err=%v", len(rows), err)
			}
			saved := rows[0]
			facts := saved.Facts
			if facts.RunID != run.ID || facts.WorkflowID != run.WorkflowID || facts.ToolCalls != 3 || facts.TelemetryCount != 1 || len(facts.Nodes) != 1 || facts.Nodes[0].Attempt != 2 || len(facts.EditableCatalog.Nodes) != 1 {
				t.Errorf("history lost trace: status=%q facts.runId=%q nodes=%d telemetry=%d error=%q", saved.Status, facts.RunID, len(facts.Nodes), facts.TelemetryCount, saved.Error)
			}
			last := job.events[len(job.events)-1]
			if tc.wantError != "" {
				if saved.Status != domain.RunEvalFailed || saved.Error != tc.wantError || saved.FinishedAt.IsZero() || saved.Score != 0 || saved.Passed || last.Type != "error" {
					t.Errorf("failure status=%q error=%q event=%q", saved.Status, saved.Error, last.Type)
				}
			} else if saved.Status != domain.RunEvalSucceeded || saved.Score != 95 || !saved.Passed || last.Type != "done" {
				t.Errorf("status=%q score=%d event=%q", saved.Status, saved.Score, last.Type)
			}
		})
	}
}

func TestRunEvalFactsPersistenceFailures(t *testing.T) {
	for _, reject := range []string{domain.RunEvalRunning, domain.RunEvalSucceeded, domain.RunEvalFailed} {
		t.Run(reject, func(t *testing.T) {
			h, job, rec, run := runEvalFactsFixture(t)
			trigger := fmt.Sprintf("CREATE TEMP TRIGGER reject_eval BEFORE UPDATE ON run_evals WHEN NEW.status='%s' BEGIN SELECT RAISE(ABORT,'snapshot unavailable'); END", reject)
			if err := h.repo.DB.Exec(trigger).Error; err != nil {
				t.Fatal(err)
			}
			called := false
			setRunEvalExecForTest(func(context.Context, domain.RunEvalRecord, domain.Run, domain.User, func(string, any)) (domain.RunEvalResult, error) {
				called = true
				if reject == domain.RunEvalFailed {
					return domain.RunEvalResult{}, errors.New("fixture interrupted")
				}
				return domain.RunEvalResult{Score: 91, Passed: true}, nil
			})
			h.runEvalJob(t.Context(), job, rec, run, domain.User{})
			saved, _ := h.repo.RunEval(rec.ID)
			last := job.events[len(job.events)-1]
			if called != (reject != domain.RunEvalRunning) || saved.Facts.RunID != run.ID || saved.Score != 0 || saved.Passed || last.Type != "error" {
				t.Fatalf("executed=%t status=%q facts.runId=%q error=%q event=%q", called, saved.Status, saved.Facts.RunID, saved.Error, last.Type)
			}
			if reject == domain.RunEvalFailed {
				message := last.Payload.(map[string]string)["error"]
				if saved.Status != domain.RunEvalRunning || !strings.Contains(message, "fixture interrupted") || !strings.Contains(message, "未能保存评测状态") {
					t.Fatalf("status=%q stream=%q", saved.Status, message)
				}
			} else {
				want := "未能保存评测报告"
				if reject == domain.RunEvalRunning {
					want = "未能保存评测所需的运行轨迹"
				}
				if saved.Status != domain.RunEvalFailed || saved.Error != want || last.Payload.(map[string]string)["error"] != want {
					t.Fatalf("status=%q error=%q event=%v", saved.Status, saved.Error, last.Payload)
				}
			}
		})
	}
}

func TestRunEvalFactsQueuedCancellation(t *testing.T) {
	for _, busy := range []int{0, runEvalMaxInflight} {
		h, job, rec, run := runEvalFactsFixture(t)
		for range busy {
			h.evalJobs.tokens <- struct{}{}
		}
		setRunEvalExecForTest(func(context.Context, domain.RunEvalRecord, domain.Run, domain.User, func(string, any)) (domain.RunEvalResult, error) {
			t.Fatal("canceled job reached evaluator")
			return domain.RunEvalResult{}, nil
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		h.runEvalJob(ctx, job, rec, run, domain.User{})
		saved, _ := h.repo.RunEval(rec.ID)
		if saved.Status != domain.RunEvalFailed || saved.Facts.RunID != "" || saved.Error != "评测排队超时" || len(h.evalJobs.tokens) != busy {
			t.Fatalf("busy=%d status=%q facts.runId=%q error=%q", busy, saved.Status, saved.Facts.RunID, saved.Error)
		}
	}
}
