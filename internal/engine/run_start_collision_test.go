package engine

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestStartDoesNotUpdateAnotherRunOnIDCollision(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := leaseEngine(t, s, "api")
	e.ConfigureExecution("api", "api-host", time.Second, false)
	wf := domain.WorkflowDefinition{ID: "collision", Name: "Approval", SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{ID: "wait", Name: "Wait", Type: "approval", MaxAttempts: 1}}}

	// Simulate a second API replica winning the insert after we picked an ID
	// but before we submit it. The first run has the same lease generation.
	var firstID string
	seed := func(r *domain.Run) {
		if firstID != "" {
			return
		}
		firstID = r.ID
		first := *r
		first.Input = "first"
		first.ExecutionContext.ResponsibleUserID = 7
		if err := s.PutRun(first); err != nil {
			t.Fatal(err)
		}
	}
	second, err := e.startWorkflowDefinitionSeeded(context.Background(), wf, "second", nil,
		domain.TelemetryContext{ResponsibleUserID: 11}, false, seed)
	if err != nil {
		t.Fatal(err)
	}
	if firstID == "" || second.ID == firstID {
		t.Fatalf("two starts returned the same ID %q", firstID)
	}
	for _, tc := range []struct {
		id, input string
		user      int64
	}{{firstID, "first", 7}, {second.ID, "second", 11}} {
		r, ok := s.Run(tc.id)
		if !ok || r.Input != tc.input || r.ExecutionContext.ResponsibleUserID != tc.user ||
			r.ExecutionContext.RunID != tc.id || r.ExecutionContext.TraceID != tc.id {
			t.Fatalf("run %s lost its input, owner or trace", tc.id)
		}
		if len(r.Events) == 0 || r.Events[0].RunID != tc.id {
			t.Fatalf("event not bound to %s", tc.id)
		}
	}
}

func TestRunIDConcurrentStartsOnSameClockTick(t *testing.T) {
	const count = 256
	now := time.Now().UTC()
	ids := make(chan string, count)
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() { ids <- nextRunID(now) })
	}
	wg.Wait()
	close(ids)
	seen := make(map[string]bool)
	for id := range ids {
		stamp, err := strconv.ParseInt(strings.TrimPrefix(id, "run-"), 10, 64)
		if err != nil || !strings.HasPrefix(id, "run-") || stamp < now.UnixNano() || seen[id] {
			t.Fatalf("invalid or duplicate run ID %q", id)
		}
		seen[id] = true
	}
	if id := nextRunID(now.Add(-time.Second)); seen[id] {
		t.Fatalf("clock rollback reused %s", id)
	}
}
