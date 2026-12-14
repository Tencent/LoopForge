package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

func TestDispatchBatchKeepsEligibleIssuesAndSearchableFailures(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := []string{"ignored", "conflict", "invalid", "duplicate", "unclarified", "valid-one", "timeout", "valid-two", "later"}
	for i, id := range ids {
		issue := domain.Issue{ID: id, Number: 120 - i, ProjectID: "platform", Status: "todo", Title: "Checkout " + id}
		if id == "ignored" {
			issue.AutomationState = "ignored"
		}
		if id == "conflict" {
			issue.RepositoryID = "blocked"
		}
		must(st.PutIssue(issue))
	}
	job := domain.ScheduleJob{ID: "job", ProjectID: "platform", WorkflowID: "wf", MaxDispatch: 2}
	must(st.PutScheduleJob(job))
	svc := New(st, tracker.NewService(), nil)
	svc.SetBaselineGuard(func(domain.ScheduleJob, []domain.Issue) (map[string]domain.ScheduleJobBlocker, error) {
		return map[string]domain.ScheduleJobBlocker{"blocked": {RepositoryID: "blocked", Reason: "manual alignment required"}}, nil
	})
	rejected := errors.New("invalid branch API_KEY=never-print-this")
	var calls []string
	svc.SetRunDispatcher(func(_ domain.ScheduleJob, issue domain.Issue, _ string) (string, error) {
		calls = append(calls, issue.ID)
		switch issue.ID {
		case "invalid":
			return "", rejected
		case "duplicate":
			return "", errors.New("该需求已经跑过 LOOP")
		case "unclarified":
			return "", errors.New("澄清未达标")
		case "timeout":
			return "", fmt.Errorf("worker: %w", context.DeadlineExceeded)
		}
		return "run-" + issue.ID, nil
	})
	result, err := svc.RunNow(job.ID)
	if !errors.Is(err, rejected) || !errors.Is(err, context.DeadlineExceeded) || len(result.Blockers) != 1 ||
		result.Enabled || result.LastStatus != "failed" || result.LastDispatched != 2 || result.LastPulled != len(ids) ||
		!strings.Contains(result.LastError, "invalid") || !strings.Contains(result.LastError, "timeout") || strings.Contains(err.Error(), "never-print-this") {
		t.Fatalf("result = %+v error = %v", result, err)
	}
	if !slices.Equal(calls, ids[2:8]) {
		t.Fatalf("unexpected attempts %v", calls)
	}
	exec, ok := st.ScheduleJobExecution(domain.ScheduleJobExecutionID(result.LastTraceID))
	if !ok || exec.FinishedAt == nil || exec.Status != "failed" || exec.Dispatched != 2 || exec.Skipped != 4 || exec.Deferred != 1 ||
		len(exec.Runs) != 2 || exec.Runs[0].RunID != "run-valid-one" || exec.Runs[1].RunID != "run-valid-two" || len(exec.DispatchProblems) != 5 {
		t.Fatalf("incorrect persisted outcome %+v", exec)
	}
	for i, want := range []string{"baseline", "dispatch_error", "duplicate", "clarification", "timeout"} {
		if exec.DispatchProblems[i].Code != want {
			t.Fatalf("expected %q in %+v", want, exec.DispatchProblems)
		}
	}
	raw, _ := json.Marshal(exec)
	if strings.Contains(string(raw), "never-print-this") {
		t.Fatal("did not redact error details")
	}
	// Exercise the dashboard SQL prefilter as well as MatchesSearch.
	rows, total := st.ScheduleJobExecutionPage(repo.ScheduleJobExecutionPageQuery{
		JobIDs: []string{job.ID}, Search: "CHECKOUT DUPLICATE",
	})
	if total != 1 || len(rows) != 1 || rows[0].ID != exec.ID {
		t.Fatalf("problem not searchable in dashboard: %+v", rows)
	}
	exec.Error = ""
	for _, query := range []string{"checkout invalid", "invalid branch", "clarification", "duplicate", "conflict", "blocked", "skipped"} {
		if !exec.MatchesSearch(query) {
			t.Fatalf("cannot find problem %q", query)
		}
	}
	if exec.MatchesSearch("never-print-this") {
		t.Fatal("search exposed credential")
	}
}

func TestDispatchBatchCancellationAndStartedRunID(t *testing.T) {
	for _, tc := range []struct {
		name, runID string
		err         error
		started     int
	}{
		{"job canceled", "", context.Canceled, 0},
		{"post start failure", "active", errors.New("write back failed"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := New(nil, nil, nil)
			n := 0
			svc.SetRunDispatcher(func(_ domain.ScheduleJob, _ domain.Issue, _ string) (string, error) { n++; return tc.runID, tc.err })
			job := domain.ScheduleJob{MaxDispatch: 1}
			exec := &domain.ScheduleJobExecution{}
			err := svc.dispatchBatch(&job, []domain.Issue{{ID: "a"}, {ID: "b"}}, nil, exec, "timer")
			if !errors.Is(err, tc.err) || n != 1 || exec.Deferred != 1 || len(exec.Runs) != tc.started || job.LastDispatched != tc.started || len(exec.DispatchProblems) != 1 {
				t.Fatalf("bad state %d %+v %v", n, exec, err)
			}
		})
	}
}

func TestDispatchBatchGuardFailureStopsAll(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutIssue(domain.Issue{ID: "a", ProjectID: "platform", Status: "todo"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutScheduleJob(domain.ScheduleJob{ID: "job", ProjectID: "platform", WorkflowID: "wf"}); err != nil {
		t.Fatal(err)
	}
	svc := New(st, tracker.NewService(), func(domain.ScheduleJob, domain.Issue, string) error {
		t.Fatal("dispatch before baseline guard")
		return nil
	})
	rejected := errors.New("guard failed")
	svc.SetBaselineGuard(func(domain.ScheduleJob, []domain.Issue) (map[string]domain.ScheduleJobBlocker, error) {
		return nil, rejected
	})
	job, err := svc.RunNow("job")
	if !errors.Is(err, rejected) || job.LastStatus != "failed" || job.LastDispatched != 0 {
		t.Fatalf("job = %+v error = %v", job, err)
	}
}
