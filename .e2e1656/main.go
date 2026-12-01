package main

import (
	"fmt"
	"time"

	"agentflow/internal/cronexpr"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/schedule"
	"agentflow/internal/tracker"
)

func main() {
	st, err := repo.OpenTest()
	if err != nil {
		panic(err)
	}
	defer st.Close()
	created := time.Date(2026, 12, 2, 14, 42, 56, 0, time.UTC)
	const cron = "45 23 2 12 *"
	first, err := cronexpr.Next(cron, created)
	if err != nil {
		panic(err)
	}
	fmt.Printf("created=%s firstOccurrence=%s\n", created.Format(time.RFC3339), first.Format(time.RFC3339))
	svc := schedule.New(st, tracker.NewService(), nil)
	tick := func(name string, now time.Time) {
		before, _ := st.ScheduleJob("job-cron")
		svc.RunDueJobs(now)
		after, _ := st.ScheduleJob("job-cron")
		started := !after.LastRunAt.IsZero() && after.LastRunAt.After(before.LastRunAt) || (!before.LastRunAt.IsZero() && !after.LastRunAt.Equal(before.LastRunAt))
		fmt.Printf("%-28s firstRunLater=%v started=%v\n", name, after.LastRunAt.After(first), started)
		// reset to a never-run job for the next independent scenario
		job := after
		job.LastRunAt = time.Time{}
		job.LastStatus = ""
		_ = st.PutScheduleJob(job)
	}
	_ = st.PutScheduleJob(domain.ScheduleJob{ID: "job-cron", Name: "probe", Cron: cron, Enabled: true})
	tick("next tick after saving", created.Add(17*time.Second))
	tick("1h before first occurrence", first.Add(-time.Hour))
	tick("at first occurrence +5s", first.Add(5*time.Second))
}
