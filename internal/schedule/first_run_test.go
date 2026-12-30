package schedule

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

// A job saved with the timer on waits one full period before its first run
// (issue #3); only RunNow / 保存并立即执行 runs it at once.
func TestNewJobWaitsOnePeriodBeforeFirstRun(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, job := range []domain.ScheduleJob{
		{ID: "hourly", Name: "Hourly", Enabled: true, IntervalSec: 3600},
		{ID: "cron", Name: "Cron", Enabled: true, Cron: "0 * * * *"},
	} {
		if err := st.PutScheduleJob(job); err != nil {
			t.Fatal(err)
		}
		saved, _ := st.ScheduleJob(job.ID)
		if saved.EnabledAt.IsZero() || !saved.LastRunAt.IsZero() {
			t.Fatalf("%s: enabledAt must be stamped on create: %+v", job.ID, saved)
		}
		svc := New(st, tracker.NewService(), nil)
		if _, err := svc.claimJob(job.ID, saved.EnabledAt.Add(time.Second)); !errors.Is(err, errNotDue) {
			t.Fatalf("%s: the first poll after saving must not run it: err=%v", job.ID, err)
		}
		next, ok := NextRunAt(saved)
		if !ok || !next.After(saved.EnabledAt) || next.Sub(saved.EnabledAt) > time.Hour {
			t.Fatalf("%s: next=%s ok=%v enabledAt=%s", job.ID, next, ok, saved.EnabledAt)
		}
		if _, err := svc.claimJob(job.ID, next.Add(-time.Second)); !errors.Is(err, errNotDue) {
			t.Fatalf("%s: must wait until next run: err=%v", job.ID, err)
		}
		// A restart keeps the stored anchor, so a new service waits as well.
		if _, err := New(st, tracker.NewService(), nil).claimJob(job.ID, next.Add(-time.Second)); !errors.Is(err, errNotDue) {
			t.Fatalf("%s: a restart must not run it early: err=%v", job.ID, err)
		}
		if _, err := svc.claimJob(job.ID, next); err != nil {
			t.Fatalf("%s: must run when the period is up: err=%v", job.ID, err)
		}
	}
}

func TestReenabledJobRestartsItsPeriod(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	lastRun := time.Now().UTC().Add(-48 * time.Hour)
	if err := st.PutScheduleJob(domain.ScheduleJob{ID: "job", Name: "Job", Enabled: false, IntervalSec: 3600, LastRunAt: lastRun, LastStatus: "success"}); err != nil {
		t.Fatal(err)
	}
	if saved, _ := st.ScheduleJob("job"); !saved.EnabledAt.IsZero() {
		t.Fatalf("a disabled job has no enabledAt: %+v", saved)
	}
	enabled, err := st.SetScheduleJobEnabled("job", true)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.EnabledAt.IsZero() {
		t.Fatal("switching on must stamp enabledAt")
	}
	svc := New(st, tracker.NewService(), nil)
	if _, err := svc.claimJob("job", enabled.EnabledAt.Add(time.Minute)); !errors.Is(err, errNotDue) {
		t.Fatalf("re-enabling must not run a long-overdue job at once: err=%v", err)
	}
	// Saving the enabled job again keeps the anchor.
	stored, _ := st.ScheduleJob("job")
	stored.Name = "Renamed"
	if err := st.PutScheduleJob(stored); err != nil {
		t.Fatal(err)
	}
	if again, _ := st.ScheduleJob("job"); !again.EnabledAt.Equal(enabled.EnabledAt) || again.NextRunAt != nil {
		t.Fatalf("edit moved enabledAt or stored nextRunAt: %+v", again)
	}
	if _, err := svc.claimJob("job", enabled.EnabledAt.Add(time.Hour)); err != nil {
		t.Fatalf("one period after re-enabling it runs: err=%v", err)
	}
	// Disabling and saving keeps the old anchor; the next enable re-stamps it.
	disabled, err := st.SetScheduleJobEnabled("job", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := NextRunAt(disabled); ok {
		t.Fatal("a disabled job has no next run")
	}
}

func TestNextRunAtFallsBackToCreatedAtForLegacyJobs(t *testing.T) {
	created := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	job := domain.ScheduleJob{Enabled: true, IntervalSec: 3600, CreatedAt: created}
	if next, ok := NextRunAt(job); !ok || !next.Equal(created.Add(time.Hour)) {
		t.Fatalf("next=%s ok=%v", next, ok)
	}
	if jobDue(job, created.Add(30*time.Minute)) || !jobDue(job, created.Add(time.Hour)) {
		t.Fatal("legacy never-run job is due one period after creation")
	}
	if _, ok := NextRunAt(domain.ScheduleJob{Enabled: true, Cron: "bad", CreatedAt: created}); ok {
		t.Fatal("an invalid cron has no next run")
	}
}

// The timer counts from whichever is later: switching the job on, or its last
// run. A stale last run must not pull the next cron slot back to before the
// job was switched on.
func TestNextRunAtUsesTheLaterAnchor(t *testing.T) {
	last := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	enabled := last.Add(6 * time.Hour)
	job := domain.ScheduleJob{Enabled: true, IntervalSec: 3600, LastRunAt: last, EnabledAt: enabled}
	if next, ok := NextRunAt(job); !ok || !next.Equal(enabled.Add(time.Hour)) {
		t.Fatalf("switch-on wins over an older run: %s %v", next, ok)
	}
	job.LastRunAt = enabled.Add(2 * time.Hour)
	job.LastFinishedAt = job.LastRunAt.Add(90 * time.Minute)
	if next, ok := NextRunAt(job); !ok || !next.Equal(job.LastRunAt.Add(time.Hour)) {
		t.Fatalf("a later run wins: %s %v", next, ok)
	}
	job.LastRunAt = last
	job.LastFinishedAt = last.Add(time.Hour)
	job.Cron = "0 * * * *"
	next, ok := NextRunAt(job)
	if !ok || !next.After(enabled) || next.Sub(enabled) > time.Hour {
		t.Fatalf("cron next = %s ok=%v enabled=%s", next, ok, enabled)
	}
	if jobDue(job, enabled.Add(time.Minute)) {
		t.Fatal("a re-enabled cron job is not due before the slot after it was switched on")
	}
}
