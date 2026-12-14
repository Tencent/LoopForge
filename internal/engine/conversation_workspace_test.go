package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkpointFixture(t *testing.T) (*Engine, string) {
	t.Helper()
	e, s := newRecoveryEngine(t)
	r := domain.Run{ID: "checkpoint-run", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}, Nodes: map[string]*domain.NodeRun{}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	root := e.RunWorkspace(r.ID)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	return e, r.ID
}

func TestConversationWorkspaceReusesCheckpointDuringPreviewHold(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	if err := e.ReleaseConversationWorkspace(id); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := e.repo.SetRunWorkspaceCleanupHold(id, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sweep := func(at time.Time) {
		t.Helper()
		run, ok := e.repo.RunState(id)
		if !ok {
			t.Fatal("run disappeared")
		}
		e.cleanupWorkspace(run, at)
	}
	sweep(now)
	before, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || before.SavedAt == nil || before.SHA256 == "" {
		t.Fatalf("initial checkpoint wasn't saved: %+v", before)
	}
	for elapsed := 20 * time.Second; elapsed <= time.Minute; elapsed += 20 * time.Second {
		sweep(now.Add(elapsed))
	}
	after, _ := e.repo.WorkspaceCheckpoint(id)
	if after.SavedAt == nil || !before.SavedAt.Equal(*after.SavedAt) || before.SHA256 != after.SHA256 || before.ArchiveID != after.ArchiveID {
		t.Fatalf("preview hold replaced the checkpoint: before %+v, after %+v", before, after)
	}
	file := filepath.Join(e.RunWorkspace(id), "README.md")
	if err := os.WriteFile(file, []byte("last preview edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.repo.ClearRunWorkspaceCleanupHold(id); err != nil {
		t.Fatal(err)
	}
	sweep(now.Add(time.Hour))
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("workspace not reclaimed after hold: %v", err)
	}
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.EnsureConversationWorkspace(t.Context(), id, token); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "last preview edit" {
		t.Fatalf("latest edit was not restored: %q, %v", got, err)
	}
}

func TestConversationWorkspaceReclaimsOriginalAndRestoresThenExpiresAfterOneHour(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	e.reconcileTerminalWorkspaceCleanup()
	r, _ := e.repo.RunState(id)
	if r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("original successful LOOP not reclaimed")
	}
	if _, err := os.Stat(e.RunWorkspace(id)); !os.IsNotExist(err) {
		t.Fatal("workspace not removed")
	}
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	root := e.RunWorkspace(id)
	body, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatalf("restore lost changes %q %v", body, err)
	}
	if err = os.WriteFile(filepath.Join(root, "README.md"), []byte("follow-up"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = e.EndConversationWorkspaceUse(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	meta, _ := e.repo.WorkspaceCheckpoint(id)
	r, _ = e.repo.RunState(id)
	if r.Status != "succeeded" {
		t.Fatal("restore changed LOOP outcome")
	}
	e.cleanupWorkspace(r, meta.LastUsedAt.Add(59*time.Minute))
	r, _ = e.repo.RunState(id)
	if !r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("reclaimed before hour")
	}
	token, err = e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	if err = e.EndConversationWorkspaceUse(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	meta, _ = e.repo.WorkspaceCheckpoint(id)
	r, _ = e.repo.RunState(id)
	e = New(e.repo, e.sandboxes) // a restarted engine uses the persisted deadline
	e.cleanupWorkspace(r, meta.LastUsedAt.Add(time.Hour))
	r, _ = e.repo.RunState(id)
	if r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("idle restored workspace never reclaimed")
	}
	token, err = e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	defer e.EndConversationWorkspaceUse(context.Background(), id, token)
	body, err = os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil || string(body) != "follow-up" {
		t.Fatalf("latest change lost: %q %v", body, err)
	}
}
func TestConversationWorkspacePreservesOnSaveFailureAndWhileActive(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	root := e.RunWorkspace(id)
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	r, _ := e.repo.RunState(id)
	meta, _ := e.repo.WorkspaceCheckpoint(id)
	if !r.WorkspaceCleanedAt.IsZero() || meta.Error == "" {
		t.Fatal("unsaved files reclaimed or error lost")
	}
	protected := false
	live, err := e.repo.LiveSandboxRunIDs()
	if err != nil {
		t.Fatal(err)
	}
	for _, runID := range live {
		protected = protected || runID == id
	}
	if !protected {
		t.Fatal("orphan sweep can remove unsaved workspace")
	}
	if err := os.Remove(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	e.WorkspaceActive = func(domain.Run) bool { return true }
	e.reconcileTerminalWorkspaceCleanup()
	r, _ = e.repo.RunState(id)
	if !r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("active terminal reclaimed")
	}
	e.WorkspaceActive = nil
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	r, _ = e.repo.RunState(id)
	if !r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("generation lease ignored")
	}
	if err = e.EndConversationWorkspaceUse(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	e.reconcileTerminalWorkspaceCleanup()
	r, _ = e.repo.RunState(id)
	if r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("successful retry of snapshot never reclaimed")
	}
}

