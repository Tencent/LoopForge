package runner

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

func TestClaimSSHKnownHostsFitsAfterLegacyPayload(t *testing.T) {
	response := struct {
		Task domain.RunnerTask `json:"task"`
	}{Task: domain.RunnerTask{ID: "large-ssh-task"}}
	empty, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	response.Task.Prompt = strings.Repeat("x", (8<<20)-len(empty)-32)
	const pin = "[gitlab.example.org]:2222 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n"
	response.Task.GitSSHKnownHosts = &domain.GitSSHKnownHosts{Entries: pin}
	body, err := json.Marshal(response)
	if err != nil || len(body) <= 8<<20 {
		t.Fatalf("claim response is %d bytes: %v", len(body), err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ClaimRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.SupportsGitSSHKnownHosts || !req.SupportsDockerSandboxLimits {
			t.Errorf("claim did not advertise SSH host pin and Docker limit support: %v", err)
		}
		if r.Header.Get(domain.RunnerPrivilegedSandboxHeader) != "1" {
			t.Error("claim did not advertise privileged sandbox setting support")
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()
	task, claimed, err := NewClient(server.URL).Claim(t.Context(), ClaimRequest{AvailableRuntimes: []string{"mock"}})
	if err != nil || !claimed || task.GitSSHKnownHosts == nil || task.GitSSHKnownHosts.Entries != pin {
		t.Fatalf("claim did not decode the extended response, claimed = %v, err = %v", claimed, err)
	}
}

func TestClaimDecodesSkillFilesAtUploadLimits(t *testing.T) {
	files := map[string][]byte{}
	for remaining, i := domain.SkillTotalMaxBytes, 0; remaining > 0; i++ {
		size := min(remaining, domain.SkillFileMaxBytes)
		files[fmt.Sprintf("assets/%d.bin", i)] = bytes.Repeat([]byte{byte(i + 1)}, int(size))
		remaining -= size
	}
	response := struct {
		Task domain.RunnerTask `json:"task"`
	}{Task: domain.RunnerTask{ID: "large-skill-task", Invocation: &domain.RunnerInvocation{
		Assets: domain.AgentAssetBundle{SkillFiles: map[string]map[string][]byte{"big-skill": files}},
	}}}
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	task, claimed, err := NewClient(server.URL).Claim(t.Context(), ClaimRequest{AvailableRuntimes: []string{"mock"}})
	if err != nil || !claimed || task.Invocation == nil {
		t.Fatalf("claim with %d bytes of skill files failed, claimed = %v, err = %v", domain.SkillTotalMaxBytes, claimed, err)
	}
	got := task.Invocation.Assets.SkillFiles["big-skill"]
	if len(got) != len(files) || !bytes.Equal(got["assets/0.bin"], files["assets/0.bin"]) {
		t.Fatalf("claim decoded %d skill files, want %d", len(got), len(files))
	}
}

func TestPreviewArchiveSuccessAndFailures(t *testing.T) {
	var uploaded []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/content"):
			uploaded, _ = io.ReadAll(r.Body)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	workspace := filepath.Join(root, "runs", "run-preview", "workspace")
	_ = os.MkdirAll(filepath.Join(workspace, "site"), 0o755)
	_ = os.WriteFile(filepath.Join(workspace, "site", "index.html"), []byte("<h1>ok</h1>"), 0o644)
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: root}, client: NewClient(server.URL)}
	task := domain.RunnerTask{ID: "task", RunID: "run-preview", Workspace: "runs/run-preview/workspace",
		PreviewArchive: &domain.RunnerPreviewArchiveSpec{PreviewID: "p", SourcePath: "site", IndexFile: "index.html", MaxFiles: 10, MaxBytes: 1 << 20, UploadToken: "u"}}
	result := d.executePreviewArchive(context.Background(), task)
	if result.status != domain.RunnerTaskSuccess || len(uploaded) == 0 {
		t.Fatalf("result=%+v uploaded=%d", result, len(uploaded))
	}
	child := task
	child.RunID = "child-preview"
	childSpec := *task.PreviewArchive
	childSpec.WorkspaceRunID = task.RunID
	child.PreviewArchive = &childSpec
	if result = d.executePreviewArchive(context.Background(), child); result.status != domain.RunnerTaskSuccess {
		t.Fatalf("child preview in its owner's shared checkout: %+v", result)
	}
	childSpec.WorkspaceRunID = "../run-preview"
	if result = d.executePreviewArchive(context.Background(), child); result.status != domain.RunnerTaskFailed {
		t.Fatalf("accepted unsafe workspace owner: %+v", result)
	}
	task.PreviewArchive = nil
	if result = d.executePreviewArchive(context.Background(), task); result.status != domain.RunnerTaskFailed {
		t.Fatalf("missing spec=%+v", result)
	}
	task.PreviewArchive = &domain.RunnerPreviewArchiveSpec{PreviewID: "p", SourcePath: "missing", MaxBytes: 1024}
	if result = d.executePreviewArchive(context.Background(), task); result.status != domain.RunnerTaskFailed {
		t.Fatalf("archive failure=%+v", result)
	}
	task.RunID = "../unsafe"
	task.Workspace = "/tmp"
	if result = d.executePreviewArchive(context.Background(), task); result.status != domain.RunnerTaskFailed || !strings.Contains(result.errMsg, "unsafe") {
		t.Fatalf("unsafe=%+v", result)
	}
}

func TestWorkBranchDispatchWithoutRepositories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
	for _, action := range []string{domain.RunnerTaskActionPushWorkBranch, domain.RunnerTaskActionPullWorkBranch} {
		task := domain.RunnerTask{ID: "task-" + action, Action: action, Invocation: &domain.RunnerInvocation{RunID: "run", NodeID: "node"}}
		result := d.executeWorkBranchSync(context.Background(), task)
		if result.status != domain.RunnerTaskSuccess || result.result != "[]" {
			t.Fatalf("%s result=%+v", action, result)
		}
	}
	heads, err := syncTaskWorkBranches(context.Background(), t.TempDir(), nil, true, "")
	if err != nil || len(heads) != 0 {
		t.Fatalf("heads=%v err=%v", heads, err)
	}
}

