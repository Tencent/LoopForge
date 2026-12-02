package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestPausedHumanGateDecisions(t *testing.T) {
	for _, action := range []string{"approve", "reject"} {
		t.Run(action, func(t *testing.T) {
			e, store := newRecoveryEngine(t)
			e.executeRuns = false
			workflow := domain.WorkflowDefinition{ID: "review", Nodes: []domain.WorkflowNode{
				{ID: "draft", Type: "approval"}, {ID: "check", Type: "approval", RejectTo: "draft"}, {ID: "ship", Type: "approval"},
			}, Edges: []domain.WorkflowEdge{{Source: "draft", Target: "check"}, {Source: "check", Target: "ship"}}}
			run := domain.Run{ID: "gate", WorkflowID: workflow.ID, WorkflowSnapshot: workflow, Status: "waiting", PauseRequested: true,
				Nodes: map[string]*domain.NodeRun{"draft": {NodeID: "draft", Status: "succeeded"}, "check": {NodeID: "check", Status: "waiting_approval", Activity: "等待人工确认", Attempt: 1}, "ship": {NodeID: "ship", Status: "pending"}}}
			if err := store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			decide := func() error {
				expected := NodeExpectation{NodeID: "check", Status: "waiting_approval", Attempt: 1}
				if action == "approve" {
					return e.Approve(run.ID, "check", "请复核金额", expected)
				}
				return e.Reject(run.ID, domain.RejectRequest{NodeID: "check", Context: "请复核金额", Reason: "金额待核"}, expected)
			}
			if err := decide(); err != nil {
				t.Fatal(err)
			}
			if err := decide(); err == nil {
				t.Fatal("a stale decision was accepted twice")
			}
			got, _ := store.RunState(run.ID)
			if got.PauseRequested || got.CancelRequested || got.Status != "running" {
				t.Fatalf("run control: status=%s paused=%t cancelled=%t", got.Status, got.PauseRequested, got.CancelRequested)
			}
			if action == "approve" {
				if got.Nodes["check"].Status != "succeeded" || got.Nodes["draft"].Status != "succeeded" || got.Nodes["ship"].Status != "pending" {
					t.Fatalf("approved nodes: %+v", got.Nodes)
				}
			} else if got.Nodes["check"].Status != "pending" || got.Nodes["draft"].Status != "pending" || got.Nodes["draft"].ReworkCount != 1 || !strings.Contains(got.Nodes["draft"].Feedback, "请复核金额") {
				t.Fatalf("rejected nodes: %+v", got.Nodes)
			}
		})
	}
}

func TestPausedHumanGateDecisionEligibility(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*domain.Run)
	}{
		{"workspace", func(r *domain.Run) { r.Kind = domain.RunKindWorkspace }},
		{"legacy group", func(r *domain.Run) { r.WorkflowSnapshot.CollaborationMode = "group" }},
		{"cancel", func(r *domain.Run) { r.CancelRequested = true }},
		{"technical recovery", func(r *domain.Run) { r.Nodes["check"].RecoveryState = domain.RunRecoveryMissingResult }},
		{"retry decision", func(r *domain.Run) { r.Nodes["check"].RecoveryState = domain.RunRecoveryRetryDecision }},
		{"interrupted worker", func(r *domain.Run) {
			r.Nodes["other"] = &domain.NodeRun{Status: "waiting_approval", Activity: "用户暂停"}
		}},
		{"worker still stopping", func(r *domain.Run) { r.Nodes["other"] = &domain.NodeRun{Status: "running"} }},
		{"ended", func(r *domain.Run) { r.Status = "succeeded" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := domain.Run{Status: "waiting", PauseRequested: true, Nodes: map[string]*domain.NodeRun{"check": {Status: "waiting_approval"}}}
			tc.change(&run)
			if pausedHumanGate(run, run.Nodes["check"]) {
				t.Fatal("expected a blocked gate decision")
			}
		})
	}
}