func TestIdleSandboxReclaimedWhileWorkspaceCheckpointRetries(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	run, _ := e.repo.RunState(id)
	root := e.RunWorkspace(id)
	gitfile := filepath.Join(root, ".git")
	if err := os.WriteFile(gitfile, []byte("gitdir: /outside\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sandbox := &recordingSandbox{workspace: root}
	e.runEnvs[id] = &runEnvironment{sandbox: sandbox}
	now := run.UpdatedAt.Add(3 * time.Hour)
	e.cleanupWorkspace(run, now)
	meta, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || meta.Error == "" || meta.SaveRetryAt == nil || !meta.SaveRetryAt.After(now) {
		t.Fatalf("expected a failed checkpoint with backoff: %+v", meta)
	}

	token, err := e.repo.BeginWorkspaceUse(id, now)
	if err != nil {
		t.Fatal(err)
	}
	if n := e.discardIdleRunContainers(t.Context(), now); n != 0 || sandbox.closed {
		t.Fatal("discarded a sandbox during an active workspace lease")
	}
	if err := e.repo.FinishWorkspaceUse(id, token, now, nil, ""); err != nil {
		t.Fatal(err)
	}

	task := domain.RunnerTask{ID: "pending", RunID: id, Provider: "terminal", Status: domain.RunnerTaskQueued}
	if err := e.repo.PutRunnerTask(task); err != nil {
		t.Fatal(err)
	}
	if n := e.discardIdleRunContainers(t.Context(), now); n != 0 || sandbox.closed {
		t.Fatal("discarded a sandbox with a queued Runner task")
	}
	if err := e.repo.CancelRunnerTask(task.ID, now); err != nil {
		t.Fatal(err)
	}
	if n := e.discardIdleRunContainers(t.Context(), now); n != 1 || !sandbox.closed {
		t.Fatalf("idle sandbox retained during checkpoint backoff: discarded=%d", n)
	}
	run, _ = e.repo.RunState(id)
	after, _ := e.repo.WorkspaceCheckpoint(id)
	if !run.WorkspaceCleanedAt.IsZero() || after.Error != meta.Error || after.SaveRetryAt == nil || !after.SaveRetryAt.Equal(*meta.SaveRetryAt) {
		t.Fatalf("discarding the sandbox changed workspace or checkpoint state: %+v", after)
	}
	body, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatalf("unsaved file changed: %q %v", body, err)
	}

	if err := os.Remove(gitfile); err != nil {
		t.Fatal(err)
	}
	e.cleanupWorkspace(run, *after.SaveRetryAt)
	cleaned, _ := e.repo.RunState(id)
	saved, _ := e.repo.WorkspaceCheckpoint(id)
	if cleaned.WorkspaceCleanedAt.IsZero() || saved.SavedAt == nil || saved.Error != "" {
		t.Fatalf("workspace was not reclaimed after a successful retry: %+v", saved)
	}
}

func TestCheckpointFailurePrunesOnlyIdleTerminalScratch(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"idle", "terminal bookkeeping", "active terminal", "preview hold"} {
		t.Run(mode, func(t *testing.T) {
			e, id := checkpointFixture(t)
			root := e.RunWorkspace(id)
			control := filepath.Join(root, ".agentflow")
			scratch := filepath.Join(control, "script-tmp", "abandoned")
			home := filepath.Join(control, "private-home")
			for _, dir := range []string{scratch, home} {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "kept.txt"), []byte("sample"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			// A checkout whose Git metadata lives elsewhere cannot be archived.
			gitfile := filepath.Join(root, ".git")
			if err := os.WriteFile(gitfile, []byte("gitdir: /outside\n"), 0600); err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			if mode == "active terminal" {
				e.WorkspaceActive = func(domain.Run) bool { return true }
			}
			if mode == "preview hold" {
				if err := e.repo.SetRunWorkspaceCleanupHold(id, now.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
			}
			run, _ := e.repo.RunState(id)
			if mode == "terminal bookkeeping" {
				e.AppendRunEvent(id, "test.terminal", "new event without workspace changes")
				current, _ := e.repo.RunState(id)
				if current.Revision == run.Revision {
					t.Fatal("fixture did not advance the run revision")
				}
			}
			e.cleanupWorkspace(run, now)
			shouldPrune := mode == "idle" || mode == "terminal bookkeeping"
			if _, err := os.Stat(scratch); os.IsNotExist(err) != shouldPrune {
				t.Fatalf("unexpected scratch retention: %v", err)
			}
			for _, name := range []string{gitfile, filepath.Join(home, "kept.txt"), filepath.Join(root, "README.md")} {
				if _, err := os.Stat(name); err != nil {
					t.Fatalf("retained data missing at %s: %v", name, err)
				}
			}
			got, _ := e.repo.RunState(id)
			meta, _ := e.repo.WorkspaceCheckpoint(id)
			if !got.WorkspaceCleanedAt.IsZero() || shouldPrune && (meta.Error == "" || meta.SaveRetryAt == nil) {
				t.Fatalf("lost the checkpoint failure or prematurely marked the checkout cleaned: %+v", meta)
			}
		})
	}
}

func TestConversationWorkspaceCannotReclaimRunningNodes(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	r, _ := e.repo.RunState(id)
	r.Nodes = map[string]*domain.NodeRun{"agent": {NodeID: "agent", Status: "running"}}
	if err := e.repo.PutRun(r); err != nil {
		t.Fatal(err)
	}
	e.cleanupWorkspace(r, time.Now().Add(2*time.Hour))
	r, _ = e.repo.RunState(id)
	if !r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("active role reclaimed")
	}
}
func TestWorkspaceCheckpointServiceRequiresTokenAndBoundIdleRun(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	call := func(token, body string) int {
		req := httptest.NewRequest("POST", "/internal/workspace-checkpoint", strings.NewReader(body))
		req.Header.Set(controlTokenHeader, token)
		w := httptest.NewRecorder()
		e.HandleWorkspaceCheckpoint(w, req)
		return w.Code
	}
	body, _ := json.Marshal(domain.RunnerWorkspaceRequest{RunID: id, Operation: domain.RunnerWorkspaceOperationCheckpoint})
	if call("", string(body)) != 401 {
		t.Fatal("empty configured token exposed files")
	}
	e.controlToken = "test-token"
	if call("wrong", string(body)) != 401 || call("test-token", `{"runId":"missing","operation":"checkpoint"}`) != 404 || call("test-token", `{"runId":"checkpoint-run","operation":"terminal"}`) != 400 {
		t.Fatal("invalid service request accepted")
	}
	if call("test-token", string(body)) != 200 {
		t.Fatal("authorized capture failed")
	}
	e.WorkspaceActive = func(domain.Run) bool { return true }
	if call("test-token", string(body)) != 409 {
		t.Fatal("active files captured")
	}
}

func TestConversationWorkspaceSplitWorkerSavesReclaimsAndRestoresOnOwner(t *testing.T) {
	t.Parallel()
	worker, id := checkpointFixture(t)
	worker.workspaceHost = "checkpoint-worker"
	worker.controlToken = "shared-test-token"
	run, _ := worker.repo.RunState(id)
	run.WorkspaceHost = worker.workspaceHost
	run.WorkspaceRoot = worker.sandboxes.Root()
	// Bind columns are owned by lease operations; PutRun intentionally cannot
	// change them. Set up the two-host fixture explicitly in its ephemeral DB.
	if err := worker.repo.DB.Table("runs").Where("id = ?", id).Updates(map[string]any{"workspace_host": run.WorkspaceHost, "workspace_root": run.WorkspaceRoot}).Error; err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(worker.HandleWorkspaceCheckpoint))
	defer server.Close()
	if err := worker.repo.HeartbeatEngineInstance(repo.EngineInstance{InstanceID: "checkpoint-worker", Role: "worker", WorkspaceHost: worker.workspaceHost, ControlURL: server.URL}, time.Minute); err != nil {
		t.Fatal(err)
	}
	controller := New(worker.repo, runtime.NewManager(t.TempDir()))
	controller.workspaceHost = "checkpoint-controller"
	controller.controlToken = worker.controlToken
	controller.reconcileTerminalWorkspaceCleanup()
	run, _ = worker.repo.RunState(id)
	if run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("worker workspace not marked reclaimed")
	}
	if _, err := os.Stat(worker.RunWorkspace(id)); !os.IsNotExist(err) {
		t.Fatal("owner never removed workspace")
	}
	token, err := controller.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = controller.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	if err = controller.EndConversationWorkspaceUse(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(worker.RunWorkspace(id), "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatal("owner files not restored", err)
	}
	run, _ = worker.repo.RunState(id)
	if run.WorkspaceHost != worker.workspaceHost || run.Status != "succeeded" {
		t.Fatal("restore moved workspace to API host")
	}
}