func TestClientOpenControlWebSocketBranches(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runners/connect":
			if r.Header.Get("Authorization") != "Bearer token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if r.Header.Get(domain.RunnerSSHHostKeyProbeHeader) != "1" {
				http.Error(w, "missing SSH host key probe support", http.StatusBadRequest)
				return
			}
			if r.Header.Get(domain.RunnerDockerSandboxLimitsHeader) != "1" {
				http.Error(w, "missing Docker sandbox limit support", http.StatusBadRequest)
				return
			}
			if r.Header.Get(domain.RunnerPrivilegedSandboxHeader) != "1" {
				http.Error(w, "missing privileged sandbox setting support", http.StatusBadRequest)
				return
			}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err == nil {
				_ = conn.Close()
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := NewClient(server.URL)
	if _, err := c.OpenControl(context.Background()); err == nil {
		t.Fatal("unauthorized socket opened")
	}
	c.SetSession("token")
	conn, err := c.OpenControl(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if _, err := NewClient("file:///tmp").OpenControl(context.Background()); err == nil {
		t.Fatal("unsupported scheme accepted")
	}
	if _, err := NewClient("://bad").OpenControl(context.Background()); err == nil {
		t.Fatal("invalid URL accepted")
	}
}

func TestRunnerProbesSSHHostBeforeAuthentication(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	authenticated := false
	config := &ssh.ServerConfig{
		NoClientAuth: true,
		NoClientAuthCallback: func(ssh.ConnMetadata) (*ssh.Permissions, error) {
			authenticated = true
			return nil, nil
		},
	}
	config.AddHostKey(signer)
	done := make(chan struct{})
	go func() {
		defer close(done)
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
		if conn, _, _, err := ssh.NewServerConn(raw, config); err == nil {
			_ = conn.Close()
		}
	}()
	d := &Daemon{}
	response := d.readRunnerWorkspace(t.Context(), domain.RunnerWorkspaceRequest{
		Operation: domain.RunnerWorkspaceOperationSSHHostKeyProbe, SSHHostKeyAddress: listener.Addr().String(),
	})
	var observed string
	if response.Status != http.StatusOK || json.Unmarshal(response.Payload, &observed) != nil ||
		observed != strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) {
		t.Fatalf("SSH host key probe = %+v", response)
	}
	<-done
	if authenticated {
		t.Fatal("SSH host key probe attempted to log in")
	}
}

