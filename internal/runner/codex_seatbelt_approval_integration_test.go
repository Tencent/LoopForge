package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

// Opt-in: runs the installed Codex CLI inside Seatbelt against local fixtures.
func TestCodexSeatbeltNodePreservesMCPApprovals(t *testing.T) {
	if goruntime.GOOS != "darwin" || os.Getenv("AGENTFLOW_TEST_NATIVE_PROVIDERS") != "1" {
		t.Skip("set AGENTFLOW_TEST_NATIVE_PROVIDERS=1 on macOS to test the installed Codex CLI")
	}
	binary, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	t.Run("local gate with hooks disabled", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{disableHooks: true})
	})
	t.Run("local gate with a selected project credential", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{disableHooks: true, projectCredential: true})
	})
	t.Run("local gate without project trust", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{})
	})
	t.Run("local gate with explicit project trust", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{trust: "trusted"})
	})
	t.Run("local gate preserves explicit untrusted project", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{trust: "untrusted"})
	})
	t.Run("runner daemon native", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{useDaemon: true, disableHooks: true, trust: "trusted"})
	})
	t.Run("runner daemon native preserves linked worktree trust denial", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{
			useDaemon: true, disableHooks: true, linkedWorktree: true, trust: "untrusted",
		})
	})
	t.Run("runner daemon native preserves linked worktree trust above workspace", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{
			useDaemon: true, disableHooks: true, linkedWorktree: true, workspaceInsideWorktree: true, trust: "untrusted",
		})
	})
	t.Run("runner daemon native resolves a workspace symlink before checking worktree trust", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{
			useDaemon: true, disableHooks: true, linkedWorktree: true,
			workspaceInsideWorktree: true, workspaceSymlink: true, trust: "untrusted",
		})
	})
	t.Run("runner daemon native saves linked worktree trust at the main checkout", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{
			useDaemon: true, disableHooks: true, linkedWorktree: true, trust: "trusted",
		})
	})
	t.Run("runner daemon native starts with a linked worktree as its workspace", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, codexSeatbeltFixture{
			useDaemon: true, disableHooks: true, linkedWorktree: true, worktreeAsWorkspace: true, trust: "trusted",
		})
	})
}

type codexSeatbeltFixture struct {
	useDaemon, disableHooks, linkedWorktree   bool
	workspaceInsideWorktree, workspaceSymlink bool
	projectCredential                         bool
	worktreeAsWorkspace                       bool
	trust                                     string
}

