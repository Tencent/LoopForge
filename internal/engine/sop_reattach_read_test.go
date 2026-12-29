package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"gorm.io/gorm"
)

func TestSOPReattachAfterTransientChildRead(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := New(s, runtime.NewManager(t.TempDir()))
	e.ConfigureExecution("test", "", 0, false)
	workflow := domain.WorkflowDefinition{
		ID: "review", Name: "Review", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{{ID: "check", Type: "approval"}},
	}
	if err := s.PutWorkflow(workflow); err != nil {
		t.Fatal(err)
	}
	invoke := domain.WorkflowNode{ID: "call", Type: "sop", SOPWorkflowID: workflow.ID, MaxAttempts: 2}
	parent := domain.Run{
		ID: "root", WorkflowID: "deploy", Status: "running",
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "deploy", Nodes: []domain.WorkflowNode{invoke}},
		Nodes: map[string]*domain.NodeRun{
			"call": {NodeID: "call", Status: "running", Attempt: 1, ChildRunID: "original"},
		},
	}
	child := domain.Run{
		ID: "original", Status: "succeeded", WorkflowID: workflow.ID, WorkflowSnapshot: workflow,
		ExecutionContext: domain.TelemetryContext{ParentRunID: parent.ID, ParentNodeID: invoke.ID},
		Nodes:            map[string]*domain.NodeRun{"check": {NodeID: "check", Status: "succeeded", Attempt: 1}},
	}
	for _, run := range []domain.Run{parent, child} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	fault := false
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:child_reattach", func(q *gorm.DB) {
		if !fault && q.Statement.Table == "runs" && len(q.Statement.Vars) > 0 && q.Statement.Vars[0] == child.ID {
			fault = true
			q.AddError(errors.New("temporary read error"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	e.executeSOPNode(ctx, parent.ID, parent.WorkflowSnapshot, invoke, 1, 0)
	got, ok := s.RunState(parent.ID)
	if !ok || !fault {
		t.Fatalf("parent found=%v, fault injected=%v", ok, fault)
	}
	step := got.Nodes[invoke.ID]
	if step.Status != "succeeded" || step.ChildRunID != child.ID || childRunsOf(s, parent.ID) != 1 {
		t.Fatalf("after transient read: status=%q child=%q runs=%d err=%q", step.Status, step.ChildRunID, childRunsOf(s, parent.ID), step.Error)
	}
}
