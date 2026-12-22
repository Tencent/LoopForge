package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func takeoverFixture(t *testing.T, paused bool) (*Engine, domain.Run, string) {
	t.Helper()
	_, s := cvEEngine(t)
	e := New(s, runtime.NewManager(t.TempDir()))
	e.executeRuns = false
	r := domain.Run{ID: "handoff-run", WorkflowID: "handoff", Status: "waiting", PauseRequested: paused, WorkflowSnapshot: domain.WorkflowDefinition{
		ID: "handoff", SandboxSnapshot: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: "native", Driver: "native"}},
		Nodes: []domain.WorkflowNode{
			{ID: "edit", Type: "agent", MetricStage: "development"},
			{ID: "review", Type: "agent", MetricStage: "testing", RejectTo: "edit"},
			{ID: "accept", Type: "approval", RejectTo: "edit"},
			{ID: "mr", Type: "agent"},
		}, Edges: []domain.WorkflowEdge{{Source: "edit", Target: "review"}, {Source: "review", Target: "accept"}, {Source: "accept", Target: "mr"}},
	}, Nodes: map[string]*domain.NodeRun{
		"edit":   {NodeID: "edit", Status: "succeeded", Attempt: 2, ReworkCount: 1},
		"review": {NodeID: "review", Status: "succeeded", Attempt: 2},
		"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1},
		"mr":     {NodeID: "mr", Status: "pending"},
	}}
	if paused {
		r.Nodes["edit"].Status = "waiting_approval"
		r.Nodes["edit"].Activity = "已由用户暂停"
		r.Nodes["review"].Status = "pending"
		r.Nodes["accept"].Status = "pending"
	}
	cvEPutRun(t, e, r)
	root := e.RunWorkspace(r.ID)
	writeSOPIdleFile(t, root)
	r, _ = s.RunState(r.ID)
	return e, r, root
}

func takeAction(t *testing.T, e *Engine, id, action string) domain.Run {
	t.Helper()
	r, _ := e.repo.RunState(id)
	if err := e.HandoffWorkspace(t.Context(), id, r.Revision, 7, "Editor", action, "check changes"); err != nil {
		t.Fatalf("%s: %v", action, err)
	}
	r, _ = e.repo.RunState(id)
	return r
}

func TestTakeoverFencesAllDecisionsAndIdleReclaim(t *testing.T) {
	e, before, root := takeoverFixture(t, false)
	r := takeAction(t, e, before.ID, "claim")
	now := time.Now().UTC()
	if !r.WorkspaceTakeover.Protected(now.Add(7*time.Hour)) || r.WorkspaceTakeover.Protected(now.Add(9*time.Hour)) || r.HumanEditable() {
		t.Fatalf("missing protection: %+v", r.WorkspaceTakeover)
	}
	for action, fn := range map[string]func() error{
		"approval":     func() error { return e.Approve(r.ID, "accept", "") },
		"reject":       func() error { return e.Reject(r.ID, domain.RejectRequest{NodeID: "accept", TargetID: "edit"}) },
		"retry":        func() error { return e.Retry(r.ID, "review", "", "") },
		"cancel":       func() error { return e.Cancel(r.ID) },
		"resume":       func() error { return e.ResumePaused(r.ID, "") },
		"mainBot":      func() error { _, err := e.BeginConversationWorkspaceUse(r.ID); return err },
		"stale worker": func() error { return e.repo.PutRun(before) },
		"other actor":  func() error { return e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 12, "Other", "renew", "") },
		"stale lease":  func() error { return e.HandoffWorkspace(t.Context(), r.ID, before.Revision, 7, "Editor", "return", "") },
	} {
		if err := fn(); err == nil {
			t.Fatal("not blocked: " + action)
		}
	}
	e.cleanupWorkspace(r, now.Add(4*time.Hour))
	if _, err := os.Stat(filepath.Join(root, "kept.txt")); err != nil {
		t.Fatal(err)
	}
	next := takeAction(t, e, r.ID, "renew")
	if next.WorkspaceTakeover.Until.Before(r.WorkspaceTakeover.Until) || next.Revision <= r.Revision {
		t.Fatal("renewal failed")
	}
	unchanged := takeAction(t, e, r.ID, "return")
	if unchanged.WorkspaceTakeover != nil || unchanged.Status != "waiting" || unchanged.Nodes["accept"].Attempt != 1 || unchanged.Nodes["edit"].ReworkCount != 1 {
		t.Fatal("return advanced the run")
	}
}