func runCodexSeatbeltApprovalFixture(t *testing.T, binary string, fixture codexSeatbeltFixture) {
	t.Helper()
	useDaemon, disableHooks, trust := fixture.useDaemon, fixture.disableHooks, fixture.trust
	gateEnabled := !fixture.linkedWorktree || fixture.worktreeAsWorkspace
	const model = "seatbelt-approval-test"
	const header = "loopforge-approval-fixture"
	const workspaceFile = "seatbelt-approval.txt"
	const gatePath = ".agentflow/gate-results/approval-probe/attempt-1.json"
	const gitProbe = ".agentflow/worktree-git-check.log"
	tools := []string{"explicit_prompt", "default_prompt", "read_only", "explicit_approve"}
	mcpTools := make([]map[string]any, 0, len(tools))
	for _, name := range tools {
		tool := map[string]any{
			"name": name, "description": "Local approval fixture",
			"inputSchema": map[string]any{"type": "object"},
		}
		if name == "read_only" {
			tool["annotations"] = map[string]bool{"readOnlyHint": true}
		}
		mcpTools = append(mcpTools, tool)
	}

	type action struct{ namespace, name, args string }
	write := "printf seatbelt-ok > " + workspaceFile
	var projectEnv map[string]string
	if fixture.projectCredential {
		t.Setenv("project_test_token", "ambient-fixture")
		projectEnv = map[string]string{"PROJECT_TEST_TOKEN": "selected-fixture"}
		write = `test "$PROJECT_TEST_TOKEN" = selected-fixture && test -z "${project_test_token+x}" && ` + write
	}
	if useDaemon {
		write = `printf 'protocol=https\nhost=workflow-git.example.invalid\n\n' | git credential fill | grep -qx 'username=workflow-test' && test "$LOOPFORGE_PROFILE_FIXTURE" = inherited && ` + write
	}
	if fixture.worktreeAsWorkspace {
		write = "git check-ignore -v -- .agentflow/.gitignore > " + gitProbe + " 2>&1 && " + write
	}
	steps := []action{{name: "shell", args: write}}
	for _, name := range tools {
		steps = append(steps, action{namespace: "mcp__fixture", name: name, args: "{}"})
	}
	if gateEnabled {
		steps = append(steps, action{"mcp__agentflow_gate", "submit_gate_result", "{\"decision\":\"pass\",\"reason\":\"fixture approved\"}"})
	}

	var seen sync.Map
	var requests atomic.Int32
	var unexpectedRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/mcp":
			if r.Header.Get("X-Fixture") != header ||
				(useDaemon && (r.Header.Get("X-Base") != "base" || r.Header.Get("X-Profile") != "profile")) {
				http.Error(w, "missing configured MCP header", http.StatusUnauthorized)
				return
			}
			var req struct {
				ID     json.RawMessage
				Method string
				Params struct{ ProtocolVersion, Name string }
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid MCP request", http.StatusBadRequest)
				return
			}
			var result any
			switch req.Method {
			case "initialize":
				result = map[string]any{
					"protocolVersion": req.Params.ProtocolVersion,
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]string{"name": "fixture", "version": "1"},
				}
			case "tools/list":
				result = map[string]any{"tools": mcpTools}
			case "tools/call":
				seen.Store(req.Params.Name, true)
				result = map[string]any{"content": []map[string]string{{"type": "text", "text": "fixture called"}}}
			default:
				w.WriteHeader(http.StatusAccepted)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		case "/v1/responses":
			var request struct {
				Model string
				Tools []codexApprovalFixtureTool
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				http.Error(w, "invalid model request", http.StatusBadRequest)
				return
			}
			if request.Model != model {
				unexpectedRequests.Add(1)
				http.Error(w, "wrong Codex model", http.StatusBadRequest)
				return
			}
			turn := int(requests.Add(1))
			var item map[string]any
			switch {
			case turn <= len(steps):
				step := steps[turn-1]
				item = codexApprovalFixtureCall(request.Tools, step.namespace, step.name, step.args)
				if item == nil {
					unexpectedRequests.Add(1)
					http.Error(w, "expected tool "+step.name, http.StatusBadRequest)
					return
				}
				item["call_id"] = fmt.Sprintf("call_%d", turn)
			case turn == len(steps)+1:
				item = map[string]any{"type": "message", "role": "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": "FIXTURE_DONE", "annotations": []any{}}}}
			default:
				unexpectedRequests.Add(1)
				http.Error(w, "unexpected model or reviewer request", http.StatusBadRequest)
				return
			}
			writeCodexApprovalFixtureResponse(w, model, turn, item)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ctx = flowruntime.WithProjectCredentialEnv(ctx, projectEnv)
	workspace := t.TempDir()
	main := workspace
	if fixture.linkedWorktree {
		main = t.TempDir()
	}
	runGit := func(args ...string) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", main, "-c", "core.hooksPath=" + os.DevNull}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, output)
		}
	}
	runGit("init", "-q", "--template=")
	checkout := workspace
	if fixture.linkedWorktree {
		checkout = filepath.Join(workspace, "linked")
		runGit("-c", "user.name=LoopForge Fixture", "-c", "user.email=fixture@example.invalid",
			"commit", "--allow-empty", "-qm", "Init")
		runGit("worktree", "add", "--detach", "-q", checkout, "HEAD")
		if fixture.worktreeAsWorkspace {
			workspace = checkout
		} else if fixture.workspaceInsideWorktree {
			workspace = filepath.Join(checkout, "node")
			if err := os.Mkdir(workspace, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if fixture.workspaceSymlink {
			link := filepath.Join(t.TempDir(), "workspace")
			if err := os.Symlink(workspace, link); err != nil {
				t.Fatal(err)
			}
			workspace = link
		}
	} else {
		repoConfig := filepath.Join(workspace, ".codex")
		if err := os.Mkdir(repoConfig, 0700); err != nil {
			t.Fatal(err)
		}
		const repositoryHook = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"printf fixture > repository-hook-ran"}]}]}}`
		if err := os.WriteFile(filepath.Join(repoConfig, "hooks.json"), []byte(repositoryHook), 0600); err != nil {
			t.Fatal(err)
		}
	}
	profile := domain.SandboxProfile{Driver: domain.SandboxDriverNative}
	inv := &domain.RunnerInvocation{
		RunID: "codex-approval", NodeID: "approval-probe", InvocationID: "codex-approval",
		GateResultPath: gatePath, DisableBrowser: true, CredentialSource: domain.RuntimeAuthPersonal,
		CodexAPIKey: "fixture", CodexBaseURL: server.URL + "/v1",
		Executor: domain.ExecutorDefinition{Kind: "codex", Binary: binary, Protocol: "jsonl", Model: model, Args: []string{
			"exec", "--json", "-sworkspace-write", "--skip-git-repo-check",
			"-c", "features.plugins=false", "-c", "approval_policy=\"never\"",
			"-c", "approvals_reviewer=\"auto_review\"",
			"-c", "mcp_servers.fixture.tools.explicit_prompt.approval_mode=\"prompt\"",
			"-c", "mcp_servers.fixture.tools.explicit_approve.approval_mode=\"approve\"",
		}},
		Agent: domain.AgentDefinition{ID: "approval-probe", Name: "Approval probe", Hooks: []domain.AgentHook{{
			ID: "approval-probe-start", Name: "Test start hook", Event: "SessionStart", Language: "shell",
			Script: "printf fixture > role-hook-ran",
		}}},
		Assets: domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{{
			ID: "fixture", Transport: "http", URL: server.URL + "/mcp", Headers: map[string]string{"X-Fixture": header},
		}}},
	}
	if disableHooks {
		inv.Executor.Args = append(inv.Executor.Args, "--disable=hooks")
	} else {
		inv.Executor.Args = append(inv.Executor.Args,
			"-c", `hooks.state={"/<session-flags>/config.toml:session_start:0:0"={enabled=false}}`)
	}
	if trust != "" {
		inv.Executor.Args = append(inv.Executor.Args, "--trust")
	}
	if fixture.linkedWorktree && !fixture.worktreeAsWorkspace {
		if !fixture.workspaceInsideWorktree {
			inv.Executor.Args = append(inv.Executor.Args, "--cd=linked")
		}
	}
	if !gateEnabled {
		inv.GateResultPath = ""
	}
	home := filepath.Join(workspace, ".agentflow", "private-home", "codex", ".codex")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	var saved string
	if trust == "untrusted" {
		trustKey, err := filepath.EvalSymlinks(main)
		if err != nil {
			t.Fatal(err)
		}
		saved = "projects={" + strconv.Quote(trustKey) + "={trust_level=\"untrusted\"}}\n"
		inv.Executor.Args = append(inv.Executor.Args, "-c",
			"projects={"+strconv.Quote(checkout)+"={trust_level=\"trusted\"}}")
	}
	const prompt = "Run the approval fixture."
	var output string
	if useDaemon {
		// Use a named profile with base and profile headers, plus a tool policy
		// that the explicit CLI override above must take precedence over.
		base := "model = \"base\"\n" + saved + "[shell_environment_policy]\nexclude = ['LOOPFORGE_PROFILE_FIXTURE']\n" +
			"set = {LOOPFORGE_PROFILE_FIXTURE = 'inherited'}\n[mcp_servers.fixture.http_headers]\nX-Base = \"base\"\n"
		profileConfig := "model = " + strconv.Quote(model) + "\n[shell_environment_policy.filters]\nLOOPFORGE_PROFILE_FIXTURE = 'include'\n"
		if fixture.worktreeAsWorkspace {
			profileConfig += "PATH = 'include'\n"
		}
		profileConfig += "[mcp_servers.fixture.http_headers]\nX-Profile = \"profile\"\n" +
			"[mcp_servers.fixture.tools.explicit_prompt]\napproval_mode = \"approve\"\n"
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(base), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "workflow.config.toml"), []byte(profileConfig), 0o600); err != nil {
			t.Fatal(err)
		}
		inv.Executor.Model = ""
		inv.Executor.Args = append(inv.Executor.Args, "--profile=workflow")
		output = runCodexSeatbeltDaemonTask(t, ctx, profile, workspace, prompt, inv, trust == "untrusted", func() {
			requests.Store(0)
			seen.Clear()
		})
		if data, err := os.ReadFile(filepath.Join(home, "config.toml")); err != nil || string(data) != base {
			t.Fatalf("profile changed base config: %v", err)
		}
		if trust == "untrusted" {
			data, err := os.ReadFile(filepath.Join(home, "workflow.config.toml"))
			if err != nil || string(data) != profileConfig || requests.Load() != 0 {
				t.Fatalf("linked worktree denial changed profile or started a turn: %v\n%s", err, output)
			}
			return
		}
		assertCodexFixtureTrust(t, main, filepath.Join(home, "workflow.config.toml"))
	} else {
		if saved != "" {
			if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(saved), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		inv.Executor.Args = append(inv.Executor.Args, "--ephemeral")
		sb, err := flowruntime.OpenRemoteSandbox(ctx, "codex-approval", workspace,
			profile, flowruntime.ProviderRequirements("codex"), flowruntime.SandboxResources{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sb.Close(context.Background()) })
		bound := flowruntime.WithSandboxCredentials(sb, flowruntime.RunCredentials{
			Codex: flowruntime.ProviderCredential{APIKey: inv.CodexAPIKey, BaseURL: inv.CodexBaseURL},
		})
		output, err = flowruntime.NewExecutorRunner().Run(ctx, bound, inv.InvocationID, inv.Executor,
			inv.Agent, inv.Assets, prompt, flowruntime.InvocationOptions{GateResultPath: gatePath, DisableBrowser: true}, nil)
		if trust == "untrusted" {
			if err == nil || !strings.Contains(err.Error(), "marked as untrusted") || requests.Load() != 0 {
				t.Fatalf("--trust should reject an explicitly untrusted project: %v\n%s", err, output)
			}
			return
		}
		if err != nil {
			t.Fatalf("run local Codex workflow: %v\n%s", err, output)
		}
	}
	if !strings.Contains(output, "FIXTURE_DONE") || int(requests.Load()) != len(steps)+1 || unexpectedRequests.Load() != 0 {
		t.Fatalf("Codex did not finish exactly the scripted model turns (%d requests, %d unexpected)\n%s",
			requests.Load(), unexpectedRequests.Load(), output)
	}
	if data, err := os.ReadFile(filepath.Join(checkout, workspaceFile)); err != nil || string(data) != "seatbelt-ok" {
		if fixture.worktreeAsWorkspace {
			diagnostic, probeErr := os.ReadFile(filepath.Join(workspace, gitProbe))
			t.Logf("sandbox Git check: %s (%v)", diagnostic, probeErr)
		}
		t.Fatalf("workspace write = %q, %v\n%s", data, err, output)
	}
	repositoryHookAllowed := !disableHooks && trust == "trusted"
	if _, err := os.Stat(filepath.Join(workspace, "repository-hook-ran")); (repositoryHookAllowed && err != nil) || (!repositoryHookAllowed && !os.IsNotExist(err)) {
		t.Fatalf("repository hook with hooks disabled=%t and trust=%q: %v\n%s", disableHooks, trust, err, output)
	}
	if _, err := os.Stat(filepath.Join(workspace, "role-hook-ran")); !os.IsNotExist(err) {
		t.Fatalf("disabled role hook executed: %v\n%s", err, output)
	}
	if !useDaemon && trust == "trusted" {
		assertCodexFixtureTrust(t, workspace, filepath.Join(home, "config.toml"))
	}
	for _, name := range tools {
		_, called := seen.Load(name)
		want := name == "read_only" || name == "explicit_approve"
		if called != want {
			t.Errorf("MCP tool %s called=%t, want %t\n%s", name, called, want, output)
		}
	}
	if !gateEnabled {
		return
	}
	var gate domain.GateResult
	data, err := os.ReadFile(filepath.Join(workspace, gatePath))
	if err != nil || json.Unmarshal(data, &gate) != nil || gate.Decision != "pass" {
		t.Fatalf("gate result = %q, %v\n%s", data, err, output)
	}
}

func assertCodexFixtureTrust(t *testing.T, workspace, configPath string) {
	t.Helper()
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Projects map[string]struct {
			TrustLevel string `toml:"trust_level"`
		}
	}
	if err := toml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if config.Projects[workspace].TrustLevel != "trusted" {
		t.Fatalf("--trust did not persist trust for the workspace in %s", configPath)
	}
}

func runCodexSeatbeltDaemonTask(t *testing.T, ctx context.Context, profile domain.SandboxProfile, workspace, prompt string, inv *domain.RunnerInvocation, expectUntrusted bool, resetFixture func()) string {
	t.Helper()
	server, store, _ := newDaemonTestServer(t)
	if err := store.PutUser(domain.User{LoginName: "git-flow-test"}); err != nil {
		t.Fatal(err)
	}
	requester, found := store.UserByLoginName("git-flow-test")
	if !found {
		t.Fatal("Git fixture requester missing")
	}
	inv.GitHTTPUserID = requester.ID
	if err := store.SaveGitHTTPCredential(requester.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Host: "workflow-git.example.invalid", Username: "workflow-test", Platform: domain.GitPlatformOther},
		Token:             "fixture-credential",
	}); err != nil {
		t.Fatal(err)
	}

	daemon, err := New(Config{
		ServerURL: server.URL, BootstrapToken: "boot-secret", Name: "codex-native-test",
		StatePath: filepath.Join(t.TempDir(), "runner-state.json"), DefaultWorkspaceRoot: workspace,
		MaxConcurrency: 1, HeartbeatInterval: time.Second, LongPollTimeout: time.Second,
		DisableAutoUpdate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var rawNativeClaims atomic.Int32
	daemon.client.http.Transport = codexFixtureTransport(func(req *http.Request) (*http.Response, error) {
		response, err := http.DefaultTransport.RoundTrip(req)
		if err != nil || response.StatusCode != http.StatusOK {
			return response, err
		}
		switch req.URL.Path {
		case "/runners/register":
			// Simulate a registration without an OS before the daemon can
			// claim. The control plane will send the unresolved native alias.
			runner := store.Runners()[0]
			runner.OS = ""
			if err := store.PutRunner(runner); err != nil {
				response.Body.Close()
				return nil, err
			}
		case runnerTaskClaimPath:
			raw, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil {
				return nil, err
			}
			response.Body = io.NopCloser(bytes.NewReader(raw))
			var claim struct{ Task domain.RunnerTask }
			if err := json.Unmarshal(raw, &claim); err != nil {
				return nil, err
			}
			if sandbox := claim.Task.Sandbox; sandbox != nil && sandbox.Profile.Driver == domain.SandboxDriverNative {
				rawNativeClaims.Add(1)
			}
		}
		return response, nil
	})
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- daemon.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil && err != context.Canceled {
			t.Errorf("runner daemon: %v", err)
		}
	}()
	waitFor(t, 10*time.Second, "runner registration", func() bool {
		runners := store.Runners()
		return len(runners) == 1 && runners[0].Status == domain.RunnerStatusOnline
	})
	task := domain.RunnerTask{
		ID: "codex-native-test", Provider: "codex", Prompt: prompt, Workspace: ".",
		Status: domain.RunnerTaskQueued, MaxAttempts: 1, Invocation: inv,
		Sandbox: &domain.RunnerSandboxSpec{Profile: profile},
	}
	runTask := func(task domain.RunnerTask) (string, string) {
		if err := store.PutRunnerTask(task); err != nil {
			t.Fatal(err)
		}
		var final domain.RunnerTask
		waitFor(t, 30*time.Second, "Codex runner task "+task.ID, func() bool {
			final, _ = store.RunnerTask(task.ID)
			return final.Status == domain.RunnerTaskSuccess || final.Status == domain.RunnerTaskFailed
		})
		if expectUntrusted && final.Status == domain.RunnerTaskFailed && strings.Contains(final.Error, "marked as untrusted") {
			return final.Result, ""
		}
		if expectUntrusted {
			t.Fatalf("Codex runner task accepted worktree --trust despite saved denial: %s\n%s\n%s", final.Status, final.Error, final.Result)
		}
		if final.Status != domain.RunnerTaskSuccess || !strings.Contains(final.Result, "FIXTURE_DONE") {
			t.Fatalf("Codex runner task %s: %s\n%s", final.Status, final.Error, final.Result)
		}
		for _, event := range store.RunnerTaskEvents(task.ID) {
			var observation domain.TelemetryEvent
			if event.Type == "observation" && json.Unmarshal([]byte(event.Data), &observation) == nil &&
				observation.Name == "agent.initialized" && observation.SessionID != "" {
				return final.Result, observation.SessionID
			}
		}
		t.Fatalf("runner task %s produced no Codex session ID", task.ID)
		return "", ""
	}
	output, session := runTask(task)
	if expectUntrusted {
		if n := rawNativeClaims.Load(); n != 1 {
			t.Fatalf("daemon received %d raw native claims, want 1", n)
		}
		return output
	}
	resetFixture()
	resumed := *inv
	resumed.InvocationID += "-resume"
	resumed.ResumeSessionID = session
	task.ID += "-resume"
	task.Invocation = &resumed
	output, sessionAfterResume := runTask(task)
	if sessionAfterResume != session {
		t.Fatalf("runner resumed Codex session %s as %s", session, sessionAfterResume)
	}
	if n := rawNativeClaims.Load(); n != 2 {
		t.Fatalf("daemon received %d raw native claims, want 2", n)
	}
	return output
}

type codexFixtureTransport func(*http.Request) (*http.Response, error)

func (f codexFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type codexApprovalFixtureTool struct {
	Name  string
	Tools []struct{ Name string }
}

func codexApprovalFixtureCall(tools []codexApprovalFixtureTool, namespace, name, args string) map[string]any {
	for _, tool := range tools {
		if namespace == "" {
			var key string
			switch tool.Name {
			case "exec_command":
				key = "cmd"
			case "shell_command":
				key = "command"
			default:
				continue
			}
			input, _ := json.Marshal(map[string]string{key: args})
			return map[string]any{"type": "function_call", "name": tool.Name, "arguments": string(input)}
		}
		switch strings.ReplaceAll(tool.Name, "-", "_") {
		case namespace + "__" + name:
			return map[string]any{"type": "function_call", "name": tool.Name, "arguments": args}
		case namespace:
			for _, child := range tool.Tools {
				if child.Name == name {
					return map[string]any{"type": "function_call", "namespace": tool.Name, "name": name, "arguments": args}
				}
			}
		}
	}
	return nil
}

func writeCodexApprovalFixtureResponse(w http.ResponseWriter, model string, turn int, item map[string]any) {
	id := fmt.Sprintf("response_%d", turn)
	item["id"], item["status"] = fmt.Sprintf("item_%d", turn), "completed"
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(event string, data map[string]any) {
		data["type"] = event
		raw, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
	}
	emit("response.created", map[string]any{"response": map[string]any{"id": id, "status": "in_progress", "output": []any{}}})
	emit("response.output_item.added", map[string]any{"output_index": 0, "item": item})
	emit("response.output_item.done", map[string]any{"output_index": 0, "item": item})
	emit("response.completed", map[string]any{"response": map[string]any{
		"id": id, "object": "response", "status": "completed", "model": model,
		"output": []any{item}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 3, "total_tokens": 13},
	}})
}