func TestControlLoopReceivesSignalsAndWorkspaceRequests(t *testing.T) {
	upgrader := websocket.Upgrader{}
	workspaceResponse := make(chan controlMessage, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var hello controlMessage
		if conn.ReadJSON(&hello) != nil {
			return
		}
		_ = conn.WriteJSON(controlMessage{Type: "task.control", TaskID: "task", DesiredState: domain.RunnerTaskDesiredCancel})
		_ = conn.WriteJSON(controlMessage{
			Type: "workspace.request", RequestID: "req",
			WorkspaceRequest: &domain.RunnerWorkspaceRequest{RunID: "../bad", Operation: domain.RunnerWorkspaceOperationInfo},
		})
		var response controlMessage
		if conn.ReadJSON(&response) == nil {
			workspaceResponse <- response
		}
	}))
	defer server.Close()
	d := &Daemon{
		cfg:             Config{DefaultWorkspaceRoot: t.TempDir()},
		client:          NewClient(server.URL),
		controls:        map[string]chan string{},
		pendingControls: map[string]string{},
	}
	control := d.registerTaskControl("task")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.controlLoop(ctx); close(done) }()
	select {
	case desired := <-control:
		if desired != domain.RunnerTaskDesiredCancel {
			t.Fatalf("desired=%q", desired)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("control signal timeout")
	}
	select {
	case response := <-workspaceResponse:
		if response.Type != "workspace.response" || response.WorkspaceResponse == nil {
			t.Fatalf("response=%+v", response)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("workspace response timeout")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("control loop did not stop")
	}
	d.unregisterTaskControl("task")
}

func TestRunnerCredentialArtifactAndRepositoryHelpers(t *testing.T) {
	workspace := t.TempDir()
	dir := filepath.Join(workspace, "repo")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("artifact"), 0o644)
	inv := &domain.RunnerInvocation{
		ArtifactDirectory: "repo",
		Artifacts:         []domain.ArtifactContract{{Name: "a", Path: "a.txt"}, {Name: "missing", Path: "missing"}, {Name: "blank"}},
		Repositories:      []domain.RunnerRepository{{RepositoryID: "r", Name: "Repo", Dir: "repo", GitToken: " token "}},
	}
	artifacts := collectRunnerInvocationArtifacts(workspace, inv)
	if artifacts["a"] != "artifact" || collectRunnerInvocationArtifacts(workspace, nil) != nil {
		t.Fatalf("artifacts=%v", artifacts)
	}
	contexts := invocationRepositoryContexts(inv)
	if len(contexts) != 1 || contexts[0].WorkspaceDir != "repo" || len(invocationGitCredentials(inv).GitHTTPCredentials) != 0 {
		t.Fatalf("contexts=%+v credentials=%v", contexts, invocationGitCredentials(inv).GitHTTPCredentials)
	}
	legacy := &domain.RunnerInvocation{Repository: &domain.RunnerRepository{RepositoryID: "legacy", Dir: "."}}
	if len(invocationRepositoryContexts(legacy)) != 1 {
		t.Fatal("legacy repository omitted")
	}
	for _, provider := range []string{"codex", "claude-code", "other"} {
		env, err := bindSandboxPrivateHome(workspace, "local", provider, nil)
		if err != nil || env["HOME"] == "" || env["TMPDIR"] == "" {
			t.Fatalf("%s env=%v err=%v", provider, env, err)
		}
	}
	for _, tc := range []struct {
		inv     domain.RunnerInvocation
		binding flowruntime.CredentialBinding
		argv    []string
		wantErr bool
	}{
		{domain.RunnerInvocation{}, flowruntime.BindCodeBuddy, []string{"codebuddy"}, true},
		{domain.RunnerInvocation{CodeBuddyAPIKey: "k", CodeBuddyInternetEnvironment: "intl"}, flowruntime.BindCodeBuddy, []string{"codebuddy"}, false},
		{domain.RunnerInvocation{CredentialSource: domain.RuntimeAuthPersonal}, flowruntime.BindCodex, []string{"codex", "p"}, true},
		{domain.RunnerInvocation{CredentialSource: domain.RuntimeAuthPersonal, CodexAPIKey: "k"}, flowruntime.BindCodex, []string{"codex"}, true},
		{domain.RunnerInvocation{CredentialSource: domain.RuntimeAuthPersonal}, flowruntime.BindClaudeCode, []string{"claude"}, true},
		{domain.RunnerInvocation{CredentialSource: domain.RuntimeAuthPersonal, ClaudeCodeAPIKey: "k"}, flowruntime.BindClaudeCode, []string{"claude"}, false},
	} {
		_, _, _, err := bindInvocationCredentials(&tc.inv, []flowruntime.CredentialBinding{tc.binding}, tc.argv, "", false)
		if (err != nil) != tc.wantErr {
			t.Fatalf("binding=%v err=%v wantErr=%v", tc.binding, err, tc.wantErr)
		}
	}
}

