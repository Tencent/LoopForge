package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestIdleSandboxSweepContinuesDuringSlowCheckpoint(t *testing.T) {
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "unix://"+filepath.Join(t.TempDir(), "docker.sock"))
	e, store := newRecoveryEngine(t)
	runner := domain.Runner{ID: "checkpoint-runner", Status: domain.RunnerStatusOnline}
	if err := store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	slow := domain.Run{ID: "slow-checkpoint", Status: "succeeded", ExecutionContext: domain.TelemetryContext{
		ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID,
	}}
	idle := domain.Run{ID: "idle-sandbox", Status: "succeeded"}
	for _, run := range []domain.Run{slow, idle} {
		if err := store.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	nextRetry := now.Add(time.Hour)
	checkpoint := repo.WorkspaceCheckpoint{RunID: idle.ID, LastUsedAt: now, Error: "checkpoint store unavailable", SaveFailures: 1, SaveRetryAt: &nextRetry}
	if err := store.DB.Create(&checkpoint).Error; err != nil {
		t.Fatal(err)
	}
	workspace := e.RunWorkspace(idle.ID)
	writeSOPIdleFile(t, workspace)
	slowClosed, idleClosed := make(chan struct{}), make(chan struct{})
	e.runEnvs[slow.ID] = &runEnvironment{sandbox: &sweepSandbox{closed: slowClosed}}
	e.runEnvs[idle.ID] = &runEnvironment{sandbox: &sweepSandbox{closed: idleClosed}}

	started := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	e.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		if request.RunID == slow.ID && request.Operation == domain.RunnerWorkspaceOperationCheckpointExport {
			select {
			case started <- struct{}{}:
			case <-ctx.Done():
			}
		}
		<-ctx.Done()
		return domain.RunnerWorkspaceResponse{}, ctx.Err()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.sandboxSweep(ctx, 20*time.Millisecond)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("sandbox sweep did not stop")
		}
	})

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("checkpoint export did not start")
	}
	// Both sandboxes are now past their deadline, but the slow run holds a
	// checkpoint lease and needs to stay open.
	if err := store.DB.Table("runs").Where("id IN ?", []string{slow.ID, idle.ID}).Update("updated_at", now.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	select {
	case <-idleClosed:
	case <-time.After(5 * time.Second):
		t.Fatal("idle sandbox was not closed while checkpoint export was blocked")
	}
	if e.discardIdleRunContainer(ctx, slow.ID, time.Now().UTC()) {
		t.Fatal("an active checkpoint did not prevent sandbox cleanup")
	}
	select {
	case <-slowClosed:
		t.Fatal("sandbox closed during an active checkpoint")
	default:
	}
	body, err := os.ReadFile(filepath.Join(workspace, "kept.txt"))
	run, _ := store.RunState(idle.ID)
	meta, _ := store.WorkspaceCheckpoint(idle.ID)
	if err != nil || string(body) != sopIdleFile || !run.WorkspaceCleanedAt.IsZero() {
		t.Fatalf("idle sweep changed the workspace: %q, %v", body, err)
	}
	if meta.Error != checkpoint.Error || meta.SaveFailures != 1 || meta.SaveRetryAt == nil || !meta.SaveRetryAt.Equal(nextRetry) {
		t.Fatal("idle sweep changed the checkpoint retry")
	}
}

type sweepSandbox struct {
	runtime.Sandbox
	closed chan struct{}
}

func (s *sweepSandbox) Close(context.Context) error {
	close(s.closed)
	return nil
}

func TestSucceededRunnerWorkspaceQueuesImmediateDurableCleanup(t *testing.T) {
	t.Parallel()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	engine := New(store, runtime.NewManager(t.TempDir()))
	runner := domain.Runner{ID: "runner-cleanup", Name: "cleanup runner", Status: domain.RunnerStatusOffline}
	if err := store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: "remote-cleanup", Status: "succeeded",
		ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID},
		Nodes:            map[string]*domain.NodeRun{},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}

	engine.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, _ domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		payload, _ := json.Marshal(map[string]any{"checkpoint": runtime.EmptyWorkspaceCheckpoint()})
		return domain.RunnerWorkspaceResponse{Payload: payload}, nil
	}
	engine.reconcileTerminalWorkspaceCleanup()

	cleaned, _ := store.Run(run.ID)
	if cleaned.WorkspaceCleanedAt.IsZero() {
		t.Fatal("succeeded runner workspace was not marked unavailable")
	}
	task, ok := store.RunnerTask("rt-cleanup-" + run.ID)
	if !ok || task.Action != domain.RunnerTaskActionCleanupRun || task.RunnerID != runner.ID {
		t.Fatalf("durable runner cleanup was not queued: %+v", task)
	}
}

