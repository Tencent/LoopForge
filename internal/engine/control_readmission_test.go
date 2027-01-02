package engine

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"gorm.io/gorm"
)

func TestControlDecisionPreservesFailedReadmission(t *testing.T) {
	for _, action := range []string{"pass", "retry", "reject"} {
		for _, failure := range []string{"parent", "cancel"} {
			t.Run(action+"/"+failure, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					checkFailedControlDecision(t, action, failure)
				})
			})
		}
	}
}

func checkFailedControlDecision(t *testing.T, action, failure string) {
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("api", "api", time.Minute, false)
	step := domain.WorkflowNode{ID: "work", Type: "script"}
	node := &domain.NodeRun{NodeID: step.ID, Status: "waiting_approval", Activity: "paused by user"}
	if action != "pass" {
		step.Type, step.SOPWorkflowID = "sop", "sub"
		node.ChildRunID = "child"
	}
	wf := domain.WorkflowDefinition{ID: "wf", Nodes: []domain.WorkflowNode{step}}
	r := domain.Run{
		ID: "run", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "waiting", PauseRequested: true,
		ExecutionContext: domain.TelemetryContext{IssueID: "issue", TaskID: "task"},
		Nodes:            map[string]*domain.NodeRun{step.ID: node},
	}
	if failure == "parent" {
		r.ExecutionContext.ParentRunID = "parent"
		if err := s.PutRun(domain.Run{ID: "parent", WorkflowID: "parent", Status: "succeeded"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutIssue(domain.Issue{ID: "issue", Title: "Review", Status: "open"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTask(domain.Task{ID: "task", RunID: r.ID, IssueID: "issue", Status: "waiting"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if node.ChildRunID != "" {
		child := domain.Run{ID: node.ChildRunID, WorkflowID: step.SOPWorkflowID, Status: "waiting",
			ExecutionContext: domain.TelemetryContext{ParentRunID: r.ID, ParentNodeID: step.ID}}
		if err := s.PutRun(child); err != nil {
			t.Fatal(err)
		}
	}
	if failure == "cancel" {
		// Cancel after the decision has loaded its snapshot, before it commits.
		issued := false
		if err := s.DB.Callback().Query().After("gorm:query").Register("test:cancel_before_decision", func(db *gorm.DB) {
			if !issued && db.Statement.Table == "run_artifacts" && db.Error == nil {
				issued = true
				if _, err := s.RequestRunCancel(r.ID); err != nil {
					t.Fatal(err)
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	switch action {
	case "pass":
		err = e.Pass(r.ID, "work", "")
	case "retry":
		err = e.Retry(r.ID, "work", "", "")
	case "reject":
		err = e.Reject(r.ID, domain.RejectRequest{NodeID: "work", TargetID: "work"})
	}
	if failure == "parent" && (err == nil || !strings.Contains(err.Error(), "父流程")) {
		t.Fatalf("expected parent admission rejection, got %v", err)
	}
	if failure == "cancel" && !errors.Is(err, repo.ErrRunDecisionStale) {
		t.Errorf("decision ignored a concurrent cancellation: %v", err)
	}
	// Let asynchronous cancellation of discarded children finish.
	synctest.Wait()
	got, ok := s.RunState(r.ID)
	if !ok || got.Status != "waiting" || got.PauseRequested != (failure == "parent") ||
		got.CancelRequested != (failure == "cancel") || got.Nodes["work"].Status != "waiting_approval" || got.Nodes["work"].ChildRunID != node.ChildRunID {
		t.Errorf("decision changed checkpoint: status=%s pause=%v cancel=%v", got.Status, got.PauseRequested, got.CancelRequested)
	}
	if issue, ok := s.Issue("issue"); !ok || issue.Status != "open" {
		t.Errorf("decision changed issue to %q", issue.Status)
	}
	if task, ok := s.Task("task"); !ok || task.Status != "waiting" {
		t.Errorf("decision changed task to %q", task.Status)
	}
	if node.ChildRunID != "" {
		if child, ok := s.RunState(node.ChildRunID); !ok || child.Status != "waiting" || child.CancelRequested {
			t.Errorf("decision cancelled attached child: status=%s cancel=%v", child.Status, child.CancelRequested)
		}
	}
}
