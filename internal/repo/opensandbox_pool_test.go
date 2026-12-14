package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestOpenSandboxRunnerIsolationAndExpiry(t *testing.T) {
	s := newClaimStore(t)
	id := "runner-osb-test"
	now := time.Now().UTC()
	expired := now.Add(-time.Minute)
	machine := domain.Runner{ID: id, OS: "linux", Status: domain.RunnerStatusOnline, SessionTokenHash: "test-hash", SessionExpiresAt: &expired, LastSeenAt: &now, MaxConcurrency: 1}
	if err := s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	presence, err := s.OnlinePoolIDs(t.Context(), []string{id})
	if err != nil || len(presence) != 0 {
		t.Fatalf("expired session retained: %v %v", presence, err)
	}
	valid := now.Add(time.Minute)
	machine.SessionExpiresAt = &valid
	if err := s.PutRunner(machine); err != nil {
		t.Fatal(err)
	}
	putQueuedTask(t, s, "generic", "codex", "", 0)
	providers := []string{"codex"}
	if ready, err := s.RunnerTaskAvailable(id, providers); err != nil || ready {
		t.Fatal("untargeted task visible", err)
	}
	if _, claimed, err := s.ClaimRunnerTask(id, providers, now, time.Minute); err != nil || claimed {
		t.Fatal("claimed generic work", err)
	}
	putQueuedTask(t, s, "managed", "codex", id, 0)
	if task, claimed, err := s.ClaimRunnerTask(id, providers, now, time.Minute); err != nil || !claimed || task.ID != "managed" {
		t.Fatal("targeted work unavailable", err)
	}
	if task, claimed, err := s.ClaimRunnerTask("runner-a", providers, now, time.Minute); err != nil || !claimed || task.ID != "generic" {
		t.Fatal("ordinary routing changed", err)
	}
}