func TestWorkspacePayloadMarshalFailure(t *testing.T) {
	response := runnerWorkspacePayload(make(chan int))
	if response.Status != http.StatusInternalServerError || response.Error == "" {
		t.Fatalf("response=%+v", response)
	}
	payload := runnerWorkspacePayload(map[string]string{"ok": "yes"})
	var got map[string]string
	if payload.Status != http.StatusOK || json.Unmarshal(payload.Payload, &got) != nil || got["ok"] != "yes" {
		t.Fatalf("payload=%+v", payload)
	}
}

func TestDaemonReregisterAndSessionBranches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/runners/register" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"runnerId":"runner-new","sessionToken":"token-new","expiresAt":"2035-01-01T00:00:00Z"}`)
	}))
	defer server.Close()
	d, err := New(Config{ServerURL: server.URL, BootstrapToken: "boot", StatePath: filepath.Join(t.TempDir(), "state.json"), Name: "cvR"})
	if err != nil {
		t.Fatal(err)
	}
	d.state.RunnerID = "runner-old"
	if err := d.reregister(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d.runnerID() != "runner-new" || d.client.sessionToken() != "token-new" || d.clientSession() != "token-new" {
		t.Fatalf("state=%+v client=%q", d.state, d.client.sessionToken())
	}
	if err := d.ensureRegistered(context.Background()); err != nil {
		t.Fatal(err)
	}
	d.refreshSessionExpiry(time.Time{})
	d.state.ExpiresAt = time.Now().Add(30 * 24 * time.Hour)
	d.refreshSessionExpiry(time.Now().Add(time.Hour))
	if providers := d.availableProviders(); len(providers) < 2 {
		t.Fatalf("providers=%v", providers)
	}
}

func TestExecuteBuiltinInvocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	root := t.TempDir()
	d := &Daemon{
		cfg:      Config{ServerURL: server.URL, DefaultWorkspaceRoot: root},
		client:   NewClient(server.URL),
		executor: flowruntime.NewExecutorRunner(),
	}
	task := domain.RunnerTask{
		ID: "builtin", RunID: "run", Provider: "mock", Workspace: "runs/run/workspace", Prompt: "hello",
		Invocation: &domain.RunnerInvocation{
			RunID: "run", NodeID: "node", InvocationID: "inv",
			Executor: domain.ExecutorDefinition{Kind: "mock"},
			Agent:    domain.AgentDefinition{ID: "agent", Name: "Agent"},
		},
	}
	result, artifacts := d.executeInvocation(context.Background(), task)
	if result.status != domain.RunnerTaskSuccess || artifacts != nil {
		t.Fatalf("result=%+v artifacts=%v", result, artifacts)
	}
}

