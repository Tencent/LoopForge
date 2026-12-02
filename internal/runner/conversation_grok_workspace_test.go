package runner

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGrokWorkspaceLeaseFencesAndQuarantines(t *testing.T) {
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}}
	req := domain.RunnerWorkspaceRequest{RunID: "test-loop", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared}
	run := func(ctx context.Context) error {
		if d.requestGate(req).TryRLock() {
			d.requestGate(req).RUnlock()
			t.Fatal("runner work was not fenced")
		}
		if !d.grokWorkspaceQuarantined(req.RunID) {
			t.Fatal("durable active marker missing")
		}
		if release, ok := d.admitGrokWorkspaceAccess(req.RunID); ok {
			release()
			t.Fatal("workspace RPC bypassed outer admission fence")
		}
		return nil
	}
	if err := d.runGrokWorkspaceWithLease(t.Context(), req, run); err != nil {
		t.Fatal(err)
	}
	if d.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("clean turn left a marker")
	}
	if err := d.runGrokWorkspaceWithLease(t.Context(), req, func(context.Context) error { return runtime.ErrACPTerminalCleanup }); !errors.Is(err, runtime.ErrACPTerminalCleanup) {
		t.Fatal(err)
	}
	if !d.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("uncertain teardown did not quarantine lease")
	}
	restarted := &Daemon{cfg: d.cfg}
	if !restarted.grokWorkspaceQuarantined(req.RunID) {
		t.Fatal("quarantine lost across restart")
	}
	if err := restarted.runGrokWorkspaceWithLease(t.Context(), req, func(context.Context) error { t.Fatal("quarantined workspace reused"); return nil }); err == nil {
		t.Fatal("quarantined workspace accepted")
	}
}

func TestRunnerGrokWorkspaceACPRealCLI(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	if os.Getenv("LOOPFORGE_GROK_ACP_LIVE_TEST") != "1" {
		t.Skip("requires dedicated authenticated public Grok profile")
	}
	bin, profile := os.Getenv("LOOPFORGE_GROK_ACP_TEST_BIN"), os.Getenv("LOOPFORGE_GROK_ACP_TEST_PROFILE")
	if bin == "" || profile == "" {
		t.Fatal("test binary/profile required")
	}
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root, DisableRunSandboxReuse: true, GrokACPBinary: bin, GrokACPProfile: profile}}
	workspace := filepath.Join(root, "runs", "test-loop", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("loop-acp-%d", time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(workspace, "input.txt"), []byte(nonce), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := runtime.NewConversationProcessID()
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("e", 64)
	req := domain.RunnerWorkspaceRequest{RunID: "test-loop", RunStatus: "succeeded", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Sandbox: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: domain.SandboxDriverNative}}}
	start := runtime.ConversationProcessRequest{Operation: "start", ID: id, SessionKey: key, GrokWorkspace: &runtime.GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "01234567-89ab-4cde-8fab-0123456789ab", SystemPrompt: "You are a LoopForge test workspace agent. Use only delegated tools.", Prompt: "Read input.txt and write exactly its content to output.txt. Wait for the write to finish, then execute cat output.txt via the terminal tool and report its output."}}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	req.Conversation = conversationRequest(t, start)
	got := d.conversationProcess(ctx, req)
	if got.Status != 200 {
		t.Fatalf("start: %+v", got)
	}
	var output strings.Builder
	after := int64(0)
	for ctx.Err() == nil {
		req.Conversation = conversationRequest(t, runtime.ConversationProcessRequest{Operation: "poll", SessionKey: key, ID: id, After: after})
		got = d.conversationProcess(ctx, req)
		if got.Status != 200 {
			t.Fatalf("poll: %+v", got)
		}
		var result runtime.ConversationProcessResult
		if err := json.Unmarshal(got.Payload, &result); err != nil {
			t.Fatal(err)
		}
		after = result.Sequence
		for _, ev := range result.Events {
			output.WriteString(ev.Message)
		}
		if result.Done {
			if result.Error != "" {
				t.Fatal(result.Error)
			}
			data, err := os.ReadFile(filepath.Join(workspace, "output.txt"))
			if err != nil || strings.TrimSpace(string(data)) != nonce || !strings.Contains(output.String(), nonce) {
				t.Fatal("Runner did not relay delegated workspace result")
			}
			if d.grokWorkspaceQuarantined(req.RunID) {
				t.Fatal("verified Runner turn retained lease")
			}
			t.Log("real Runner typed request, workspace edit, poll and lease cleanup passed")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal(ctx.Err())
}

func TestGrokWorkspaceManualTaskUsesActualOwnerGate(t *testing.T) {
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}}
	workspace := filepath.Join(root, "runs", "owner-loop", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(workspace, alias); err != nil {
		t.Skip(err)
	}
	for _, path := range []string{workspace, alias, "runs/owner-loop/workspace"} {
		if got := d.taskGateKey(domain.RunnerTask{Workspace: path}); got != "owner-loop" {
			t.Fatalf("manual task gate=%q", got)
		}
	}
}