func TestIdleWorkspaceWithoutSharedChatGetsOneHour(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	run, _ := e.repo.RunState(id)
	run.Status = "waiting"
	run.Kind = domain.RunKindWorkspace
	if err := e.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	run, _ = e.repo.RunState(id)
	e.cleanupWorkspace(run, run.UpdatedAt.Add(59*time.Minute))
	run, _ = e.repo.RunState(id)
	meta, _ := e.repo.WorkspaceCheckpoint(id)
	if !run.WorkspaceCleanedAt.IsZero() || !meta.FollowUp {
		t.Fatal("group did not receive one hour idle retention")
	}
	e.cleanupWorkspace(run, meta.LastUsedAt.Add(time.Hour))
	run, _ = e.repo.RunState(id)
	if run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("idle group was never reclaimed")
	}
}

func TestReleasedConversationWorkspaceSkipsIdleHourUntilUsedAgain(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	run, _ := e.repo.RunState(id)
	run.Status = "waiting"
	run.Kind = domain.RunKindWorkspace
	if err := e.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	if err = e.EndConversationWorkspaceUse(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	run, _ = e.repo.RunState(id)
	e.cleanupWorkspace(run, time.Now().UTC())
	if run, _ = e.repo.RunState(id); !run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("a recently used workspace was reclaimed")
	}

	// A workspace used after its release keeps the idle hour.
	now := time.Now().UTC()
	if err = e.repo.ReleaseWorkspace(id, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err = e.repo.TouchWorkspaceUse(id, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	e.cleanupWorkspace(run, now.Add(3*time.Second))
	if run, _ = e.repo.RunState(id); !run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("a workspace used again after release was reclaimed")
	}

	if err = e.repo.ReleaseWorkspace(id, now.Add(4*time.Second)); err != nil {
		t.Fatal(err)
	}
	e.cleanupWorkspace(run, now.Add(5*time.Second))
	if run, _ = e.repo.RunState(id); run.WorkspaceCleanedAt.IsZero() {
		t.Fatal("released workspace waited out the idle hour")
	}
	token, err = e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	defer e.EndConversationWorkspaceUse(context.Background(), id, token)
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md")); err != nil || string(body) != "uncommitted" {
		t.Fatalf("switching back lost files: %q %v", body, err)
	}
}