func TestTakeoverDetectsRepositoryChangesAndReviewOnly(t *testing.T) {
	for _, kind := range []string{"untracked", "staged", "unstaged", "commit", "index-only"} {
		t.Run(kind, func(t *testing.T) {
			e, r, root := takeoverFixture(t, false)
			git := func(dir string, args ...string) {
				t.Helper()
				c := exec.Command("git", args...)
				c.Dir = dir
				c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=test", "GIT_COMMITTER_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_EMAIL=test@example.com")
				if out, err := c.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v", out, err)
				}
			}
			write := func(dir, file, text string) {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"one", "two", "three"} {
				dir := filepath.Join(root, name)
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				git(dir, "init", "-q")
				write(dir, "code", "base")
				git(dir, "add", "code")
				git(dir, "commit", "-qm", "base")
				write(dir, "code", "edit")
				git(dir, "add", "code")
			}
			r = takeAction(t, e, r.ID, "claim")
			dir := filepath.Join(root, "three")
			switch kind {
			case "untracked":
				write(dir, "new", "extra")
			case "commit":
				git(dir, "commit", "-qm", "edit")
			case "index-only":
				git(dir, "restore", "--staged", "code")
			case "unstaged":
				write(dir, "code", "diff")
			case "staged":
				write(dir, "code", "diff")
				git(dir, "add", "code")
			}
			if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "return", ""); err == nil || !strings.Contains(err.Error(), "工作区已变化") {
				t.Fatalf("stale approval: %v", err)
			}
			next := takeAction(t, e, r.ID, "review")
			if next.WorkspaceTakeover != nil || !next.Nodes["review"].ApprovalReviewOnly || next.Nodes["accept"].Status != "pending" || next.Nodes["edit"].ReworkCount != 1 || next.Nodes["mr"].Attempt != 0 {
				t.Fatalf("bad handback: %+v", next.Nodes)
			}
			if err := e.Approve(r.ID, "accept", ""); err == nil {
				t.Fatal("old gate accepted")
			}
		})
	}
}

func TestTakeoverPausedAndDevelop(t *testing.T) {
	for _, action := range []string{"develop", "resume"} {
		t.Run(action, func(t *testing.T) {
			e, r, _ := takeoverFixture(t, action == "resume")
			takeAction(t, e, r.ID, "claim")
			got := takeAction(t, e, r.ID, action)
			if got.Status != "running" || got.PauseRequested || got.WorkspaceTakeover != nil || got.Nodes["edit"].Status != "pending" || got.Nodes["edit"].ReworkCount != 1 || got.Nodes["mr"].Attempt != 0 {
				t.Fatalf("not handed back: %+v", got)
			}
		})
	}
}

func TestTakeoverPausesOnlyTheDisplayedDevelopmentAttempt(t *testing.T) {
	e, r, _ := takeoverFixture(t, false)
	e.executeRuns = true
	r.Status = "running"
	r.Nodes["edit"].Status = "running"
	r.Nodes["review"].Status = "pending"
	r.Nodes["accept"].Status = "pending"
	cvEPutRun(t, e, r)
	if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "pause_claim", ""); !errors.Is(err, ErrNodeDecisionChanged) {
		t.Fatalf("stale pause: %v", err)
	}
	r = takeAction(t, e, r.ID, "pause_claim")
	if !r.PauseRequested || r.Status != "waiting" || r.WorkspaceTakeover == nil || !isUserPausedNode(r.Nodes["edit"]) {
		t.Fatalf("not paused %+v", r.Nodes["edit"])
	}
	if err := e.ResumePaused(r.ID, ""); !errors.Is(err, repo.ErrWorkspaceTaken) {
		t.Fatalf("resume: %v", err)
	}
}

func TestTakeoverFullReviewCycle(t *testing.T) {
	_, s := cvEEngine(t)
	agent := domain.AgentDefinition{ID: "takeover-reviewer", Name: "Reviewer", ExecutorID: "mock", Prompt: "Check workspace changes"}
	if err := s.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "takeover-cycle", Name: "Manual edits", SandboxProfileID: "test-native", Nodes: []domain.WorkflowNode{
		{ID: "edit", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MetricStage: "development", MaxAttempts: 1},
		{ID: "review", Type: "agent", AgentID: agent.ID, ExecutorID: "mock", MetricStage: "testing", MaxAttempts: 1, RejectTo: "edit"},
		{ID: "accept", Type: "approval", RejectTo: "edit"},
		{ID: "deliver", Type: "script", ScriptLanguage: "shell", Script: "exit 1"},
	}, Edges: []domain.WorkflowEdge{
		{ID: "1", Source: "edit", Target: "review", When: "success"},
		{ID: "2", Source: "review", Target: "accept", When: "success"},
		{ID: "3", Source: "accept", Target: "deliver", When: "success"},
	}}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManager(t.TempDir()))
	r, err := e.Start(wf.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, r.ID, "waiting")
	root := e.RunWorkspace(r.ID)
	writeSOPIdleFile(t, root)
	takeAction(t, e, r.ID, "claim")
	if err = os.WriteFile(filepath.Join(root, "kept.txt"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	takeAction(t, e, r.ID, "review")
	waitFor(t, s, r.ID, "waiting")
	got, _ := s.RunState(r.ID)
	data, err := os.ReadFile(filepath.Join(root, "kept.txt"))
	if err != nil || string(data) != "external" || got.WorkspaceTakeover != nil || got.Nodes["edit"].Attempt != 1 || got.Nodes["review"].Attempt != 2 || got.Nodes["accept"].Attempt != 2 || got.Nodes["deliver"].Attempt != 0 {
		t.Fatalf("wrong replay state: %s / %+v", data, got.Nodes)
	}
}

func TestTakeoverRestoreAndExpiry(t *testing.T) {
	e, r, root := takeoverFixture(t, false)
	e.cleanupWorkspace(r, time.Now().Add(2*time.Hour))
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("expected reclaimed directory")
	}
	r = takeAction(t, e, r.ID, "claim")
	if !r.WorkspaceCleanedAt.IsZero() {
		t.Fatal("not restored")
	}
	if err := os.WriteFile(filepath.Join(root, "kept.txt"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	after := r.WorkspaceTakeover.Until.Add(time.Hour)
	e.cleanupWorkspace(r, after)
	got, _ := e.repo.RunState(r.ID)
	if got.WorkspaceCleanedAt.IsZero() || got.WorkspaceTakeover == nil || got.Status != "waiting" {
		t.Fatal("expired checkout not archived or stale approval unlocked")
	}
	if !errors.Is(e.Approve(r.ID, "accept", ""), repo.ErrWorkspaceTaken) {
		t.Fatal("expired protection approved")
	}
	meta, _ := e.repo.WorkspaceCheckpoint(r.ID)
	if meta.SavedAt == nil || meta.Error != "" {
		t.Fatalf("no snapshot: %s", meta.Error)
	}
	// Advance the persisted clock as well as the sweep clock. A new claim
	// must not bless changes made by the previous editor as the baseline.
	if err := e.repo.DB.Exec("UPDATE runs SET workspace_takeover = json_set(workspace_takeover, '$.until', ?) WHERE id = ?", time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), r.ID).Error; err != nil {
		t.Fatal(err)
	}
	r = takeAction(t, e, r.ID, "claim")
	if b, err := os.ReadFile(filepath.Join(root, "kept.txt")); err != nil || string(b) != "changed" {
		t.Fatalf("lost edit: %s %v", b, err)
	}
	if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "return", ""); err == nil {
		t.Fatal("new claim erased previous edits")
	}
}

