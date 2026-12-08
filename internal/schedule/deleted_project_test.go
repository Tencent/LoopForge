package schedule

import (
	"errors"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

// Deleting a project stops its schedules: neither the timer nor a manual run
// may dispatch work into a project nobody can see until it is restored.
func TestDeletedProjectJobsDoNotRun(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "gone", Name: "Gone"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "todo", ProjectID: "gone", Status: "todo"}); err != nil {
		t.Fatal(err)
	}
	job := domain.ScheduleJob{ID: "job", ProjectID: "gone", WorkflowID: "wf", Enabled: true, IntervalSec: 60}
	if err := st.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.SetProjectArchived("gone", &now, 0); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	dispatched := 0
	svc := New(st, tracker.NewService(), func(domain.ScheduleJob, domain.Issue, string) error {
		mu.Lock()
		dispatched++
		mu.Unlock()
		return nil
	})

	svc.runDueJobsAt(now.Add(time.Hour))
	if _, err := svc.RunNow(job.ID); !errors.Is(err, ErrProjectDeleted) {
		t.Fatalf("manual run of a deleted project's job: err=%v", err)
	}
	if _, err := svc.StartNow(job.ID); !errors.Is(err, ErrProjectDeleted) {
		t.Fatalf("start of a deleted project's job: err=%v", err)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if dispatched != 0 {
		mu.Unlock()
		t.Fatalf("deleted project dispatched %d issues", dispatched)
	}
	mu.Unlock()
	if stored, _ := st.ScheduleJob(job.ID); stored.LastStatus == "running" || !stored.LastRunAt.IsZero() {
		t.Fatalf("skipped job must keep its state: %+v", stored)
	}

	if err := st.SetProjectArchived("gone", nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunNow(job.ID); err != nil {
		t.Fatalf("restored project's job must run: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if dispatched != 1 {
		t.Fatalf("restored project dispatched %d issues", dispatched)
	}
}