func TestRunnerBuildsRepositoryPreviewIndexFromAllCheckouts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	for _, test := range []struct {
		name, status, previewStatus string
		frontends, built            int
	}{
		{"skip backends", domain.RunnerTaskSuccess, domain.PreviewSkipped, 0, 0},
		{"missing second site", domain.RunnerTaskFailed, "", 2, 1},
		{"publish both sites", domain.RunnerTaskSuccess, domain.PreviewReady, 2, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			workspace := t.TempDir()
			run := domain.Run{
				ID:               "runner-preview-build",
				WorkflowSnapshot: domain.WorkflowDefinition{Preview: &domain.PreviewContract{Enabled: true}},
				Repositories: []domain.RepositoryContext{
					{Name: "storefront", WorkspaceDir: "shop"},
					{Name: "admin", WorkspaceDir: "admin"},
				},
			}
			plan := run.RepositoryPreviewBuild(1)
			write := func(rel string) {
				t.Helper()
				file := filepath.Join(workspace, rel)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte("<html>test site</html>"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for i, repo := range run.Repositories {
				if err := os.Mkdir(filepath.Join(workspace, repo.WorkspaceDir), 0o755); err != nil {
					t.Fatal(err)
				}
				if i < test.frontends {
					write(filepath.Join(repo.WorkspaceDir, "index.html"))
				}
				if i < test.built {
					write(filepath.Join(plan.SourcePath, domain.RepositoryPreviewSiteDir(i), plan.IndexFile))
				}
			}
			d := &Daemon{client: NewClient(server.URL), executor: flowruntime.NewExecutorRunner()}
			result, _ := d.executeInvocation(context.Background(), domain.RunnerTask{
				ID: "task-preview", RunID: run.ID, Provider: "mock", Workspace: workspace,
				Invocation: &domain.RunnerInvocation{
					RunID: run.ID, NodeID: domain.PreviewBuildNodeID, InvocationID: "inv-preview",
					Executor: domain.ExecutorDefinition{Kind: "mock"}, Agent: domain.PreviewBuildAgent(run.WorkflowSnapshot.Preview),
					ReportOutputs: true, OutputFiles: []string{plan.Artifact().Path}, RepositoryPreview: plan,
				},
			})
			if result.status != test.status {
				t.Fatalf("runner result = %+v", result)
			}
			if test.status == domain.RunnerTaskFailed {
				if !strings.Contains(result.errMsg, "admin") {
					t.Fatalf("missing repository not identified: %s", result.errMsg)
				}
				return
			}
			if result.outputs == nil || result.outputs.RepositoryPreview != test.previewStatus {
				t.Fatalf("runner preview outputs = %+v", result.outputs)
			}
			if test.previewStatus == domain.PreviewReady {
				index := result.outputs.Files[plan.Artifact().Path]
				if !strings.Contains(index, "storefront") || !strings.Contains(index, "admin") {
					t.Fatalf("runner did not report both sites: %s", index)
				}
			}
		})
	}
}