// Merge compatibility: child LOOPs now use their parent's checkout. Only the
// owning run may checkpoint/restore it; child completion must leave it intact.
func TestChildWorkspaceCheckpointBelongsToParent(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	parent, _ := e.repo.RunState(id)
	parent.Status = "running"
	if err := e.repo.PutRun(parent); err != nil {
		t.Fatal(err)
	}
	child := domain.Run{ID: "checkpoint-child", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ParentRunID: id, WorkspaceRunID: id}, Nodes: map[string]*domain.NodeRun{}}
	if err := e.repo.PutRun(child); err != nil {
		t.Fatal(err)
	}
	e.cleanupWorkspace(child, time.Now().UTC())
	if _, saved := e.repo.WorkspaceCheckpoint(child.ID); saved {
		t.Fatal("child archived the active parent checkout")
	}
	if data, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md")); err != nil || string(data) != "uncommitted" {
		t.Fatal("child cleanup removed parent files", err)
	}
	token, err := e.BeginConversationWorkspaceUse(child.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer e.EndConversationWorkspaceUse(context.Background(), child.ID, token)
	if err := e.EnsureConversationWorkspace(context.Background(), child.ID, token); err == nil {
		t.Fatal("child independently restored the parent checkout")
	}
}

// Chat leases are metadata, not evidence that an old checkout was archived.
func TestLegacyWorkspaceReplayAfterMainBotCreatedEmptyCheckpoint(t *testing.T) {
	t.Parallel()
	e, s := newRecoveryEngine(t)
	e.ConfigureExecution("test", "test", time.Minute, false)
	wf := domain.WorkflowDefinition{ID: "legacy-replay", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{{ID: "first", Type: "command", Command: "true"}, {ID: "second", Type: "command", Command: "true"}}, Edges: []domain.WorkflowEdge{{Source: "first", Target: "second", When: "success"}}}
	r := domain.Run{ID: "legacy-replay", Status: "succeeded", WorkflowID: wf.ID, WorkflowSnapshot: wf, WorkspaceCleanedAt: time.Now().UTC(), Nodes: map[string]*domain.NodeRun{"first": {NodeID: "first", Status: "succeeded", Attempt: 1, Output: "archived output"}, "second": {NodeID: "second", Status: "succeeded", Attempt: 1}}}
	if err := s.PutRun(r); err != nil {
		t.Fatal(err)
	}
	// Reproduce the failed Main Bot call made after a pre-upgrade cleanup.
	token, err := e.BeginConversationWorkspaceUse(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), r.ID, token); err == nil {
		t.Fatal("missing history was reported restored")
	}
	if err = e.RestoreConversationWorkspaceIfNeeded(context.Background(), r.ID); !errors.Is(err, repo.ErrWorkspaceInUse) {
		t.Fatalf("active Main Bot lease was bypassed: %v", err)
	}
	if err = e.EndConversationWorkspaceUse(context.Background(), r.ID, token); err != nil {
		t.Fatal(err)
	}
	meta, ok := s.WorkspaceCheckpoint(r.ID)
	if !ok || meta.SavedAt != nil {
		t.Fatalf("not an empty lease-only checkpoint: %+v", meta)
	}
	// This is the HTTP retry preflight, then the engine's own retry preflight.
	if err = e.RestoreConversationWorkspaceIfNeeded(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	if err = e.Retry(r.ID, "second", "重新执行", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RunState(r.ID)
	if got.Status != "running" || !got.WorkspaceCleanedAt.IsZero() || got.Nodes["first"].Attempt != 1 || got.Nodes["first"].Output != "archived output" || got.Nodes["second"].Status != "pending" {
		t.Fatalf("legacy replay failed: %+v", got)
	}
	// Skipping an absent snapshot must not create files or claim it was restored.
	if _, err = os.Stat(e.RunWorkspace(r.ID)); !os.IsNotExist(err) {
		t.Fatalf("legacy preflight fabricated a restored checkout: %v", err)
	}
}

func TestExecutionRestoreDoesNotIgnoreCorruptSavedCheckpoint(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	e.reconcileTerminalWorkspaceCleanup()
	if err := e.repo.DB.Model(&repo.WorkspaceCheckpoint{}).Where("run_id = ?", id).Update("sha256", "invalid").Error; err != nil {
		t.Fatal(err)
	}
	if err := e.RestoreConversationWorkspaceIfNeeded(context.Background(), id); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("corrupt saved data silently replaced: %v", err)
	}
	r, _ := e.repo.RunState(id)
	if r.WorkspaceCleanedAt.IsZero() || r.Status != "succeeded" {
		t.Fatal("corrupt checkpoint mutated run state")
	}
}

