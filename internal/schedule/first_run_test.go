package schedule

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"agentflow/internal/cronexpr"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

const hourly = "0 * * * *"

func firstRunService(t *testing.T, jobs ...domain.ScheduleJob) (*repo.Store, *Service) {
	t.Helper()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, j := range jobs {
		if err := st.PutScheduleJob(j); err != nil {
			t.Fatal(err)
		}
	}
	svc := New(st, tracker.NewService(), nil)
	svc.SetAssistantPrep(func(domain.ScheduleJob) (string, error) { return "ok", nil })
	return st, svc
}

// assertFirstAt checks the timer leaves the job alone until at, then claims it.
func assertFirstAt(t *testing.T, svc *Service, id string, at time.Time) {
	t.Helper()
	if _, err := svc.claimJob(id, at.Add(-time.Nanosecond)); !errors.Is(err, errNotDue) {
		t.Fatalf("job ran before %s: err=%v", at, err)
	}
	if _, err := svc.claimJob(id, at); err != nil {
		t.Fatalf("job did not run at %s: %v", at, err)
	}
	svc.release(id)
}

func TestNewCronJobWaitsForFirstOccurrence(t *testing.T) {
	st, svc := firstRunService(t, domain.ScheduleJob{ID: "cron", Name: "c", Enabled: true, Cron: hourly, SkipDispatch: true, AssistantPrompt: "p"})
	job, _ := st.ScheduleJob("cron")
	if !job.ScheduleFrom.IsZero() {
		t.Fatalf("insert must not need ScheduleFrom: %+v", job)
	}
	next, _ := cronexpr.Next(hourly, job.CreatedAt)
	assertFirstAt(t, svc, "cron", next)
}

func TestNewIntervalJobWaitsOneInterval(t *testing.T) {
	st, svc := firstRunService(t, domain.ScheduleJob{ID: "iv", Name: "i", Enabled: true, IntervalSec: 3600, SkipDispatch: true, AssistantPrompt: "p"})
	job, _ := st.ScheduleJob("iv")
	assertFirstAt(t, svc, "iv", job.CreatedAt.Add(time.Hour))
}

func TestReenableAndRescheduleDoNotCatchUp(t *testing.T) {
	longAgo := time.Now().UTC().Add(-72 * time.Hour)
	for name, change := range map[string]func(st *repo.Store, j domain.ScheduleJob) error{
		"toggle": func(st *repo.Store, _ domain.ScheduleJob) error {
			_, err := st.SetScheduleJobEnabled("j", true)
			return err
		},
		"save enabled": func(st *repo.Store, j domain.ScheduleJob) error {
			j.Enabled = true
			return st.PutScheduleJob(j)
		},
	} {
		t.Run(name, func(t *testing.T) {
			st, svc := firstRunService(t, domain.ScheduleJob{ID: "j", Name: "j", Cron: hourly, LastStatus: "success", LastRunAt: longAgo, SkipDispatch: true, AssistantPrompt: "p"})
			j, _ := st.ScheduleJob("j")
			if err := change(st, j); err != nil {
				t.Fatal(err)
			}
			j, _ = st.ScheduleJob("j")
			if !j.Enabled || !j.ScheduleFrom.After(longAgo) {
				t.Fatalf("enable must move ScheduleFrom: %+v", j)
			}
			next, _ := cronexpr.Next(hourly, j.ScheduleFrom)
			assertFirstAt(t, svc, "j", next)
		})
	}
	t.Run("cron edit", func(t *testing.T) {
		st, svc := firstRunService(t, domain.ScheduleJob{ID: "j", Name: "j", Enabled: true, Cron: "0 9 * * *", LastStatus: "success", LastRunAt: longAgo, SkipDispatch: true, AssistantPrompt: "p"})
		j, _ := st.ScheduleJob("j")
		j.Cron = hourly
		if err := st.PutScheduleJob(j); err != nil {
			t.Fatal(err)
		}
		j, _ = st.ScheduleJob("j")
		next, _ := cronexpr.Next(hourly, j.ScheduleFrom)
		assertFirstAt(t, svc, "j", next)
		// Saving other fields keeps the anchor.
		j, _ = st.ScheduleJob("j")
		from := j.ScheduleFrom
		j.AssistantPrompt = "changed"
		if err := st.PutScheduleJob(j); err != nil {
			t.Fatal(err)
		}
		if j, _ = st.ScheduleJob("j"); !j.ScheduleFrom.Equal(from) {
			t.Fatalf("unrelated edit moved ScheduleFrom: %s -> %s", from, j.ScheduleFrom)
		}
	})
}

