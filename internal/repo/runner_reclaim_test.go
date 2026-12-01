package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

// ReclaimRunner only updates while the stored session hash is the expected
// one, and keeps created_at.
func TestReclaimRunnerComparesSessionHash(t *testing.T) {
	s := newTestRunner(t)
	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	if err := s.PutRunner(domain.Runner{ID: "r1", Name: "old", OwnerUserID: 7, SessionTokenHash: "h1", CreatedAt: created}); err != nil {
		t.Fatal(err)
	}
	next := domain.Runner{ID: "r1", Name: "new", OwnerUserID: 7, SessionTokenHash: "h2", Status: domain.RunnerStatusOnline}
	if ok, err := s.ReclaimRunner(next, "stale"); err != nil || ok {
		t.Fatalf("stale hash reclaim = %v, %v; want false", ok, err)
	}
	if ok, err := s.ReclaimRunner(next, "h1"); err != nil || !ok {
		t.Fatalf("matching hash reclaim = %v, %v; want true", ok, err)
	}
	// The same proof cannot be used twice.
	if ok, _ := s.ReclaimRunner(domain.Runner{ID: "r1", SessionTokenHash: "h3"}, "h1"); ok {
		t.Fatal("reused previous session hash")
	}
	got, _ := s.Runner("r1")
	if got.Name != "new" || got.SessionTokenHash != "h2" || !got.CreatedAt.Equal(created) {
		t.Fatalf("runner = %+v", got)
	}
}
