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

// Hold run A inside a progress write. Decisions for B must finish before we
// release A, including when several clients approve the same gate.
func TestApprovalIsolatedFromUnrelatedRunWrites(t *testing.T) {
	e, s := cvEEngine(t)
	e.executeRuns = false
	cvEPutRun(t, e, domain.Run{ID: "writing", Status: "running", CreatedAt: time.Now().UTC()})
	cvEPutRun(t, e, gateRaceRun("waiting", "waiting", false))

	entered, release := make(chan struct{}), make(chan struct{})
	writeDone := make(chan error, 1)
	go func() {
		writeDone <- e.updateRunErr("writing", func(r *domain.Run) {
			close(entered)
			<-release
			r.ToolCalls++
		})
	}()
	select {
	case <-entered:
	case err := <-writeDone:
		t.Fatalf("progress write skipped: %v", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("progress write did not start")
	}
	const clients = 4
	approvals := make(chan error, clients)
	for range clients {
		go func() { approvals <- e.Approve("waiting", "accept", "") }()
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	var approved int
	for i := range clients {
		select {
		case err := <-approvals:
			if err == nil {
				approved++
			}
		case <-timer.C:
			close(release)
			<-writeDone
			for range clients - i {
				<-approvals
			}
			t.Fatal("approval blocked by an unrelated run")
		}
	}
	close(release)
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
	if approved != 1 {
		t.Fatalf("successful approvals = %d, want 1", approved)
	}
	r, ok := s.RunState("waiting")
	if !ok || r.Status != "running" || r.Nodes["accept"] == nil || r.Nodes["accept"].Status != "succeeded" {
		t.Fatalf("gate did not resume: %+v", r)
	}
	var decisions int
	for _, event := range r.Events {
		if event.Type == "gate.approved" {
			decisions++
		}
	}
	if decisions != 1 {
		t.Fatalf("gate.approved events = %d, want 1", decisions)
	}
}