// This opt-in integration exercise uses the real HTTP router, authenticated
// owner session, daemon control connection and pinned Grok CLI. All platform
// records and source files live in temporary test storage.
func TestGrokACPHTTPRunnerLive(t *testing.T) {
	if os.Getenv("LOOPFORGE_GROK_ACP_LIVE_TEST") != "1" {
		t.Skip("requires authenticated public Grok profile")
	}
	bin, profile := os.Getenv("LOOPFORGE_GROK_ACP_TEST_BIN"), os.Getenv("LOOPFORGE_GROK_ACP_TEST_PROFILE")
	if bin == "" || profile == "" {
		t.Fatal("test binary/profile required")
	}
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", t.TempDir())
	server, st, _ := newDaemonTestServer(t)
	client := &http.Client{Timeout: 3 * time.Minute}
	var cookie *http.Cookie
	call := func(method, route string, body any) (int, []byte, []*http.Cookie) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequest(method, server.URL+route, strings.NewReader(string(payload)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", server.URL)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data, resp.Cookies()
	}
	status, _, cookies := call("POST", "/api/auth/register", map[string]string{"login": "grok-acp-live-owner", "password": "test-only-fresh-password-12"})
	if status != 200 || len(cookies) == 0 {
		t.Fatalf("test login status %d", status)
	}
	cookie = cookies[0]
	owner, ok := st.UserByLoginName("grok-acp-live-owner")
	if !ok {
		t.Fatal("test owner missing")
	}
	const projectID, runID, chatID = "grok-acp-project", "grok-acp-loop", "grok-acp-chat"
	if err := st.PutProject(domain.Project{ID: projectID, Name: "Grok ACP live fixture", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	daemon, err := New(Config{ServerURL: server.URL, BootstrapToken: "boot-secret", StatePath: filepath.Join(t.TempDir(), "state.json"), Name: "grok-acp-live", DefaultWorkspaceRoot: root, MaxConcurrency: 1, HeartbeatInterval: time.Second, LongPollTimeout: time.Second, DisableAutoUpdate: true, DisableRunSandboxReuse: true, GrokACPBinary: bin, GrokACPProfile: profile})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = daemon.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("live test Runner did not stop")
		}
	})
	var row domain.Runner
	waitFor(t, 70*time.Second, "actual ACP Runner registration", func() bool {
		for _, r := range st.Runners() {
			if r.Name == "grok-acp-live" && r.Status == domain.RunnerStatusOnline {
				row = r
				return true
			}
		}
		return false
	})
	capOK := false
	for _, r := range row.Runtimes {
		if r.Provider == "grok" {
			for _, cap := range r.Capabilities {
				if cap == domain.RuntimeCapabilityGrokWorkspace {
					capOK = true
				}
			}
		}
	}
	if !capOK {
		t.Fatal("actual opted-in Runner did not advertise ACP workspace")
	}
	row.OwnerUserID = owner.ID
	if err := st.PutRunner(row); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDefaultRunner(owner.ID, row.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: runID, Status: "succeeded", WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID}, ExecutionContext: domain.TelemetryContext{ProjectID: projectID, ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: row.ID, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared}, Nodes: map[string]*domain.NodeRun{}}
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "runs", runID, "workspace")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	nonce := fmt.Sprintf("lf-http-acp-%d", time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(path, "input.txt"), []byte(nonce), 0600); err != nil {
		t.Fatal(err)
	}
	execution := &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: row.ID}
	session := domain.AssistantSession{ID: chatID, UserID: owner.ID, ProjectID: projectID, Title: "ACP live fixture", Model: "grok:grok-4.7", Executor: "grok", RuntimeMode: domain.AssistantModePlatform, ExecutionTarget: execution}
	if err := st.PutAssistantSession(owner.ID, session); err != nil {
		t.Fatal(err)
	}
	status, data, _ := call("PUT", "/api/assistant/sessions/"+chatID+"/mode", map[string]string{"mode": "workspace", "workspaceRunId": runID})
	if status != 200 {
		t.Fatalf("bind failed (%d): %s", status, data)
	}
	status, data, _ = call("POST", "/api/assistant/chat", map[string]any{"sessionId": chatID, "projectId": projectID, "model": "grok:grok-4.7", "executor": "grok", "executionTarget": execution, "messages": []map[string]string{{"role": "user", "content": "Read input.txt using delegated read_file, write its exact contents to output.txt using delegated Write. Wait for the write to finish then run cat output.txt using delegated terminal and report its output."}}})
	if status != 200 {
		t.Fatalf("actual ACP HTTP turn failed (%d): %s", status, data)
	}
	edited, err := os.ReadFile(filepath.Join(path, "output.txt"))
	if err != nil || strings.TrimSpace(string(edited)) != nonce || !strings.Contains(string(data), nonce) {
		t.Fatalf("HTTP turn did not verify delegated source edit and output (response=%s)", data)
	}
	if daemon.grokWorkspaceQuarantined(runID) {
		t.Fatal("successful HTTP turn retained Runner lease")
	}
	// The HTTP reply hands its lease off to background checkpointing; keep
	// the fixture Runner alive until that save finishes.
	waitFor(t, 40*time.Second, "workspace checkpoint lease handoff", func() bool {
		meta, ok := st.WorkspaceCheckpoint(runID)
		return ok && meta.LeaseToken == ""
	})
	meta, _ := st.WorkspaceCheckpoint(runID)
	if meta.Error != "" || meta.SavedAt == nil {
		t.Fatalf("workspace checkpoint not saved: %s", meta.Error)
	}
	t.Log("authenticated HTTP mode bind, chat, actual Runner control, real file/terminal and cleanup passed")
}

