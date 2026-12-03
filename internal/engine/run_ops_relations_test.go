package engine

import (
	"testing"

	"agentflow/internal/domain"
)

// Approving a gate sends the run back to running; the requirement and its
// task must follow it back to 进行中 instead of keeping the status the run had
// while it waited at the gate (评审中 in_review / 待处理 todo).
func TestApproveRestoresIssueInProgress(t *testing.T) {
	e, _ := cvEEngine(t)
	e.executeRuns = false
	wf := domain.WorkflowDefinition{ID: "relations-wf", Nodes: []domain.WorkflowNode{
		{ID: "gate", Type: "approval"},
		{ID: "after", Type: "script"},
	}, Edges: []domain.WorkflowEdge{{Source: "gate", Target: "after"}}}
	for _, issueStatus := range []string{"in_review", "todo"} {
		issueID, taskID, runID := "issue-"+issueStatus, "task-"+issueStatus, "run-"+issueStatus
		if err := e.repo.PutIssue(domain.Issue{ID: issueID, ProjectID: "platform", Title: issueStatus, Status: issueStatus, LatestTaskID: taskID}); err != nil {
			t.Fatal(err)
		}
		if err := e.repo.PutTask(domain.Task{ID: taskID, IssueID: issueID, RunID: runID, Status: "completed"}); err != nil {
			t.Fatal(err)
		}
		cvEPutRun(t, e, domain.Run{
			ID: runID, Status: "waiting", WorkflowSnapshot: wf,
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", IssueID: issueID, TaskID: taskID},
			Nodes: map[string]*domain.NodeRun{
				"gate":  {NodeID: "gate", Status: "waiting_approval", Attempt: 1},
				"after": {NodeID: "after", Status: "pending"},
			},
		})
		if err := e.ApproveAs(runID, "gate", "looks good", 0); err != nil {
			t.Fatalf("%s: approve: %v", issueStatus, err)
		}
		issue, _ := e.repo.Issue(issueID)
		task, _ := e.repo.Task(taskID)
		if issue.Status != "in_progress" {
			t.Fatalf("issue %s stayed %q after approval, want in_progress", issueID, issue.Status)
		}
		if task.Status != "running" {
			t.Fatalf("task %s stayed %q after approval, want running", taskID, task.Status)
		}
	}
}
