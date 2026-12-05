package httpapi

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A lane that waited behind the executor limit carries a task row written
// after a re-dispatched lane that already settled, so its CreatedAt is
// strictly later than the settled lane's: the sync must keep the requirement
// on the lane that is still working instead of settling it on the older one.
func TestSyncTasksKeepsQueuedLaneOverLaterWrittenSettledLane(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutIssue(domain.Issue{ID: "queued-lane-issue", ProjectID: "platform", Title: "Queued", Status: "in_progress", LatestTaskID: "task-queued"}); err != nil {
		t.Fatal(err)
	}
	for _, run := range []domain.Run{
		{ID: "queued-lane-run", Status: "queued", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{}},
		{ID: "settled-lane-run", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{"n": {NodeID: "n", Status: "succeeded"}}},
	} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 3, 11, 49, 40, 0, time.UTC)
	for _, task := range []domain.Task{
		{ID: "task-queued", IssueID: "queued-lane-issue", RunID: "queued-lane-run", Status: "running"},
		{ID: "task-settled", IssueID: "queued-lane-issue", RunID: "settled-lane-run", Status: "running"},
	} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := forceTaskTimes(s, "task-queued", at); err != nil {
		t.Fatal(err)
	}
	if err := forceTaskTimes(s, "task-settled", at.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	h := &tasksHandlers{deps: &deps{repo: s}}
	h.syncTasks()
	issue, ok := s.Issue("queued-lane-issue")
	if !ok {
		t.Fatal("issue disappeared")
	}
	if issue.LatestTaskID != "task-queued" || issue.Status != "in_progress" {
		t.Fatalf("issue = %q/%q, want task-queued/in_progress while its lane is queued", issue.LatestTaskID, issue.Status)
	}
}

// The override keeps a live lane when the instant-based choice settled the
// requirement, and leaves the choice alone when it already points at a live
// lane or when every lane of the requirement is settled.
func TestKeepLiveLanes(t *testing.T) {
	at := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	tasks := []domain.Task{
		{ID: "a-settled-later", IssueID: "a", Status: "completed", CreatedAt: at.Add(time.Second)},
		{ID: "a-running", IssueID: "a", Status: "running", CreatedAt: at},
		// b: the newer lane is already running, an older one still waits in
		// the queue (the engine has not started it) and the choice settled on
		// neither.
		{ID: "b-older-settled", IssueID: "b", Status: "completed", CreatedAt: at.Add(-3 * time.Second)},
		{ID: "b-queued", IssueID: "b", Status: "queued", CreatedAt: at.Add(-2 * time.Second)},
		{ID: "b-running", IssueID: "b", Status: "running", CreatedAt: at},
		{ID: "c-settled", IssueID: "c", Status: "completed", CreatedAt: at},
		{ID: "c-failed", IssueID: "c", Status: "failed", CreatedAt: at.Add(-time.Second)},
		{ID: "d-live", IssueID: "d", Status: "running", CreatedAt: at},
		{ID: "d-settled", IssueID: "d", Status: "completed", CreatedAt: at.Add(-time.Second)},
	}
	got := keepLiveLanes(tasks, latestTaskByIssue(tasks))
	if task, ok := got["a"]; !ok || task.ID != "a-running" {
		t.Fatalf("a = %+v, want a-running (settled lane written later)", task)
	}
	if _, ok := got["b"]; ok {
		t.Fatalf("b already points at a live lane, got %+v", got["b"])
	}
	// Two live lanes: a fresh queueing lane outranks an older settled choice.
	if task, ok := keepLiveLanes([]domain.Task{
		{ID: "e-settled-later", IssueID: "e", Status: "completed", CreatedAt: at.Add(2 * time.Second)},
		{ID: "e-running", IssueID: "e", Status: "running", CreatedAt: at},
		{ID: "e-queued", IssueID: "e", Status: "queued", CreatedAt: at.Add(-time.Second)},
	}, map[string]domain.Task{"e": {ID: "e-settled-later", IssueID: "e", Status: "completed"}})["e"]; !ok || task.ID != "e-queued" {
		t.Fatalf("e = %+v, want e-queued (a queueing lane outranks a running one)", task)
	}
	if _, ok := got["c"]; ok {
		t.Fatalf("c must keep its settled choice, got %+v", got["c"])
	}
	if _, ok := got["d"]; ok {
		t.Fatalf("d already points at a live lane, got %+v", got["d"])
	}
}