// A runner only checks repositories out on a prepare request, so opening a
// fresh chat workspace must ask for one before the first read.
func TestMaterializeRunnerConversationWorkspaceRequestsCheckout(t *testing.T) {
	e, s := newRecoveryEngine(t)
	if err := s.PutRunner(domain.Runner{ID: "chat-runner", RunnerVersion: domain.RunnerVersionConversationWorkspace, Status: domain.RunnerStatusOnline}); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: "chat-workspace", Kind: domain.RunKindWorkspace, Status: "waiting", Nodes: map[string]*domain.NodeRun{},
		WorkflowSnapshot: domain.WorkflowDefinition{ID: domain.ConversationWorkspaceWorkflowID, SandboxProfileID: "test-native"},
		ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: "chat-runner", RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared},
		Repositories:     []domain.RepositoryContext{{RepositoryID: "web", Name: "web", CloneURL: "https://git.example.com/team/web.git", BaseBranch: "main", WorkBranch: "feature/chat", WorkspaceDir: "web"}},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	var requests []domain.RunnerWorkspaceRequest
	busy := 1
	e.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		requests = append(requests, request)
		if busy > 0 {
			busy--
			return domain.RunnerWorkspaceResponse{Status: 409, Error: "workspace is in use; preparation waits for active execution or terminal to finish"}, nil
		}
		raw, _ := json.Marshal(runtime.WorkspacePreparationStatus{Status: "ready", Steps: []runtime.WorkspacePreparationStep{}})
		return domain.RunnerWorkspaceResponse{Payload: raw}, nil
	}
	if err := e.MaterializeConversationWorkspace(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 {
		t.Fatalf("busy runner must be retried once, got %d requests", len(requests))
	}
	got := requests[1]
	if got.Operation != domain.RunnerWorkspaceOperationPrepare || got.RefreshCleanRepositories || got.PreparationInvocation == nil || len(got.PreparationInvocation.Repositories) != 1 || got.PreparationInvocation.Repositories[0].WorkBranch != "feature/chat" || got.Sandbox == nil || got.Workflow == nil {
		t.Fatalf("checkout request = %+v", got)
	}

	// Git rejecting the clone names the fix instead of a raw git error.
	e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		return domain.RunnerWorkspaceResponse{Status: 400, Error: "prepare workspace repositories: git clone https://git.example.com/team/web.git: exit status 128 (fatal: Authentication failed)"}, nil
	}
	if err := e.MaterializeConversationWorkspace(context.Background(), run.ID); err == nil || !strings.Contains(err.Error(), "Git Token") {
		t.Fatalf("auth failure not explained: %v", err)
	}

	// Once a snapshot exists the workspace has been materialized; later tool
	// calls must not reach the runner again.
	saved := time.Now().UTC()
	if err := s.DB.Create(&repo.WorkspaceCheckpoint{RunID: run.ID, LastUsedAt: saved, SavedAt: &saved}).Error; err != nil {
		t.Fatal(err)
	}
	e.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		t.Fatalf("saved workspace re-prepared: %s", request.Operation)
		return domain.RunnerWorkspaceResponse{}, nil
	}
	if err := e.MaterializeConversationWorkspace(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
}

