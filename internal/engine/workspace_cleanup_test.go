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
	for _, id := range e.liveSandboxRunIDs() {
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

// A requested branch name, including create-new mode, does not prove that
// the run actually created the remote ref. A cancelled preflight or a
// concurrent creator may leave the name pointing at someone else's work.
func TestCancelledWorkspaceCleanupPreservesExistingRemoteBranch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		create bool
	}{
		{"legacy feature prefix", false}, {"create requested but name already taken", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, remote := selectedBranchTestRemote(t)
			const branch = "feature/continue"
			ctx := context.Background()
			before, err := gitC(ctx, remote, "rev-parse", "refs/heads/"+branch)
			if err != nil {
				t.Fatal(err)
			}
			e, st := cvEEngine(t)
			e.sandboxes = runtime.NewManager(t.TempDir())
			run := domain.Run{ID: "cancelled-collision", Status: "cancelled", WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: "test-native"}, Repositories: []domain.RepositoryContext{{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master", WorkBranch: branch, CreateNewWorkBranch: tc.create}}, Nodes: map[string]*domain.NodeRun{}}
			if err := st.PutRun(run); err != nil {
				t.Fatal(err)
			}
			e.cleanupRunWorkspace(run.ID)
			got, ok := st.RunState(run.ID)
			if !ok || got.WorkspaceCleanedAt.IsZero() {
				t.Fatal("workspace cleanup did not complete")
			}
			after, err := gitC(ctx, remote, "rev-parse", "refs/heads/"+branch)
			if err != nil || after != before {
				t.Fatalf("cancelled cleanup changed unrelated remote ref: before=%q after=%q error=%v", before, after, err)
			}
		})
	}
}

func TestCancelledChildCleanupPreservesParentCheckoutBranch(t *testing.T) {
	e, st := cvEEngine(t)
	e.sandboxes = runtime.NewManager(t.TempDir())
	_, remote := selectedBranchTestRemote(t)
	parent := domain.Run{ID: "parent-checkout", Status: "running", Nodes: map[string]*domain.NodeRun{}}
	if err := st.PutRun(parent); err != nil {
		t.Fatal(err)
	}
	root := e.sandboxes.RunWorkspace(parent.ID)
	if err := os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	mustGit(t, "", "clone", "--branch", "feature/continue", remote, root)
	mustGit(t, root, "config", "user.name", "Test")
	mustGit(t, root, "config", "user.email", "test@example.com")
	gitCommitFile(t, root, "parent-only.txt", "unpublished parent commit\n")
	const branch = "feature/continue"
	ctx := context.Background()
	before, err := gitC(ctx, root, "rev-parse", "refs/heads/"+branch)
	if err != nil {
		t.Fatal(err)
	}
	child := domain.Run{ID: "cancelled-child", Status: "cancelled", ExecutionContext: domain.TelemetryContext{ParentRunID: parent.ID, WorkspaceRunID: parent.ID}, Repositories: []domain.RepositoryContext{{RepositoryID: "repo", CloneURL: remote, BaseBranch: "master", DefaultBranch: "master", WorkBranch: branch}}, Nodes: map[string]*domain.NodeRun{}}
	if err := st.PutRun(child); err != nil {
		t.Fatal(err)
	}
	e.cleanupRunWorkspace(child.ID)
	got, ok := st.RunState(child.ID)
	if !ok || got.WorkspaceCleanedAt.IsZero() {
		t.Fatal("child workspace cleanup did not complete")
	}
	after, err := gitC(ctx, root, "rev-parse", "refs/heads/"+branch)
	if err != nil || before != after {
		t.Fatalf("parent branch changed: %q to %q: %v", before, after, err)
	}
	current, err := gitC(ctx, root, "branch", "--show-current")
	if err != nil || current != branch {
		t.Fatalf("parent checkout changed: %q: %v", current, err)
	}
	body, err := os.ReadFile(filepath.Join(root, "parent-only.txt"))
	if err != nil || string(body) != "unpublished parent commit\n" {
		t.Fatalf("parent work lost: %q: %v", body, err)
	}
}