func TestExecuteWorkBranchPushAndPull(t *testing.T) {
	remote := bareRemoteWithBaseline(t)
	workspace := t.TempDir()
	repository := domain.RunnerRepository{
		RepositoryID: "repo", Name: "Repo", CloneURL: remote, Ref: "master",
		WorkBranch: "feature/cvr", SyncWorkBranch: true,
	}
	if err := checkoutRepository(context.Background(), workspace, &repository); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "change.txt"), []byte("change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
	task := domain.RunnerTask{
		ID: "push", Action: domain.RunnerTaskActionPushWorkBranch, Workspace: workspace, WorkBranchMessage: "cvR change",
		Invocation: &domain.RunnerInvocation{RunID: "run", NodeID: "node", Repositories: []domain.RunnerRepository{repository}},
	}
	result := d.executeWorkBranchSync(context.Background(), task)
	if result.status != domain.RunnerTaskSuccess || !strings.Contains(result.result, "feature/cvr") {
		t.Fatalf("push=%+v", result)
	}
	task.ID = "pull"
	task.Action = domain.RunnerTaskActionPullWorkBranch
	result = d.executeWorkBranchSync(context.Background(), task)
	if result.status != domain.RunnerTaskSuccess {
		t.Fatalf("pull=%+v", result)
	}
}

func TestRunnerWorkspaceCheckpointBranches(t *testing.T) {
	base := t.TempDir()
	workspace := filepath.Join(base, "runs", "check", "workspace")
	_ = os.MkdirAll(workspace, 0o755)
	_ = os.WriteFile(filepath.Join(workspace, "a.txt"), []byte("a"), 0o600)
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: base}}
	req := domain.RunnerWorkspaceRequest{RunID: "check", WorkspaceLayout: domain.RunnerWorkspaceLayoutShared, RunStatus: "failed"}
	req.Operation = domain.RunnerWorkspaceOperationCheckpointStatus
	if response := d.readRunnerWorkspace(context.Background(), req); response.Status != 200 {
		t.Fatalf("status=%+v", response)
	}
	req.Operation = domain.RunnerWorkspaceOperationCheckpoint
	response := d.readRunnerWorkspace(context.Background(), req)
	if response.Status != 200 {
		t.Fatalf("checkpoint=%+v", response)
	}
	var payload struct {
		Checkpoint []byte `json:"checkpoint"`
	}
	if err := json.Unmarshal(response.Payload, &payload); err != nil || len(payload.Checkpoint) == 0 {
		t.Fatalf("payload=%+v err=%v", payload, err)
	}
	_ = os.RemoveAll(workspace)
	req.Operation = domain.RunnerWorkspaceOperationRestore
	req.Checkpoint = payload.Checkpoint
	if response = d.readRunnerWorkspace(context.Background(), req); response.Status != 200 {
		t.Fatalf("restore=%+v", response)
	}
	req.Operation = domain.RunnerWorkspaceOperationFile
	req.Path = ""
	if response = d.readRunnerWorkspace(context.Background(), req); response.Status != 400 {
		t.Fatalf("empty file=%+v", response)
	}
	req.Operation = domain.RunnerWorkspaceOperationSearch
	req.Query = "x"
	if response = d.readRunnerWorkspace(context.Background(), req); response.Status != 400 {
		t.Fatalf("short search=%+v", response)
	}
}

func TestRunnerInvocationRetainsExplicitBaseline(t *testing.T) {
	repository := domain.RunnerRepository{RepositoryID: "repo", Ref: "release/1.2", WorkBranch: "fix/issue",
		ExplicitBaseBranch: true, CreateNewWorkBranch: true}
	for _, invocation := range []domain.RunnerInvocation{
		{Repository: &repository},
		{Repositories: []domain.RunnerRepository{repository}},
	} {
		wire, err := json.Marshal(invocation)
		if err != nil {
			t.Fatal(err)
		}
		var decoded domain.RunnerInvocation
		if err := json.Unmarshal(wire, &decoded); err != nil {
			t.Fatal(err)
		}
		contexts := invocationRepositoryContexts(&decoded)
		if len(contexts) != 1 || !contexts[0].ExplicitBaseBranch || !contexts[0].CreateNewWorkBranch ||
			contexts[0].BaseBranch != repository.Ref || contexts[0].WorkBranch != repository.WorkBranch {
			t.Fatalf("runner context lost the branch selection: %+v", contexts)
		}
	}
}