func TestRetryCancelsQueuedRunnerCleanupAndAllowsLaterCleanup(t *testing.T) {
	t.Parallel()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	e := New(store, runtime.NewManager(t.TempDir()))
	e.executeRuns = false
	runner := domain.Runner{ID: "runner-replay", Name: "replay runner", Status: domain.RunnerStatusOnline, Runtimes: []domain.RunnerRuntime{{Provider: "terminal", Status: domain.RuntimeStatusOnline}}}
	if err := store.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "replay-remote", Nodes: []domain.WorkflowNode{{ID: "work", Type: "command"}}}
	run := domain.Run{ID: "run-replay-remote", WorkflowID: wf.ID, WorkflowSnapshot: wf, Status: "cancelled", WorkspaceCleanedAt: time.Now().UTC(), ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID}, Nodes: map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "cancelled"}}}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	cleanupID := "rt-cleanup-" + run.ID
	if err := store.PutRunnerTask(domain.RunnerTask{ID: cleanupID, RunnerID: runner.ID, Provider: "terminal", Action: domain.RunnerTaskActionCleanupRun, RunID: run.ID, Status: domain.RunnerTaskQueued}); err != nil {
		t.Fatal(err)
	}
	// A Main Bot attempt on a legacy runner can leave a row without an archive.
	token, err := e.BeginConversationWorkspaceUse(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.EndConversationWorkspaceUse(context.Background(), run.ID, token); err != nil {
		t.Fatal(err)
	}
	e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		t.Fatal("legacy retry attempted a snapshot RPC without a saved archive")
		return domain.RunnerWorkspaceResponse{}, nil
	}
	if err := e.Retry(run.ID, "work", "重跑", "补充上下文"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Run(run.ID)
	task, _ := store.RunnerTask(cleanupID)
	if got.Status != "running" || !got.WorkspaceCleanedAt.IsZero() || task.Status != domain.RunnerTaskCanceled {
		t.Fatalf("replayed run = %+v, cleanup = %+v", got, task)
	}
	// A previous completed cleanup must not suppress cleanup after this replay.
	task.Status = domain.RunnerTaskSuccess
	if err := store.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if err := e.queueRunnerRunCleanup(got); err != nil {
		t.Fatal(err)
	}
	task, _ = store.RunnerTask(cleanupID)
	if task.Status != domain.RunnerTaskQueued {
		t.Fatalf("later cleanup = %+v", task)
	}
}

func TestFailedWorkspaceIsNeverCleanedAutomatically(t *testing.T) {
	t.Parallel()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	engine := New(store, runtime.NewManager(t.TempDir()))
	run := domain.Run{ID: "failed-cleanup", Status: "failed", Nodes: map[string]*domain.NodeRun{}}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}

	engine.reconcileTerminalWorkspaceCleanup()

	kept, _ := store.Run(run.ID)
	if !kept.WorkspaceCleanedAt.IsZero() {
		t.Fatal("failed workspace was cleaned automatically")
	}
}

func TestCompletedConversationSavesBeforeReclamationEvenWhenNotArchived(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	r := domain.Run{ID: "conversation-workspace", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	session, err := s.EnsureRunAssistantSession(r.ID, "platform", "Follow-up edits", 1)
	if err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	got, _ := s.RunState(r.ID)
	if got.WorkspaceCleanedAt.IsZero() {
		t.Fatal("completed LOOP workspace was not reclaimed")
	}
	kept := false
	live, err := e.repo.LiveSandboxRunIDs()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range live {
		if id == r.ID {
			kept = true
		}
	}
	if kept {
		t.Fatal("reclaimed workspace was retained by background sweep")
	}
	if _, err = s.WorkspaceCheckpointArchive(r.ID); err != nil {
		t.Fatal("reclaimed without durable snapshot", err)
	}
	if err = s.SetAssistantSessionArchived(session.UserID, session.ID, true); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	got, _ = s.RunState(r.ID)
	if got.WorkspaceCleanedAt.IsZero() {
		t.Fatal("archived workspace was never reclaimed")
	}
}

func TestWorkspaceSweepPreservesFilesOnLiveSetFailure(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	m := runtime.NewManager(t.TempDir())
	e := New(s, m)
	path := m.RunWorkspace("run-keep-on-outage")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = s.LiveSandboxRunIDs(); err == nil {
		t.Fatal("failed read was treated as an empty set")
	}
	e.reclaimSandboxes()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("workspace lost on database outage: %v", err)
	}
	// The directory is reclaimable as soon as a real empty set is supplied.
	if n, err := m.ReclaimExcept(nil); err != nil || n != 1 {
		t.Fatalf("control reclaim returned %d, %v", n, err)
	}
}