// storeRaw rewrites a stored job's payload as an older release saved it
// (PutScheduleJob would stamp EnabledAt/ScheduleFrom).
func storeRaw(t *testing.T, st *repo.Store, job domain.ScheduleJob) {
	t.Helper()
	raw, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB.Exec("UPDATE schedule_jobs SET payload = ? WHERE id = ?", raw, job.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func setSchedulerStart(t *testing.T, svc *Service, at time.Time) {
	t.Helper()
	prev := legacyAnchor.Load()
	svc.startedAt = at
	legacyAnchor.Store(at)
	t.Cleanup(func() {
		legacyAnchor.Store(prev)
	})
}

// assertListedIsFirstRun checks the 下次执行 the list shows is exactly when
// the timer first starts the job.
func assertListedIsFirstRun(t *testing.T, st *repo.Store, svc *Service, id string, want time.Time) {
	t.Helper()
	job, _ := st.ScheduleJob(id)
	listed, ok := NextRunAt(job)
	if !ok || !listed.Equal(want) {
		t.Fatalf("listed next run = %s %v, want %s", listed, ok, want)
	}
	assertFirstAt(t, svc, id, listed)
}

// A never-run job saved before EnabledAt/ScheduleFrom existed counts from the
// scheduler start, and the list shows that same time (cron and interval).
func TestLegacyNeverRunJobCountsFromStartup(t *testing.T) {
	st, svc := firstRunService(t,
		domain.ScheduleJob{ID: "old", Name: "o", Enabled: true, Cron: hourly, SkipDispatch: true, AssistantPrompt: "p"},
		domain.ScheduleJob{ID: "old-iv", Name: "i", Enabled: true, IntervalSec: 3600, SkipDispatch: true, AssistantPrompt: "p"})
	for _, id := range []string{"old", "old-iv"} {
		job, _ := st.ScheduleJob(id)
		job.EnabledAt, job.ScheduleFrom = time.Time{}, time.Time{}
		job.CreatedAt = time.Now().UTC().Add(-50 * time.Minute)
		storeRaw(t, st, job)
	}
	start := time.Now().UTC().Truncate(time.Second)
	setSchedulerStart(t, svc, start)
	next, _ := cronexpr.Next(hourly, start)
	assertListedIsFirstRun(t, st, svc, "old", next)
	assertListedIsFirstRun(t, st, svc, "old-iv", start.Add(time.Hour))
}

// A never-run job that has EnabledAt keeps its anchor across a restart: the
// scheduler start does not push it back, and the list agrees with the timer.
func TestRestartDoesNotMoveANewJobsAnchor(t *testing.T) {
	st, svc := firstRunService(t, domain.ScheduleJob{ID: "iv", Name: "i", Enabled: true, IntervalSec: 3600, SkipDispatch: true, AssistantPrompt: "p"})
	job, _ := st.ScheduleJob("iv")
	setSchedulerStart(t, svc, job.EnabledAt.Add(50*time.Minute))
	assertListedIsFirstRun(t, st, svc, "iv", job.EnabledAt.Add(time.Hour))
}

// Editing the cron resets the anchor even when the job was enabled long ago.
func TestCronEditResetsAnchorOfLongEnabledJob(t *testing.T) {
	st, svc := firstRunService(t, domain.ScheduleJob{ID: "j", Name: "j", Enabled: true, Cron: "0 9 * * *", SkipDispatch: true, AssistantPrompt: "p"})
	longAgo := time.Now().UTC().Add(-72 * time.Hour)
	job, _ := st.ScheduleJob("j")
	job.EnabledAt, job.ScheduleFrom, job.LastRunAt, job.LastStatus = longAgo, longAgo, longAgo, "success"
	storeRaw(t, st, job)
	job, _ = st.ScheduleJob("j")
	job.Cron = hourly
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	job, _ = st.ScheduleJob("j")
	if !job.ScheduleFrom.After(longAgo.Add(time.Hour)) {
		t.Fatalf("cron edit did not move ScheduleFrom: %s", job.ScheduleFrom)
	}
	next, _ := cronexpr.Next(hourly, job.ScheduleFrom)
	assertListedIsFirstRun(t, st, svc, "j", next)
}

func TestManualRunIgnoresSchedule(t *testing.T) {
	_, svc := firstRunService(t, domain.ScheduleJob{ID: "m", Name: "m", Enabled: true, Cron: "0 9 * * *", SkipDispatch: true, AssistantPrompt: "p"})
	got, err := svc.RunNow("m")
	if err != nil || got.LastStatus != "success" {
		t.Fatalf("manual run: %+v %v", got, err)
	}
}

// Right after an upgrade, a legacy never-run job created long ago is never
// listed with a next run in the past, scheduler started here or not.
func TestLegacyJobNextRunIsNeverInThePastAfterStart(t *testing.T) {
	for _, job := range []domain.ScheduleJob{
		{Enabled: true, IntervalSec: 3600, CreatedAt: time.Now().UTC().Add(-30 * 24 * time.Hour)},
		{Enabled: true, Cron: hourly, CreatedAt: time.Now().UTC().Add(-30 * 24 * time.Hour)},
	} {
		next, ok := NextRunAt(job)
		if !ok || next.Before(time.Now().UTC().Add(-time.Minute)) {
			t.Fatalf("%+v: listed next run %s is in the past", job, next)
		}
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
	if next, ok := NextRunAt(job); !ok || !next.Equal(job.LastRunAt.Add(time.Hour)) {
		t.Fatalf("a later run wins: %s %v", next, ok)
	}
	job.LastRunAt = last
	job.Cron = "0 * * * *"
	next, ok := NextRunAt(job)
	if !ok || !next.After(enabled) || next.Sub(enabled) > time.Hour {
		t.Fatalf("cron next = %s ok=%v enabled=%s", next, ok, enabled)
	}
	if jobDue(job, enabled.Add(time.Minute)) {
		t.Fatal("a re-enabled cron job is not due before the slot after it was switched on")
	}
}
