package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A requirement's status follows its newest task. A strictly later CreatedAt
// wins outright; an exact tie must not depend on the order the store happened
// to return rows in (payloadList has no ORDER BY and the sort in
// TasksRepo.Tasks is not stable): the live lane outranks a settled one so a
// re-dispatched requirement stays 进行中, and ID text never decides recency
// (a "task-<unixnano>" rerun lane sorts before a "task-primary-<hash>" one).
func TestLatestTaskByIssueSameMillisecondPrefersNewestCreation(t *testing.T) {
	at := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	tasks := []domain.Task{
		{ID: "task-primary-new", IssueID: "issue-1", Status: "running", CreatedAt: at.Add(time.Millisecond)},
		{ID: "task-9z-old", IssueID: "issue-1", Status: "completed", CreatedAt: at},
	}
	if got := latestTaskByIssue(tasks)["issue-1"].ID; got != "task-primary-new" {
		t.Fatalf("latest = %q, want the task created last (task-primary-new)", got)
	}
	// An exact tie with either lane first in the slice: the live lane wins,
	// whatever order the store returned rows in.
	ahead := []domain.Task{
		{ID: "task-9z-old", IssueID: "issue-1", Status: "completed", CreatedAt: at},
		{ID: "task-primary-new", IssueID: "issue-1", Status: "running", CreatedAt: at},
	}
	behind := []domain.Task{
		{ID: "task-primary-new", IssueID: "issue-1", Status: "running", CreatedAt: at},
		{ID: "task-9z-old", IssueID: "issue-1", Status: "completed", CreatedAt: at},
	}
	for _, tasks := range [][]domain.Task{ahead, behind} {
		if got := latestTaskByIssue(tasks)["issue-1"].ID; got != "task-primary-new" {
			t.Fatalf("latest = %q, want the live lane (task-primary-new) on an exact tie", got)
		}
	}
	// Two live lanes on an exact tie: the ID keeps the choice stable; it is a
	// deterministic tiebreak, not a creation signal.
	live := []domain.Task{
		{ID: "task-primary-a", IssueID: "issue-2", Status: "running", CreatedAt: at},
		{ID: "task-primary-b", IssueID: "issue-2", Status: "queued", CreatedAt: at},
	}
	if got := latestTaskByIssue(live)["issue-2"].ID; got != "task-primary-b" {
		t.Fatalf("latest = %q, want task-primary-b (stable ID choice between two live lanes)", got)
	}
	// Two settled lanes on an exact tie: same stable ID choice.
	settled := []domain.Task{
		{ID: "task-primary-b", IssueID: "issue-3", Status: "completed", CreatedAt: at},
		{ID: "task-primary-a", IssueID: "issue-3", Status: "failed", CreatedAt: at},
	}
	if got := latestTaskByIssue(settled)["issue-3"].ID; got != "task-primary-b" {
		t.Fatalf("latest = %q, want task-primary-b (stable ID choice between two settled lanes)", got)
	}
}

// forceTaskTimes rewrites a task row's timestamps in place. PutTask re-stamps
// CreatedAt on insert (a row's stored time is always time.Now()), so building
// two lanes with the exact same instant needs a direct row rewrite.
func forceTaskTimes(s *repo.Store, id string, at time.Time) error {
	task, ok := s.Task(id)
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	task.CreatedAt, task.UpdatedAt = at, at
	payload, err := json.Marshal(task)
	if err != nil {
		return err
	}
	return s.DB.Table("tasks").Where("id = ?", id).Updates(map[string]any{
		"payload": payload, "created_at": at, "updated_at": at,
	}).Error
}

// syncTasks derives the issue status from that latest task: dispatching a new
// LOOP on a delivered requirement must show it as 进行中 again, even when both
// lanes carry the exact same instant and the settled lane comes first from the
// store.
func TestSyncTasksRestoresInProgressForNewerLane(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	at := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	if err := s.PutIssue(domain.Issue{ID: "rerun-issue", ProjectID: "platform", Title: "rerun", Status: "done", LatestTaskID: "task-9z-old"}); err != nil {
		t.Fatal(err)
	}
	for _, task := range []domain.Task{
		{ID: "task-9z-old", IssueID: "rerun-issue", RunID: "run-old", Status: "completed"},
		{ID: "task-primary-new", IssueID: "rerun-issue", RunID: "run-new", Status: "running"},
	} {
		if err := s.PutTask(task); err != nil {
			t.Fatal(err)
		}
	}
	// PutTask stamps each insert with its own time.Now(); rewrite both rows to
	// the same instant so the lanes really tie, the settled lane written first
	// (the order the store may return them in).
	for _, id := range []string{"task-9z-old", "task-primary-new"} {
		if err := forceTaskTimes(s, id, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, run := range []domain.Run{
		{ID: "run-old", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{"n": {NodeID: "n", Status: "succeeded"}}},
		{ID: "run-new", Status: "running", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{"n": {NodeID: "n", Status: "running"}}},
	} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	h := &tasksHandlers{deps: &deps{repo: s}}
	h.syncTasks()
	issue, ok := s.Issue("rerun-issue")
	if !ok {
		t.Fatal("issue disappeared")
	}
	if issue.LatestTaskID != "task-primary-new" || issue.Status != "in_progress" {
		t.Fatalf("issue = %q/%q, want task-primary-new/in_progress", issue.LatestTaskID, issue.Status)
	}
}

// A lane queued behind the executor limit has its task but its run has not
// started; the requirement must already show 进行中 instead of the status of
// the settled lane it ran before.
func TestQueuedLaneKeepsRequirementInProgress(t *testing.T) {
	if got := issueStatusFromLatestTask(domain.Issue{Status: "done"}, "queued"); got != "in_progress" {
		t.Fatalf("queued lane status = %q, want in_progress", got)
	}
	if got := issueStatusFromLatestTask(domain.Issue{Status: "todo"}, "dispatched"); got != "in_progress" {
		t.Fatalf("dispatched lane status = %q, want in_progress", got)
	}
}
