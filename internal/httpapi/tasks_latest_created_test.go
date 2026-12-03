package httpapi

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// A requirement's status follows its newest task. Tasks created in the same
// millisecond (the realistic case: dispatch creates the task and its run
// together) must be ordered by creation sequence, not by ID text: the
// "primary" lane sorts after a lane whose random suffix starts with a digit,
// which used to hand the issue back to an older, settled task and flip it from
// 进行中 back to 已完成 while the new run was still working.
func TestLatestTaskByIssueSameMillisecondPrefersNewestCreation(t *testing.T) {
	at := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	tasks := []domain.Task{
		{ID: "task-primary-new", IssueID: "issue-1", Status: "running", CreatedAt: at.Add(time.Millisecond)},
		{ID: "task-9z-old", IssueID: "issue-1", Status: "completed", CreatedAt: at},
	}
	if got := latestTaskByIssue(tasks)["issue-1"].ID; got != "task-primary-new" {
		t.Fatalf("latest = %q, want the task created last (task-primary-new)", got)
	}
	// Creation time alone decides; a lexicographically larger ID is not newer.
	older := []domain.Task{
		{ID: "task-9z-old", IssueID: "issue-1", Status: "completed", CreatedAt: at},
		{ID: "task-primary-new", IssueID: "issue-1", Status: "running", CreatedAt: at},
	}
	if got := latestTaskByIssue(older)["issue-1"].ID; got != "task-9z-old" {
		t.Fatalf("latest = %q, want the task created first to stay latest (task-9z-old)", got)
	}
}

// syncTasks derives the issue status from that latest task: dispatching a new
// LOOP on a delivered requirement must show it as 进行中 again.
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
		{ID: "task-9z-old", IssueID: "rerun-issue", RunID: "run-old", Status: "completed", CreatedAt: at},
		{ID: "task-primary-new", IssueID: "rerun-issue", RunID: "run-new", Status: "running", CreatedAt: at},
	} {
		if err := s.PutTask(task); err != nil {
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
