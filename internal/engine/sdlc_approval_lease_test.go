package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestSDLCResumeAfterApprovalSchedulerReleasesLease(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, runtime.NewManager(t.TempDir()))
	wf := domain.WorkflowDefinition{ID: "approval-lease-wf", Name: "Approval", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "approve", Type: "approval"}}}
	r := domain.Run{ID: "approval-lease-window", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "running", Nodes: map[string]*domain.NodeRun{"approve": {NodeID: "approve", Status: "succeeded", Attempt: 1}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	owned, err := e.acquireLease(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRunLease(r.ID, owned.OwnerInstanceID, owned.Generation); err != nil {
		t.Fatal(err)
	}
	// A control decision was persisted but its old scheduler has just released
	// the slot and lease. The retry callback must acquire a new generation.
	e.resumeAfterSchedulerRelease(r.ID)
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		current, ok := s.RunProgress(r.ID)
		if ok && current.Status == "succeeded" {
			if current.Generation <= owned.Generation {
				t.Fatal("generation was not advanced")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	current, _ := s.RunState(r.ID)
	t.Fatalf("approved run stuck: status=%s owner=%q", current.Status, current.OwnerInstanceID)
}

func TestSDLCSchedulerMustNotParkAfterApproval(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, runtime.NewManager(t.TempDir()))
	wf := domain.WorkflowDefinition{ID: "park-after-approval", Name: "Approval", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "approve", Type: "approval"}}}
	r := domain.Run{ID: "park-race", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "running", Nodes: map[string]*domain.NodeRun{"approve": {NodeID: "approve", Status: "waiting_approval", Attempt: 1}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	owned, err := e.acquireLease(r)
	if err != nil {
		t.Fatal(err)
	}
	// Model an approval committed after the scheduler read its old waiting snapshot.
	e.updateRun(r.ID, func(current *domain.Run) { current.Nodes["approve"].Status = "succeeded" })
	if e.parkRunForApproval(r.ID, owned.Generation, wf) {
		t.Fatal("stale snapshot parked an approved run")
	}
	current, _ := s.RunProgress(r.ID)
	if current.Status != "running" || current.Nodes["approve"].Status != "succeeded" {
		t.Fatal("approval was overwritten")
	}
}