func TestTakeoverConcurrentClaimAndStaleApproval(t *testing.T) {
	e, r, _ := takeoverFixture(t, false)
	type result struct {
		actor int64
		err   error
	}
	done := make(chan result, 2)
	for _, actor := range []int64{7, 8} {
		go func() {
			done <- result{actor, e.HandoffWorkspace(t.Context(), r.ID, r.Revision, actor, "Editor", "claim", "")}
		}()
	}
	first, second := <-done, <-done
	if (first.err == nil) == (second.err == nil) {
		t.Fatalf("expected exactly one claim: %v %v", first.err, second.err)
	}
	if first.err != nil {
		first = second
	}
	held, _ := e.repo.RunState(r.ID)
	if held.WorkspaceTakeover == nil || held.WorkspaceTakeover.OwnerID != first.actor {
		t.Fatal("wrong owner")
	}
	if err := e.repo.PutRunAtRevision(r, r.Revision); !errors.Is(err, repo.ErrRunDecisionStale) {
		t.Fatalf("stale approval: %v", err)
	}
	// The transaction must retain the reservation if dispatch cannot commit.
	if err := e.repo.DB.Exec("CREATE TRIGGER fail_handoff BEFORE UPDATE OF status ON runs WHEN NEW.status='running' BEGIN SELECT RAISE(ABORT, 'not admitted'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := e.HandoffWorkspace(t.Context(), r.ID, held.Revision, first.actor, "Editor", "review", ""); err == nil {
		t.Fatal("expected failure")
	}
	current, _ := e.repo.RunState(r.ID)
	if current.WorkspaceTakeover == nil || current.Revision != held.Revision || current.Status != "waiting" {
		t.Fatal("failed activation released the takeover")
	}
}

func TestTakeoverRunnerUsesExistingExportAndFailsClosed(t *testing.T) {
	e, r, _ := takeoverFixture(t, false)
	r.ExecutionContext = domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: "r1", ExecutionPinned: true}
	cvEPutRun(t, e, r)
	calls := 0
	e.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		calls++
		switch req.Operation {
		case domain.RunnerWorkspaceOperationCheckpointExport:
			data, _ := json.Marshal(domain.WorkspaceCheckpointTransfer{ID: "export", Size: 1234, SHA256: strings.Repeat("a", 64)})
			return domain.RunnerWorkspaceResponse{Status: 200, Payload: data}, nil
		case domain.RunnerWorkspaceOperationCheckpointClose:
			return domain.RunnerWorkspaceResponse{Status: 200}, nil
		default:
			t.Fatalf("unexpected operation %s", req.Operation)
			return domain.RunnerWorkspaceResponse{}, nil
		}
	}
	r = takeAction(t, e, r.ID, "claim")
	if calls != 2 {
		t.Fatalf("export + close: %d", calls)
	}
	e.WorkspaceCheckpointTransport = func(context.Context, domain.Run, domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		return domain.RunnerWorkspaceResponse{}, errors.New("offline")
	}
	if err := e.HandoffWorkspace(t.Context(), r.ID, r.Revision, 7, "Editor", "return", ""); err == nil {
		t.Fatal("offline runner released")
	}
	got, _ := e.repo.RunState(r.ID)
	if got.WorkspaceTakeover == nil {
		t.Fatal("lost reservation")
	}
}
