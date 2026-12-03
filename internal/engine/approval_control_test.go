package engine

import (
	"testing"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

func TestTerminalApprovalRejectionChecksCurrentNodeState(t *testing.T) {
	e, _ := cvEEngine(t)
	e.executeRuns = false
	for _, tc := range []struct {
		name         string
		status       string
		recovery     string
		paused       bool
		target       string
		expect       []NodeExpectation
		wantKind     apperr.Kind
		wantRejected bool
	}{
		{name: "parallel run", status: "running", wantRejected: true},
		{name: "paused workflow", status: "waiting", paused: true, wantKind: apperr.Conflict},
		{name: "retry decision", status: "waiting", recovery: domain.RunRecoveryRetryDecision, wantKind: apperr.Conflict},
		{name: "technical recovery", status: "waiting", recovery: domain.RunRecoveryMissingResult, wantKind: apperr.Conflict},
		{name: "both terminal rejection and rework", status: "waiting", target: "done", wantKind: apperr.Invalid},
		{name: "expired attempt", status: "waiting", expect: []NodeExpectation{{NodeID: "gate", Status: "waiting_approval", Attempt: 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := domain.Run{
				ID: "terminate-" + tc.name, Status: tc.status, PauseRequested: tc.paused,
				Nodes: map[string]*domain.NodeRun{
					"gate": {NodeID: "gate", Status: "waiting_approval", Attempt: 2, RecoveryState: tc.recovery},
					"done": {NodeID: "done", Status: "succeeded"},
					"work": {NodeID: "work", Status: "running"},
					"wait": {NodeID: "wait", Status: "pending_input"},
					"next": {NodeID: "next", Status: "pending"},
				},
			}
			cvEPutRun(t, e, run)
			req := domain.RejectRequest{NodeID: "gate", EndRun: true, TargetID: tc.target}
			err := e.RejectAs(run.ID, req, 0, tc.expect...)
			got, ok := e.repo.RunState(run.ID)
			if !ok {
				t.Fatal("run disappeared")
			}
			if tc.wantRejected {
				if err != nil || got.Status != "failed" || got.Nodes["gate"].Status != "failed" ||
					got.Nodes["gate"].FinishedAt.IsZero() || got.Nodes["done"].Status != "succeeded" {
					t.Fatalf("terminal decision did not settle the graph: %v %+v", err, got)
				}
				for _, id := range []string{"work", "wait", "next"} {
					if got.Nodes[id].Status != "cancelled" || got.Nodes[id].FinishedAt.IsZero() {
						t.Errorf("parallel or downstream step %s was left active", id)
					}
				}
				if duplicate := e.RejectAs(run.ID, req, 0); duplicate == nil {
					t.Fatal("a second decision was accepted after the run ended")
				}
				return
			}
			if err == nil || got.Status != tc.status || got.Nodes["gate"].Status != "waiting_approval" {
				t.Fatalf("guarded rejection changed the run: %v %+v", err, got)
			}
			if tc.wantKind != 0 {
				if appErr, ok := apperr.As(err); !ok || appErr.Kind != tc.wantKind {
					t.Fatalf("expected application error kind %v, got %v", tc.wantKind, err)
				}
			}
		})
	}
	if err := e.RejectAs("missing-run", domain.RejectRequest{NodeID: "gate", EndRun: true}, 0); err == nil {
		t.Fatal("rejection of a deleted run succeeded")
	}
}
