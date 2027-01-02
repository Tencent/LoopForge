package schedule

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

// A manual run can start after StartAfter but before the predecessor exits.
// Exercise the real claim and execution history while the assistant is blocked.
func TestDeferredRecoveryKeepsCurrentProcessJobsRunning(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	start := time.Now().UTC().Add(-time.Hour)
	for _, job := range []domain.ScheduleJob{
		{ID: "old", LastStatus: "running", LastRunAt: start, LastTraceID: "old-trace"},
		{ID: "current", SkipDispatch: true, AssistantPrompt: "run"},
	} {
		if err := st.PutScheduleJob(job); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PutScheduleJobExecution(domain.ScheduleJobExecution{
		JobID: "old", TraceID: "old-trace", Status: "running", StartedAt: start,
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(st, tracker.NewService(), nil)
	entered, release := make(chan struct{}), make(chan struct{})
	svc.SetAssistantPrep(func(domain.ScheduleJob) (string, error) {
		close(entered)
		<-release
		return "completed", nil
	})
	gate := make(chan struct{})
	svc.StartAfter(gate)
	t.Cleanup(svc.Stop)
	// A run exactly on the boundary belongs to the successor as well.
	if err := st.PutScheduleJob(domain.ScheduleJob{
		ID: "boundary", LastStatus: "running", LastRunAt: svc.startedAt, LastTraceID: "boundary-trace",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutScheduleJobExecution(domain.ScheduleJobExecution{
		JobID: "boundary", TraceID: "boundary-trace", Status: "running", StartedAt: svc.startedAt,
	}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := svc.RunNow("current"); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { close(release); <-done })
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("current process did not start its job")
	}
	live, _ := st.ScheduleJob("current")
	if live.LastTraceID == "" || live.LastStatus != "running" {
		t.Fatalf("manual run was not recorded: %+v", live)
	}

	close(gate)
	// Recovery updates the jobs first, then their execution history.
	deadline := time.Now().Add(2 * time.Second)
	for {
		old, _ := st.ScheduleJobExecution(domain.ScheduleJobExecutionID("old-trace"))
		if old.Status == "failed" && old.Error == interruptedReason {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("predecessor execution was not recovered: %+v", old)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if old, _ := st.ScheduleJob("old"); old.LastStatus != "failed" || old.LastError != interruptedReason {
		t.Fatalf("predecessor occurrence was not recovered: %+v", old)
	}
	for id, trace := range map[string]string{"current": live.LastTraceID, "boundary": "boundary-trace"} {
		job, _ := st.ScheduleJob(id)
		if job.LastTraceID != trace || job.LastStatus != "running" || job.LastError != "" || !job.LastFinishedAt.IsZero() {
			t.Fatalf("recovery changed job %s: %+v", id, job)
		}
		execution, ok := st.ScheduleJobExecution(domain.ScheduleJobExecutionID(trace))
		if !ok || execution.Status != "running" || execution.Error != "" || execution.FinishedAt != nil {
			t.Fatalf("recovery changed execution %s: %+v", trace, execution)
		}
	}
}
