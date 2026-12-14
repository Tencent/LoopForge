package engine

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestWorkspaceHandoffAfterApprovalOnAnotherWorker(t *testing.T) {
	t.Run("idle", func(t *testing.T) { checkWorkspaceHandoff(t, false) })
	t.Run("terminal in use", func(t *testing.T) { checkWorkspaceHandoff(t, true) })
}
func checkWorkspaceHandoff(t *testing.T, withTerminal bool) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	root := t.TempDir()
	worker := func(id string) *Engine {
		e := New(store, runtime.NewManager(root))
		e.ConfigureExecution(id, "one-host", 15*time.Second, true)
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			if err := e.Drain(ctx); err != nil {
				t.Error(err)
			}
		})
		return e
	}
	next, first := worker("second"), worker("first")
	var terminal atomic.Bool
	terminal.Store(withTerminal)
	first.WorkspaceActive = func(domain.Run) bool { return terminal.Load() }
	wf := domain.WorkflowDefinition{
		ID: "handoff", Name: "Handoff", SandboxProfileID: repo.TestNativeSandboxID,
		Nodes: []domain.WorkflowNode{
			{ID: "seed", Type: "script", ScriptLanguage: "shell", Script: "echo ready >> handoff.txt"},
			{ID: "review", Type: "approval"},
			{ID: "verify", Type: "script", ScriptLanguage: "shell", Script: `test "$(cat handoff.txt)" = ready`},
		},
		Edges: []domain.WorkflowEdge{{Source: "seed", Target: "review", When: "success"}, {Source: "review", Target: "verify", When: "success"}},
	}
	if err := store.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	started, err := first.Start(wf.ID, "shared checkout")
	if err != nil {
		t.Fatal(err)
	}
	waitRun(t, store, started.ID, 15*time.Second, func(r domain.Run) bool {
		return r.Status == "waiting" && r.OwnerInstanceID == "" && !first.isRunSchedulerActive(r.ID)
	})
	if data, err := os.ReadFile(filepath.Join(first.sandboxes.RunWorkspace(started.ID), "handoff.txt")); err != nil || string(data) != "ready\n" {
		t.Fatalf("checkout at gate: %q, %v", data, err)
	}
	if err := next.Approve(started.ID, "review", "proceed"); err != nil {
		t.Fatal(err)
	}
	if withTerminal {
		waitRun(t, store, started.ID, 5*time.Second, func(r domain.Run) bool { return r.OwnerInstanceID == "second" && r.Status == "running" })
		first.handoffToPeers(t.Context())
		held := first.environment(started.ID)
		if held == nil {
			t.Fatal("terminal lost its handle")
		}
		held.activeExecutions.Add(1)
		terminal.Store(false)
		first.handoffToPeers(t.Context())
		if first.environment(started.ID) != held {
			t.Fatal("concurrent execution lost its handle")
		}
		held.activeExecutions.Add(-1)
		first.handoffToPeers(t.Context())
		if first.environment(started.ID) != nil {
			t.Fatal("idle handle still blocks second worker")
		}
	}
	// No drain, container eviction or restart of first is required.
	end := waitRun(t, store, started.ID, 12*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
	if end.Status != "succeeded" || end.Nodes["verify"].Status != "succeeded" {
		t.Fatalf("resumed on another worker: %s", end.Status)
	}
}

func TestWorkspaceOpenDoesNotBlockUnrelatedRun(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	root := t.TempDir()
	e := New(store, runtime.NewManager(root))
	t.Cleanup(e.detachAllRunEnvironments)
	makeRun := func(id string) domain.Run {
		return domain.Run{ID: id, Kind: domain.RunKindWorkspace, WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID}}
	}
	blocked, free := makeRun("run-blocked"), makeRun("run-independent")
	peer, err := runtime.NewManager(root).AcquireRun(t.Context(), blocked.ID, domain.SandboxProfile{Driver: domain.SandboxDriverNative}, runtime.SandboxRequirements{}, runtime.RunCredentials{}, runtime.SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close(context.Background())
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := e.acquireConversationEnvironment(ctx, blocked); done <- err }()
	for {
		e.runEnvMu.Lock()
		active := e.envChanges[blocked.ID] != nil
		e.runEnvMu.Unlock()
		if active {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("open did not wait: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	short, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	if _, err := e.acquireConversationEnvironment(short, free); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatal("a second workspace waited for the first")
	}
	canceled, abort := context.WithCancel(t.Context())
	abort()
	if _, err := e.acquireConversationEnvironment(canceled, blocked); err == nil {
		t.Fatal("cancelled waiter entered the workspace")
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("opened a busy checkout")
	}
	e.runEnvMu.Lock()
	defer e.runEnvMu.Unlock()
	if len(e.envChanges) != 0 || e.runEnvs[blocked.ID] != nil {
		t.Fatal("lock leaked after cancellation")
	}
}
