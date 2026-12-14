package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestRejectedControlReleasesOnlyStoppedLease(t *testing.T) {
	for _, kind := range []string{"approve", "retry", "pass", "reject", "refresh"} {
		t.Run(kind, func(t *testing.T) {
			s, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			e := New(s, runtime.NewManager(t.TempDir()))
			r := domain.Run{ID: "control", WorkflowID: "missing", Status: "failed", Nodes: map[string]*domain.NodeRun{}}
			if err = s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "approve":
				err = e.Approve(r.ID, "absent", "")
			case "retry":
				err = e.Retry(r.ID, "absent", "", "")
			case "pass":
				err = e.Pass(r.ID, "absent", "")
			case "reject":
				err = e.Reject(r.ID, domain.RejectRequest{NodeID: "absent"})
			case "refresh":
				err = e.RefreshRunSOP(r.ID)
			}
			if err == nil {
				t.Fatalf("invalid %s accepted", kind)
			}
			stopped, ok := s.RunState(r.ID)
			if !ok || stopped.OwnerInstanceID != "" || !stopped.LeaseUntil.IsZero() || stopped.Status != "failed" {
				t.Fatalf("%s leaked lease: %q %v", kind, stopped.OwnerInstanceID, stopped.LeaseUntil)
			}
			if err = s.TryAcquireRunLease(r.ID, "replacement", stopped.Generation, time.Minute); err != nil {
				t.Fatal(err)
			}
			if err = s.ReleaseStoppedRunLease(r.ID, e.instanceID, stopped.Generation); err != nil {
				t.Fatal(err)
			}
			current, _ := s.RunState(r.ID)
			if current.OwnerInstanceID != "replacement" {
				t.Fatal("stale cleanup released replacement owner")
			}
		})
	}
}
