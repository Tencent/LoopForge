package engine

import (
	"testing"

	"agentflow/internal/domain"
)

func declineRetryRun(id, status string, siblings map[string]string) domain.Run {
	wf := domain.WorkflowDefinition{ID: "wf", Nodes: []domain.WorkflowNode{{ID: "a", Type: "agent"}}}
	nodes := map[string]*domain.NodeRun{
		"a": {NodeID: "a", Status: "waiting_approval", RecoveryState: domain.RunRecoveryRetryDecision, Error: "max turns"},
	}
	for nodeID, nodeStatus := range siblings {
		wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: nodeID, Type: "agent"})
		nodes[nodeID] = &domain.NodeRun{NodeID: nodeID, Status: nodeStatus}
	}
	return domain.Run{ID: id, Status: status, WorkflowSnapshot: wf, Nodes: nodes}
}

// Declining a retry on one parallel branch must not fail the run while a
// sibling is still executing or parked on its own gate: the terminal run would
// strand that sibling (its outcome can no longer commit and its gate can no
// longer be approved).
func TestDeclineRetryKeepsRunLiveWhileSiblingActive(t *testing.T) {
	cases := []struct {
		name, runStatus, sibling string
	}{
		{"running sibling", "running", "running"},
		{"sibling waiting for input", "running", "pending_input"},
		{"sibling parked on gate", "waiting", "waiting_approval"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, st := cvEEngine(t)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()
			run := declineRetryRun("decline-sibling", tc.runStatus, map[string]string{"b": tc.sibling})
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.DeclineRetry(run.ID, "a"); err != nil {
				t.Fatal(err)
			}
			got, _ := st.RunState(run.ID)
			if got.Nodes["a"].Status != "failed" || got.Nodes["a"].Error == "" {
				t.Fatalf("declined node = %+v", got.Nodes["a"])
			}
			if got.Status != tc.runStatus || got.Nodes["b"].Status != tc.sibling {
				t.Fatalf("run=%s b=%s, want run=%s b=%s", got.Status, got.Nodes["b"].Status, tc.runStatus, tc.sibling)
			}
			// Once the sibling settles, the ordinary failed-node finish applies.
			got.Nodes["b"].Status = "succeeded"
			if err := st.PutRun(got); err != nil {
				t.Fatal(err)
			}
			e.finishAtReason(run.ID, got.Generation, "failed", "node a failed", finishFailedNode)
			final, _ := st.RunState(run.ID)
			if final.Status != "failed" {
				t.Fatalf("run after sibling settled = %s", final.Status)
			}
		})
	}
}

func TestDeclineRetryFailsRunWithoutActiveSibling(t *testing.T) {
	e, st := cvEEngine(t)
	e.mu.Lock()
	e.executeRuns = false
	e.mu.Unlock()
	run := declineRetryRun("decline-alone", "waiting", map[string]string{"b": "succeeded"})
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := e.DeclineRetry(run.ID, "a"); err != nil {
		t.Fatal(err)
	}
	got, _ := st.RunState(run.ID)
	if got.Status != "failed" || got.Nodes["a"].Status != "failed" || got.Nodes["b"].Status != "succeeded" {
		t.Fatalf("run=%s a=%s b=%s", got.Status, got.Nodes["a"].Status, got.Nodes["b"].Status)
	}
}

func TestDeclineRetryRejectsSettledOrCancellingRun(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		cancel bool
	}{
		{"failed run", "failed", false},
		{"cancelled run", "cancelled", false},
		{"succeeded run", "succeeded", false},
		{"cancel requested", "waiting", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, st := cvEEngine(t)
			e.mu.Lock()
			e.executeRuns = false
			e.mu.Unlock()
			run := declineRetryRun("decline-settled", tc.status, nil)
			run.CancelRequested = tc.cancel
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			if err := e.DeclineRetry(run.ID, "a"); err == nil {
				t.Fatal("decline accepted on a settled or cancelling run")
			}
			got, _ := st.RunState(run.ID)
			if got.Status != tc.status || got.Nodes["a"].Status != "waiting_approval" {
				t.Fatalf("run=%s a=%s changed", got.Status, got.Nodes["a"].Status)
			}
		})
	}
}
