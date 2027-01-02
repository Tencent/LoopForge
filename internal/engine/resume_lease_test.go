package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func pausedLeaseRun(status string) domain.Run {
	wf := domain.WorkflowDefinition{ID: "resume", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "work", Type: "command", Command: "true"},
	}}
	return domain.Run{
		ID: "paused", WorkflowID: wf.ID, WorkflowSnapshot: wf,
		Status: "waiting", PauseRequested: true, Generation: 1,
		Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: status, Activity: "paused by user"}},
	}
}

func TestResumePausedPreservesConcurrentDecision(t *testing.T) {
	for _, tc := range []struct{ status, decision string }{
		{"succeeded", "cancel"},
		{"succeeded", "resume"},
		{"waiting_approval", "cancel"},
		{"waiting_approval", "resume"},
		{"waiting_approval", "pass"},
		{"waiting_approval", "new attempt"},
		{"waiting_approval", "takeover"},
		{"succeeded", "renewal"},
	} {
		t.Run(tc.status+"/"+tc.decision, func(t *testing.T) {
			worker, s := newRecoveryEngine(t)
			api := New(s, worker.sandboxes)
			api.ConfigureExecution("api", "api", time.Minute, false)
			r := pausedLeaseRun(tc.status)
			if tc.decision == "renewal" {
				r.OwnerInstanceID, r.LeaseUntil = "other", time.Now().UTC().Add(time.Minute)
			}
			if err := s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			var expected []NodeExpectation
			if tc.decision == "new attempt" {
				expected = []NodeExpectation{{NodeID: "work", Status: tc.status}}
			}
			// Interleave a control-plane write after the worker's full snapshot.
			var winner domain.Run
			var decisionErr error
			issued := false
			if err := s.DB.Callback().Query().After("gorm:query").Register("test:decide_before_resume", func(db *gorm.DB) {
				if issued || db.Statement.Table != "run_artifacts" || db.Error != nil {
					return
				}
				issued = true
				switch tc.decision {
				case "cancel":
					_, decisionErr = s.RequestRunCancel(r.ID)
				case "resume":
					decisionErr = api.ResumePaused(r.ID, "")
				case "pass":
					decisionErr = api.Pass(r.ID, "work", "")
				case "takeover":
					decisionErr = s.TryAcquireRunLease(r.ID, "other", r.Generation, time.Minute)
				case "renewal":
					decisionErr = s.RenewRunLease(r.ID, "other", r.Generation, 2*time.Minute)
				case "new attempt":
					current, _ := s.RunState(r.ID)
					current.Nodes["work"].Attempt++
					decisionErr = s.PutRunSettlement(current)
				}
				winner, _ = s.RunState(r.ID)
			}); err != nil {
				t.Fatal(err)
			}
			err := worker.resumePaused(r.ID, "", expected...)
			if !issued || decisionErr != nil || winner.ID == "" {
				t.Fatalf("control decision issued=%v error=%v", issued, decisionErr)
			}
			if err == nil {
				t.Fatal("stale resume accepted")
			}
			got, ok := s.RunState(r.ID)
			if !ok || got.Revision != winner.Revision || got.Status != winner.Status ||
				got.PauseRequested != winner.PauseRequested || got.CancelRequested != winner.CancelRequested ||
				got.Nodes["work"].Status != winner.Nodes["work"].Status || got.Nodes["work"].Attempt != winner.Nodes["work"].Attempt ||
				len(got.Events) != len(winner.Events) {
				t.Fatalf("concurrent decision overwritten: status=%s revision=%d", got.Status, got.Revision)
			}
			if got.Generation != winner.Generation || got.OwnerInstanceID != winner.OwnerInstanceID || !got.LeaseUntil.Equal(winner.LeaseUntil) {
				t.Fatalf("rejected resume changed lease: owner=%q generation=%d expiry=%v", got.OwnerInstanceID, got.Generation, got.LeaseUntil)
			}
		})
	}
}

func TestResumePausedRejectedReadmissionOnExecutionHost(t *testing.T) {
	for _, status := range []string{"succeeded", "waiting_approval"} {
		t.Run(status, func(t *testing.T) {
			e, s := newRecoveryEngine(t)
			if err := s.PutRun(domain.Run{ID: "parent", WorkflowID: "parent", Status: "succeeded"}); err != nil {
				t.Fatal(err)
			}
			r := pausedLeaseRun(status)
			r.ExecutionContext.ParentRunID = "parent"
			if err := s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			if err := e.ResumePaused(r.ID, ""); err == nil || !strings.Contains(err.Error(), "父流程") {
				t.Fatalf("expected parent admission rejection, got %v", err)
			}
			got, ok := s.RunState(r.ID)
			if !ok || got.Status != "waiting" || !got.PauseRequested || got.Nodes["work"].Status != status ||
				got.Generation != r.Generation || got.OwnerInstanceID != "" || !got.LeaseUntil.IsZero() || len(got.Events) != 0 {
				t.Fatalf("rejected resume changed checkpoint: status=%s pause=%v owner=%q", got.Status, got.PauseRequested, got.OwnerInstanceID)
			}
		})
	}
}

func TestResumePausedTakesOverExpiredLeaseOnce(t *testing.T) {
	e, s := newRecoveryEngine(t)
	r := pausedLeaseRun("pending")
	r.OwnerInstanceID, r.LeaseUntil = "previous", time.Now().UTC().Add(-time.Minute)
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	if err := e.ResumePaused(r.ID, ""); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, s, r.ID, 5*time.Second, func(current domain.Run) bool { return current.Status == "succeeded" })
	resumed := 0
	for _, ev := range got.Events {
		if ev.Type == "run.resumed" {
			resumed++
		}
	}
	if got.PauseRequested || got.Generation != r.Generation+1 || got.Nodes["work"].Attempt != 1 || resumed != 1 {
		t.Fatalf("pause=%v generation=%d attempts=%d resumes=%d", got.PauseRequested, got.Generation, got.Nodes["work"].Attempt, resumed)
	}
}