func TestConversationWorkspaceRetriesFailedSaveBeforeIdleReclamation(t *testing.T) {
	e, id := checkpointFixture(t)
	now := time.Now().UTC()
	token, err := e.repo.BeginWorkspaceUse(id, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.repo.MarkWorkspaceFollowUp(id, token, now); err != nil {
		t.Fatal(err)
	}
	if err = e.repo.FinishWorkspaceUse(id, token, now, nil, "cancelled checkpoint"); err != nil {
		t.Fatal(err)
	}
	meta, _ := e.repo.WorkspaceCheckpoint(id)
	if meta.SaveRetryAt == nil {
		t.Fatal("no retry scheduled")
	}
	run, _ := e.repo.RunState(id)
	managed, claimed, _, err := e.claimIdleConversationWorkspace(run, meta.SaveRetryAt.Add(time.Second))
	if err != nil || !managed || claimed {
		t.Fatalf("retry/reclaim result: %v %v %v", managed, claimed, err)
	}
	meta, _ = e.repo.WorkspaceCheckpoint(id)
	if meta.SavedAt == nil || meta.Error != "" || meta.LeaseToken != "" {
		t.Fatalf("retry did not finish cleanly: %+v", meta)
	}
	if _, err = os.Stat(filepath.Join(e.RunWorkspace(id), "README.md")); err != nil {
		t.Fatal("retry reclaimed active conversation files", err)
	}
}

func TestConversationWorkspaceRestoresOverPrecreatedEmptyAndAgentFlowDirectory(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"empty", "agentflow-only"} {
		t.Run(mode, func(t *testing.T) {
			e, id := checkpointFixture(t)
			e.reconcileTerminalWorkspaceCleanup()
			r, _ := e.repo.RunState(id)
			if r.WorkspaceCleanedAt.IsZero() {
				t.Fatal("precondition: workspace not reclaimed")
			}
			root := e.RunWorkspace(id)
			if err := os.MkdirAll(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if mode == "agentflow-only" {
				if err := os.MkdirAll(filepath.Join(root, ".agentflow", "hooks"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, ".agentflow", "hooks", "pre.json"), []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			token, err := e.BeginConversationWorkspaceUse(id)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
				t.Fatal(err)
			}
			defer e.EndConversationWorkspaceUse(context.Background(), id, token)

			body, err := os.ReadFile(filepath.Join(root, "README.md"))
			if err != nil || string(body) != "uncommitted" {
				t.Fatalf("snapshot not unpacked over %s directory: %q (%v)", mode, body, err)
			}
			r, _ = e.repo.RunState(id)
			if !r.WorkspaceCleanedAt.IsZero() {
				t.Fatal("cleanup marker not cleared after restore")
			}
		})
	}
}

func TestAcquireConversationEnvironmentRefusesUnrestoredReclaimedWorkspace(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	e.reconcileTerminalWorkspaceCleanup()
	if _, err := os.Lstat(e.RunWorkspace(id)); !os.IsNotExist(err) {
		t.Fatalf("precondition: reclaimed dir still exists: %v", err)
	}
	if _, err := e.EnsureWorkspaceReady(context.Background(), id); err == nil {
		t.Fatal("EnsureWorkspaceReady succeeded on unrestored reclaimed workspace")
	}
	if _, err := os.Lstat(e.RunWorkspace(id)); !os.IsNotExist(err) {
		t.Fatalf("EnsureWorkspaceReady pre-created empty dir before snapshot restore: %v", err)
	}
}

func TestEnsureRunBrowserRestoresReclaimedWorkspaceWithStaleRun(t *testing.T) {
	bin := t.TempDir()
	chromium := filepath.Join(bin, "chromium")
	script := `#!/bin/sh
profile=
for arg in "$@"; do
  case "$arg" in --user-data-dir=*) profile="${arg#*=}";; esac
done
mkdir -p "$profile"
printf '9224\n/devtools/browser/stale\n' > "$profile/DevToolsActivePort"
exec sleep 30
`
	if err := os.WriteFile(chromium, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "playwright-mcp"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CHROMIUM", chromium)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	e, id := checkpointFixture(t)
	// Use the host Chromium stub above. The default Docker profile would
	// build a real sidecar and never see the test executables on PATH.
	run, ok := e.repo.RunState(id)
	if !ok {
		t.Fatal("fixture run missing")
	}
	run.WorkflowSnapshot.SandboxProfileID = repo.TestNativeSandboxID
	if err := e.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = runtime.HandleBrowser(context.Background(), id, domain.BrowserRequest{Operation: "stop"})
		_ = e.releaseRunEnvironment(id, true)
	})
	e.reconcileTerminalWorkspaceCleanup()
	staleRun, ok := e.repo.RunState(id)
	if !ok || staleRun.WorkspaceCleanedAt.IsZero() {
		t.Fatalf("precondition: expected reclaimed run, got %+v (ok=%v)", staleRun, ok)
	}

	if err := e.ensureRunBrowser(context.Background(), staleRun); err != nil {
		t.Fatalf("ensureRunBrowser with stale reclaimed run failed: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatalf("restored README.md = %q (%v)", body, err)
	}
	fresh, _ := e.repo.RunState(id)
	if !fresh.WorkspaceCleanedAt.IsZero() {
		t.Fatal("cleanup marker not cleared after ensureRunBrowser restore")
	}
}

func bindConversationWorkspaceHost(t *testing.T, e *Engine, id, host, root string) {
	t.Helper()
	if err := e.repo.DB.Table("runs").Where("id = ?", id).Updates(map[string]any{
		"status": "waiting", "workspace_host": host, "workspace_root": root,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestConversationWorkspaceKeepsCheckoutWhenBoundHostIsGone(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	bindConversationWorkspaceHost(t, e, id, "dead-host", e.sandboxes.Root())
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
	run, _ := e.repo.RunState(id)
	if run.WorkspaceHost != e.workspaceHost || run.WorkspaceRoot != e.sandboxes.Root() {
		t.Fatalf("checkout not rebound: host=%s root=%s", run.WorkspaceHost, run.WorkspaceRoot)
	}
	body, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatalf("local checkout lost: %q %v", body, err)
	}
}

func TestConversationWorkspaceRefusesLiveForeignBind(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	bindConversationWorkspaceHost(t, e, id, "live-host", e.sandboxes.Root())
	if err := e.repo.HeartbeatEngineInstance(repo.EngineInstance{InstanceID: "live-host", Role: "worker", WorkspaceHost: "live-host", ControlURL: "http://127.0.0.1:9"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); !errors.Is(err, ErrConversationWorkspaceBound) {
		t.Fatal(err)
	}
	run, _ := e.repo.RunState(id)
	if run.WorkspaceHost != "live-host" {
		t.Fatalf("live bind moved to %s", run.WorkspaceHost)
	}
	body, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md"))
	if err != nil || string(body) != "uncommitted" {
		t.Fatalf("live checkout touched: %q %v", body, err)
	}
}

func TestConversationWorkspaceRestoresSnapshotWhenBoundHostIsGone(t *testing.T) {
	t.Parallel()
	for name, sameRoot := range map[string]bool{"different root": false, "same root with empty checkout": true} {
		t.Run(name, func(t *testing.T) {
			e, id := checkpointFixture(t)
			token, err := e.BeginConversationWorkspaceUse(id)
			if err != nil {
				t.Fatal(err)
			}
			archive, err := runtime.CreateWorkspaceCheckpoint(e.RunWorkspace(id))
			if err != nil {
				t.Fatal(err)
			}
			if err = e.repo.SaveWorkspaceCheckpoint(id, token, time.Now().UTC(), archive); err != nil {
				t.Fatal(err)
			}
			if err = os.RemoveAll(e.RunWorkspace(id)); err != nil {
				t.Fatal(err)
			}
			boundRoot := "/gone"
			if sameRoot {
				boundRoot = e.sandboxes.Root()
				if err := os.MkdirAll(filepath.Join(e.RunWorkspace(id), ".agentflow"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			bindConversationWorkspaceHost(t, e, id, "dead-host", boundRoot)
			if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(filepath.Join(e.RunWorkspace(id), "README.md"))
			if err != nil || string(body) != "uncommitted" {
				t.Fatalf("snapshot not restored: %q %v", body, err)
			}
			run, _ := e.repo.RunState(id)
			if run.WorkspaceHost != e.workspaceHost || run.WorkspaceRoot != e.sandboxes.Root() {
				t.Fatalf("snapshot restore left host=%s root=%s", run.WorkspaceHost, run.WorkspaceRoot)
			}
		})
	}
}

func TestConversationWorkspaceReportsLossWhenNothingSurvived(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	if err := os.RemoveAll(e.RunWorkspace(id)); err != nil {
		t.Fatal(err)
	}
	bindConversationWorkspaceHost(t, e, id, "dead-host", "/gone")
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); !errors.Is(err, ErrConversationWorkspaceLost) {
		t.Fatal(err)
	}
	run, _ := e.repo.RunState(id)
	if run.WorkspaceHost != e.workspaceHost || run.WorkspaceRoot != e.sandboxes.Root() {
		t.Fatalf("lost workspace not rebound: host=%s root=%s", run.WorkspaceHost, run.WorkspaceRoot)
	}
	if _, err = os.Stat(e.RunWorkspace(id)); err != nil {
		t.Fatal(err)
	}
	if err = e.EnsureConversationWorkspace(context.Background(), id, token); err != nil {
		t.Fatal(err)
	}
}
