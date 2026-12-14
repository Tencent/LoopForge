package repo

import (
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestPoolRunnerLeaseQuota(t *testing.T) {
	s := queryTestStore(t)
	id := fmt.Sprintf("pool-%d", time.Now().UnixNano())
	providers := []string{id}
	putQueuedTask(t, s, id+"-shared", id, "", 0)
	claim := func() (domain.RunnerTask, bool, error) {
		return s.ClaimRunnerTask(id, providers, time.Now().UTC(), time.Minute)
	}
	if _, ok, err := claim(); err != nil || ok {
		t.Fatalf("unregistered claim %t %v", ok, err)
	}
	if err := s.PutRunner(domain.Runner{ID: id, Status: domain.RunnerStatusOnline, MaxConcurrency: 1, SessionTokenHash: id + "-hash"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRunner(domain.Runner{ID: id + "-private", OwnerUserID: 99, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRunner(domain.Runner{ID: id + "-offline", Status: domain.RunnerStatusOffline}); err != nil {
		t.Fatal(err)
	}
	online := s.OnlinePlatformRunners()
	found := false
	for _, machine := range online {
		if machine.ID == id {
			found = true
		}
		if machine.Status != domain.RunnerStatusOnline || machine.OwnerUserID != 0 || machine.SessionTokenHash != "" {
			t.Fatalf("ineligible runner %q returned by pool query", machine.ID)
		}
	}
	if !found {
		t.Fatalf("online runner %q missing", id)
	}
	assertLoad := func(n int64) {
		t.Helper()
		loads, err := s.RunnerTaskLoads([]string{id, "unrelated"})
		if err != nil || loads[id] != n || loads["unrelated"] != 0 {
			t.Fatalf("loads=%v want %d, err=%v", loads, n, err)
		}
	}
	assertLoad(0)
	task, ok, err := claim()
	if !ok || err != nil {
		t.Fatalf("claim %t %v", ok, err)
	}
	putQueuedTask(t, s, id+"-1", id, id, 0)
	putQueuedTask(t, s, id+"-2", id, id, 0)
	assertLoad(3)
	if ok, err := s.RunnerTaskAvailable(id, providers); err != nil || ok {
		t.Fatalf("preflight at quota %t %v", ok, err)
	}
	if _, ok, err := claim(); err != nil || ok {
		t.Fatalf("lease at quota %t %v", ok, err)
	}
	if err := s.StartRunnerTask(task.ID, id, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := claim(); err != nil || ok {
		t.Fatalf("running at quota %t %v", ok, err)
	}
	if err := s.CompleteRunnerTask(task.ID, id, domain.RunnerTaskSuccess, nil, "", "", nil, nil, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	assertLoad(2)
	start := make(chan struct{})
	results := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		go func() {
			<-start
			_, ok, err := claim()
			if err != nil {
				t.Errorf("concurrent claim: %v", err)
			}
			results <- ok
		}()
	}
	close(start)
	count := 0
	for i := 0; i < 8; i++ {
		if <-results {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("leases granted with one free slot = %d", count)
	}
	assertLoad(2)
	t.Logf("8 concurrent claims, %d granted, lease released after completion", count)
}
