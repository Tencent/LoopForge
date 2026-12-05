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

// TestPausedHumanGateDecisionEligibility pins which paused runs still accept a
// direct gate decision. After the merge with main's stalePauseAtGate (#1846),
// eligibility lives in the approve/reject guards: a pause that parked a
// checkpoint (an interrupted worker) or that rides a cancel, a recovery, or a
// non-waiting run keeps the gate closed, while a stale flag on a run parked at
// an ordinary gate goes through regardless of run kind — main supersedes the
// helper's old workspace/legacy-group exclusions.
func TestPausedHumanGateDecisionEligibility(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*domain.Run)
		allowed bool
	}{
		{"workspace", func(r *domain.Run) { r.Kind = domain.RunKindWorkspace }, true},
		{"legacy group", func(r *domain.Run) { r.WorkflowSnapshot.CollaborationMode = "group" }, true},
		{"cancel", func(r *domain.Run) { r.CancelRequested = true }, false},
		{"technical recovery", func(r *domain.Run) { r.Nodes["check"].RecoveryState = domain.RunRecoveryMissingResult }, false},
		{"retry decision", func(r *domain.Run) { r.Nodes["check"].RecoveryState = domain.RunRecoveryRetryDecision }, false},
		{"interrupted worker", func(r *domain.Run) {
			r.Nodes["other"] = &domain.NodeRun{NodeID: "other", Status: "waiting_approval", Activity: "用户暂停"}
		}, false},
		{"worker still stopping", func(r *domain.Run) { r.Nodes["other"] = &domain.NodeRun{NodeID: "other", Status: "running"} }, false},
		{"ended", func(r *domain.Run) { r.Status = "succeeded" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, store := newRecoveryEngine(t)
			e.executeRuns = false
			workflow := domain.WorkflowDefinition{ID: "review", Name: "Review", Nodes: []domain.WorkflowNode{
				{ID: "draft", Type: "approval"}, {ID: "check", Type: "approval", RejectTo: "draft"}, {ID: "ship", Type: "approval"},
			}, Edges: []domain.WorkflowEdge{{Source: "draft", Target: "check"}, {Source: "check", Target: "ship"}}}
			if err := store.PutWorkflow(workflow); err != nil {
				t.Fatal(err)
			}
			run := domain.Run{ID: "gate-" + tc.name, WorkflowID: workflow.ID, WorkflowSnapshot: workflow, Status: "waiting", PauseRequested: true,
				Nodes: map[string]*domain.NodeRun{"draft": {NodeID: "draft", Status: "succeeded"}, "check": {NodeID: "check", Status: "waiting_approval", Attempt: 1}, "ship": {NodeID: "ship", Status: "pending"}}}
			tc.change(&run)
			if err := store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			err := e.Approve(run.ID, "check", "请复核金额", NodeExpectation{NodeID: "check", Status: "waiting_approval", Attempt: 1})
			if tc.allowed && err != nil {
				t.Fatalf("expected the gate decision to go through, got %v", err)
			}
			if !tc.allowed && err == nil {
				t.Fatal("expected a blocked gate decision")
			}
			if !tc.allowed {
				return
			}
			got, _ := store.RunState(run.ID)
			if got.PauseRequested || got.Status != "running" {
				t.Fatalf("gate decision left control: status=%s paused=%t", got.Status, got.PauseRequested)
			}
		})
	}
}
