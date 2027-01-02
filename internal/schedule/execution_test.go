package schedule

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

func TestExecutionsRecordEachRunWithTrace(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, id := range []string{"issue-a", "issue-b"} {
		if err := st.PutIssue(domain.Issue{ID: id, Title: "title " + id, ProjectID: "platform", Status: "todo"}); err != nil {
			t.Fatal(err)
		}
	}
	job := domain.ScheduleJob{ID: "job", Name: "触发配置", ProjectID: "platform", WorkflowID: "wf", Enabled: true}
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	fail := false
	svc := New(st, tracker.NewService(), nil)
	svc.SetRunDispatcher(func(_ domain.ScheduleJob, issue domain.Issue, _ string) (string, error) {
		if fail {
			return "", errors.New("engine down")
		}
		if err := st.PutTask(domain.Task{ID: "task-" + issue.ID, IssueID: issue.ID, WorkflowID: "wf", Status: "queued"}); err != nil {
			return "", err
		}
		return "run-" + issue.ID, nil
	})

	first, err := svc.RunNow(job.ID)
	if err != nil || first.LastStatus != "success" || first.LastTraceID == "" {
		t.Fatalf("first run = %+v, %v", first, err)
	}
	if err := st.PutIssue(domain.Issue{ID: "issue-c", ProjectID: "platform", Status: "todo"}); err != nil {
		t.Fatal(err)
	}
	fail = true
	second, err := svc.RunJob(job.ID)
	if err == nil || second.LastStatus != "failed" {
		t.Fatalf("second run = %+v, %v", second, err)
	}
	if second.LastTraceID == "" || second.LastTraceID == first.LastTraceID {
		t.Fatalf("each execution needs its own trace: %q %q", first.LastTraceID, second.LastTraceID)
	}

	got := st.ScheduleJobExecutions(repo.ScheduleJobExecutionQuery{JobIDs: []string{job.ID}})
	if len(got) != 2 {
		t.Fatalf("executions = %+v", got)
	}
	failed, ok := got[0], got[1]
	if failed.FinishedAt == nil || !second.LastFinishedAt.Equal(*failed.FinishedAt) ||
		ok.FinishedAt == nil || !first.LastFinishedAt.Equal(*ok.FinishedAt) {
		t.Fatal("job completion times must match their execution records")
	}
	if failed.TraceID != second.LastTraceID || failed.Status != "failed" || failed.Error != "engine down" || failed.TriggerOrigin != "timer" || failed.FinishedAt == nil || failed.JobKind != "trigger" {
		t.Fatalf("failed execution = %+v", failed)
	}
	if ok.TraceID != first.LastTraceID || ok.Status != "success" || ok.Dispatched != 2 || ok.TriggerOrigin != "manual_run" || len(ok.Runs) != 2 || ok.Runs[0].RunID == "" || ok.Runs[0].IssueTitle == "" {
		t.Fatalf("success execution = %+v", ok)
	}
	if byTrace := st.ScheduleJobExecutions(repo.ScheduleJobExecutionQuery{TraceID: first.LastTraceID}); len(byTrace) != 1 || byTrace[0].ID != ok.ID {
		t.Fatalf("trace lookup = %+v", byTrace)
	}
	if onlyFailed := st.ScheduleJobExecutions(repo.ScheduleJobExecutionQuery{JobIDs: []string{job.ID}, Status: "failed"}); len(onlyFailed) != 1 {
		t.Fatalf("status filter = %+v", onlyFailed)
	}
}

func TestExecutionKeepsJobNameAtRunTime(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	job := domain.ScheduleJob{ID: "rename-job", Name: "需求自动派发（每15分钟）", ProjectID: "platform", WorkflowID: "wf", Enabled: true}
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	svc := New(st, tracker.NewService(), nil)
	svc.SetRunDispatcher(func(domain.ScheduleJob, domain.Issue, string) (string, error) { return "", nil })

	first, err := svc.RunNow(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	job.Name = "需求自动派发"
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	second, err := svc.RunJob(job.ID)
	if err != nil {
		t.Fatal(err)
	}

	byTrace := map[string]string{}
	for _, exec := range st.ScheduleJobExecutions(repo.ScheduleJobExecutionQuery{JobIDs: []string{job.ID}}) {
		byTrace[exec.TraceID] = exec.JobName
	}
	if byTrace[first.LastTraceID] != "需求自动派发（每15分钟）" {
		t.Fatalf("historical execution name = %q", byTrace[first.LastTraceID])
	}
	if byTrace[second.LastTraceID] != "需求自动派发" {
		t.Fatalf("new execution name = %q", byTrace[second.LastTraceID])
	}
}

func TestRecoverFailsExecutionsFromStoppedProcess(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	// PutScheduleJob stamps EnabledAt on creation. Simulate the following
	// hourly run being interrupted across two more scheduled occurrences.
	start := time.Now().UTC().Truncate(time.Hour).Add(time.Hour)
	cutoff := start.Add(150 * time.Minute)
	for _, job := range []domain.ScheduleJob{
		{ID: "job", Enabled: true, Cron: "0 * * * *", LastStatus: "running", LastRunAt: start, LastTraceID: "trace-old"},
		{ID: "current", LastStatus: "running", LastRunAt: cutoff},
		{ID: "newer", LastStatus: "running", LastRunAt: cutoff.Add(time.Minute)},
	} {
		if err := st.PutScheduleJob(job); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []domain.ScheduleJobExecution{
		{JobID: "job", TraceID: "trace-old", Status: "running", StartedAt: start},
		{JobID: "job", TraceID: "trace-new", Status: "running", StartedAt: cutoff.Add(time.Minute)},
	} {
		if err := st.PutScheduleJobExecution(e); err != nil {
			t.Fatal(err)
		}
	}
	svc := New(st, tracker.NewService(), nil)
	svc.startedAt = cutoff
	svc.recoverInterruptedJobs()

	old, _ := st.ScheduleJobExecution(domain.ScheduleJobExecutionID("trace-old"))
	if old.Status != "failed" || old.Error != interruptedReason || old.FinishedAt == nil {
		t.Fatalf("interrupted execution = %+v", old)
	}
	if current, _ := st.ScheduleJobExecution(domain.ScheduleJobExecutionID("trace-new")); current.Status != "running" {
		t.Fatalf("execution of this process changed: %+v", current)
	}
	stored, _ := st.ScheduleJob("job")
	if stored.LastStatus != "failed" || stored.LastTraceID != "trace-old" {
		t.Fatalf("job = %+v", stored)
	}
	if !stored.LastFinishedAt.Equal(cutoff) || !stored.LastFinishedAt.Equal(*old.FinishedAt) {
		t.Errorf("job finished at %v, execution finished at %v, want %v", stored.LastFinishedAt, *old.FinishedAt, cutoff)
	}
	if next, ok := NextRunAt(stored); !ok || !next.Equal(start.Add(3*time.Hour)) {
		t.Errorf("next cron = %v, want %v", next, start.Add(3*time.Hour))
	}
	if _, err := svc.claimJob("job", cutoff.Add(15*time.Second)); !errors.Is(err, errNotDue) {
		t.Errorf("first poll after recovery claimed a missed occurrence: %v", err)
	}
	for _, id := range []string{"current", "newer"} {
		if got, _ := st.ScheduleJob(id); got.LastStatus != "running" || !got.LastFinishedAt.IsZero() {
			t.Errorf("job %s started by this process changed: status=%s finish=%v", id, got.LastStatus, got.LastFinishedAt)
		}
	}
}