func TestGrokWorkspaceTypedRequestRejectsUnsupportedAndUnverified(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	root := t.TempDir()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root, DisableRunSandboxReuse: true, GrokACPBinary: filepath.Join(root, "fake-grok"), GrokACPProfile: filepath.Join(root, "profile")}}
	if err := os.MkdirAll(filepath.Join(d.cfg.GrokACPProfile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(root, "runs", "loop", "workspace")
	if err := os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	request := domain.RunnerWorkspaceRequest{RunID: "loop", RunStatus: "succeeded", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, Sandbox: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: domain.SandboxDriverNative}}}
	id, err := runtime.NewConversationProcessID()
	if err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("d", 64)
	start := runtime.ConversationProcessRequest{Operation: "start", ID: id, SessionKey: key, GrokWorkspace: &runtime.GrokWorkspaceTurn{Model: "grok-4.7", SessionID: "12345678-1234-4234-8234-123456789012", Prompt: "test"}}
	for _, mutate := range []func(*domain.RunnerWorkspaceRequest, *runtime.ConversationProcessRequest){
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) { c.Token = "secret" },
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) {
			c.Command = &runtime.ConversationCommand{}
		},
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) { r.RunStatus = "running" },
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) { r.RunKind = "workspace" },
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) {
			r.WorkspaceRunID = "different"
		},
		func(r *domain.RunnerWorkspaceRequest, c *runtime.ConversationProcessRequest) { r.Sandbox = nil },
	} {
		r, c := request, start
		mutate(&r, &c)
		if res := d.startGrokWorkspace(t.Context(), root, workspace, r, c); res.Status != 400 {
			t.Fatalf("unexpected invalid request status %d", res.Status)
		}
	}
	d.cfg.DisableRunSandboxReuse = false
	if res := d.startGrokWorkspace(t.Context(), root, workspace, request, start); res.Status != 409 {
		t.Fatalf("sandbox reuse gate %d", res.Status)
	}
	d.cfg.DisableRunSandboxReuse = true
	marker, _ := d.grokWorkspaceMarker(request.RunID)
	if err := os.MkdirAll(filepath.Dir(marker), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if res := d.startGrokWorkspace(t.Context(), root, workspace, request, start); res.Status == 200 {
		t.Fatal("active marker ignored")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	bad := start
	bad.ID = "bad"
	if res := d.startGrokWorkspace(t.Context(), root, workspace, request, bad); res.Status != 400 {
		t.Fatal("invalid process ID accepted")
	}
	request.Conversation = conversationRequest(t, start)
	if res := d.conversationProcess(t.Context(), request); res.Status != 200 {
		t.Fatalf("typed start rejected: %+v", res)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		request.Conversation = conversationRequest(t, runtime.ConversationProcessRequest{Operation: "poll", ID: id, SessionKey: key})
		res := d.conversationProcess(ctx, request)
		if res.Status != 200 {
			t.Fatalf("poll: %+v", res)
		}
		var result runtime.ConversationProcessResult
		if err := json.Unmarshal(res.Payload, &result); err != nil {
			t.Fatal(err)
		}
		if result.Done {
			if result.Error == "" || d.grokWorkspaceQuarantined(request.RunID) {
				t.Fatal("unverified binary succeeded or leaked lease")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("unverified CLI did not terminate")
}
