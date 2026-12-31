package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// Hold the first run between its read and commit. A second run must be
// able to finish, while a competing writer for the first must reread.
func TestRunWritesIsolateIndependentRuns(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, nil)
	for _, id := range []string{"run-a", "run-b"} {
		if err := s.PutRun(domain.Run{ID: id, Status: "running", CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 2)
	go func() {
		done <- e.updateRunErr("run-a", func(r *domain.Run) { close(entered); <-release; r.ToolCalls++ })
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("first mutation skipped: %v", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first write blocked")
	}
	go func() { done <- e.updateRunErr("run-a", func(r *domain.Run) { r.ToolCalls++ }) }()
	start := time.Now()
	b := make(chan error, 1)
	go func() { b <- e.updateRunErr("run-b", func(r *domain.Run) { r.ToolCalls++ }) }()
	var delayed bool
	select {
	case err := <-b:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(1500 * time.Millisecond):
		delayed = true
		t.Error("independent run B blocked behind A")
	}
	t.Logf("B update after %v", time.Since(start))
	close(release)
	if delayed {
		<-b
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	for id, want := range map[string]int{"run-a": 2, "run-b": 1} {
		r, ok := s.Run(id)
		if !ok || r.ToolCalls != want {
			t.Errorf("%s tool calls %d, want %d", id, r.ToolCalls, want)
		}
	}
}

func TestRunnerCompletionLeavesUnrelatedObservationsQueued(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	e := New(s, nil)
	for _, id := range []string{"task-run", "other-run"} {
		if err := s.PutRun(domain.Run{ID: id, Status: "running", CreatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
		e.enqueueObservation(id, "", domain.TelemetryEvent{ID: "observation-" + id, Category: "output", Name: "stdout", Message: "sample"})
	}
	task := domain.RunnerTask{ID: "done", RunID: "task-run", RunnerID: "runner", Status: domain.RunnerTaskSuccess, Provider: "terminal"}
	if err := s.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if _, err := e.awaitDispatchedRunnerTask(t.Context(), task, nil); err != nil {
		t.Fatal(err)
	}
	if pending := e.pendingObservationRunIDs(); len(pending) != 1 || pending[0] != "other-run" {
		t.Errorf("queued runs after task completion: %v", pending)
	}
	for id, want := range map[string]int{"task-run": 1, "other-run": 0} {
		r, ok := s.Run(id)
		if !ok || len(r.Telemetry) != want {
			t.Errorf("observations for %s: %d, want %d", id, len(r.Telemetry), want)
		}
	}
}
