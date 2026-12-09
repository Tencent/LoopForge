package runtime

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestNativeHookForwardsExactInputAndFailsClosed(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	var received struct {
		Params struct {
			Name     string          `json:"name"`
			Input    json.RawMessage `json:"input"`
			Subagent bool            `json:"subagent"`
		} `json:"params"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&received)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"allow":false,"reason":"denied exact action"}}`))
	}))
	defer server.Close()
	script := filepath.Join(t.TempDir(), "hook.py")
	if err := os.WriteFile(script, []byte(conversationApprovalPython), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input, provider string
		subagent        bool
	}{
		{input: `{"tool_name":"Bash","tool_input":{"command":"printf exact"}}`},
		{input: `{"toolName":"Bash","toolInput":{"command":"printf exact"}}`},
		{input: `{"toolCall":{"name":"Bash","args":{"command":"printf exact"}}}`},
		{input: `{"tool_name":"Bash","tool_input":{"command":"printf exact"}}`, provider: "codex"},
		{input: `{"tool_name":"Bash","tool_input":{"command":"printf exact"},"agent_id":"child-thread"}`, provider: "codex", subagent: true},
	} {
		cmd := exec.Command("python3", script, tc.provider)
		cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
		cmd.Stdin = strings.NewReader(tc.input)
		output, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(output), `"permissionDecision": "deny"`) {
			t.Fatalf("hook failed open: %s %v", output, err)
		}
		if received.Params.Name != "Bash" || !bytes.Contains(received.Params.Input, []byte("printf exact")) || received.Params.Subagent != tc.subagent {
			t.Fatalf("lost exact input: %+v", received)
		}
	}
	cmd := exec.Command("python3", script)
	cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL=invalid-url")
	cmd.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"unsafe"}}`)
	if err := cmd.Run(); err == nil {
		t.Fatal("unavailable gateway failed open")
	}
}

func TestConversationSupportsEveryRegisteredCLI(t *testing.T) {
	for _, kind := range append([]string{"codebuddy", "codex", "claude-code"}, domain.AgentCLIExecutorKinds...) {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			command := CommandSpec{Argv: []string{conversationBinary(kind), "--prompt", "task"}, Provider: kind}
			if _, err := InstallConversationApproval(root, kind, command); err != nil {
				t.Fatal(err)
			}
			if _, err := dockerCLISetup(kind, conversationBinary(kind)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestZCodeConversationSetupRequiresOfficialPreinstallation(t *testing.T) {
	setup, err := dockerCLISetup(AgentCLIZCode, conversationBinary(AgentCLIZCode))
	if err != nil || strings.Contains(setup, "npm install") || !strings.Contains(setup, "预装官方 ZCode CLI") {
		t.Fatalf("ZCode must use its official preinstalled binary: %s: %v", setup, err)
	}
}

func TestZCodeConversationApprovalPreservesMCPAndKeepsProviderAvailable(t *testing.T) {
	root := t.TempDir()
	home := AgentCLIHome{Base: root, Rel: "home"}
	if err := WriteAgentCLIMCPConfig(AgentCLIZCode, home, map[string]any{"agentflow_session": map[string]any{"type": "http", "url": "http://127.0.0.1/mcp"}}, AgentCLIMCPOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallConversationApproval(root, AgentCLIZCode, CommandSpec{Argv: []string{"zcode"}}); err != nil {
		t.Fatal(err)
	}
	config := readJSONFile(t, filepath.Join(root, "home", zcodeConfigPath))
	hooks := config["hooks"].(map[string]any)
	events := hooks["events"].(map[string]any)
	if hooks["enabled"] != true || events["SessionStart"] != nil || events["PreToolUse"] == nil || config["mcp"] == nil {
		t.Fatalf("approval and MCP should remain enabled without an early provider cleanup: %+v", config)
	}
	guard := events["PreToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	if guard["timeout"] != float64(conversationApprovalHookWatchdog) {
		t.Fatal("ZCode must not time out human approval after one minute")
	}
	if guard["onError"] != "deny" {
		t.Fatal("ZCode hook failures must block native effects")
	}
	// Binding happens after approval installation and must retain the guard.
	if _, _, err := ApplyAgentCLICredential(AgentCLIZCode, ProviderCredential{APIKey: "test-key"}, AgentCLIOptions{Model: "test-model"}, home, filepath.Join(root, "home"), []string{"zcode"}); err != nil {
		t.Fatal(err)
	}
	config = readJSONFile(t, filepath.Join(root, "home", zcodeConfigPath))
	hooks = config["hooks"].(map[string]any)
	events = hooks["events"].(map[string]any)
	if hooks["enabled"] != true || events["PreToolUse"] == nil || events["SessionStart"] != nil {
		t.Fatal("credential binding replaced the native approval guard")
	}
}

func TestNativeHookRetriesTransportAndPollsOneInvocation(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	var mu sync.Mutex
	var ids []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Params struct {
				ID    string          `json:"id"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		ids = append(ids, request.Params.ID)
		count := len(ids)
		mu.Unlock()
		var compact bytes.Buffer
		_ = json.Compact(&compact, request.Params.Input)
		if request.Params.Name != "Write" || compact.String() != `{"path":"waiting.txt"}` {
			t.Error("callback changed exact operation")
		}
		if count == 1 {
			http.Error(w, "temporary relay disconnect", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"pending": count < 4, "allow": count >= 4}})
	}))
	defer server.Close()
	script := filepath.Join(t.TempDir(), "hook.py")
	if err := os.WriteFile(script, []byte(conversationApprovalPython), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", script)
	cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
	cmd.Stdin = strings.NewReader(`{"tool_name":"Write","tool_input":{"path":"waiting.txt"}}`)
	if output, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(output), `"permissionDecision": "allow"`) {
		t.Fatalf("polling hook: %s: %v", output, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ids) != 4 || ids[0] == "" {
		t.Fatal("callback did not poll", ids)
	}
	for _, id := range ids {
		if id != ids[0] {
			t.Fatal("network retry created another invocation", ids)
		}
	}
}

func TestNativeHookDeniesWhenGatewayStaysUnavailable(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	// An unreachable gateway ends after the retry budget; a pending approval
	// keeps the gateway reachable and runs until the hard limit.
	for name, tc := range map[string]struct {
		respond http.HandlerFunc
		atLeast time.Duration
	}{
		"unreachable": {respond: func(w http.ResponseWriter, r *http.Request) { http.Error(w, "relay down", http.StatusBadGateway) }},
		"pending": {respond: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":{"pending":true}}`))
		}, atLeast: 2500 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(tc.respond)
			defer server.Close()
			script := filepath.Join(t.TempDir(), "hook.py")
			short := strings.ReplaceAll(conversationApprovalPython, "time.monotonic()+"+conversationApprovalRetrySeconds, "time.monotonic()+2")
			short = strings.ReplaceAll(short, "time.monotonic()+"+conversationApprovalLimitSeconds, "time.monotonic()+3")
			if !strings.Contains(short, "time.monotonic()+2") || !strings.Contains(short, "time.monotonic()+3") {
				t.Fatal("retry budget or limit not found in hook")
			}
			if err := os.WriteFile(script, []byte(short), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("python3", script)
			cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
			cmd.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"unsafe"}}`)
			began := time.Now()
			output, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(output), `"permissionDecision": "deny"`) {
				t.Fatalf("hook did not deny after its budget: %s %v", output, err)
			}
			if elapsed := time.Since(began); elapsed > 5*time.Second || elapsed < tc.atLeast {
				t.Fatalf("hook ran %s", elapsed)
			}
		})
	}
}

func TestJavaScriptApprovalDeniesWhenGatewayStaysUnavailable(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "relay down", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	dir := t.TempDir()
	short := strings.Replace(conversationPiApproval, "Date.now()+"+conversationApprovalRetrySeconds+"*1000", "Date.now()+1000", 1)
	if short == conversationPiApproval {
		t.Fatal("retry budget not found in plugin")
	}
	if err := os.WriteFile(filepath.Join(dir, "approval.mjs"), []byte(short), 0600); err != nil {
		t.Fatal(err)
	}
	probe := `import assert from 'node:assert/strict';
import install from './approval.mjs';
let hook; install({on:(_,handler)=>{hook=handler}});
const denied=await hook({toolName:'write',input:{path:'never.txt'}},{});
assert.equal(denied.block,true);assert.match(denied.reason,/长时间不可用/);
`
	path := filepath.Join(dir, "probe.mjs")
	if err := os.WriteFile(path, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", path)
	cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
	cmd.WaitDelay = 3 * time.Second
	began := time.Now()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("plugin did not deny after its budget: %s: %v", output, err)
	}
	if elapsed := time.Since(began); elapsed > 5*time.Second {
		t.Fatalf("plugin outlived its retry budget: %s", elapsed)
	}
}

func TestKimiHookCommandBlocksOnEveryHookFailure(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"allow":true}}`))
	}))
	defer server.Close()
	root := t.TempDir()
	command, err := InstallConversationApproval(root, AgentCLIKimi, CommandSpec{Argv: []string{"kimi"}, Provider: AgentCLIKimi})
	if err != nil {
		t.Fatal(err)
	}
	// Kimi runs the hook through a shell and allows every exit except 2.
	run := func(path string) int {
		cmd := exec.Command("/bin/sh", "-c", command.AgentCLI.ApprovalCommand)
		cmd.Env = []string{"PATH=" + path, "AGENTFLOW_NATIVE_APPROVAL_URL=" + server.URL}
		cmd.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"true"}}`)
		err := cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	}
	pythonDir := filepath.Dir(python)
	if code := run(pythonDir); code != 0 {
		t.Fatalf("allowed action exited %d", code)
	}
	if code := run(t.TempDir()); code != 2 {
		t.Fatalf("missing interpreter exited %d", code)
	}
	if err := os.WriteFile(filepath.Join(root, "native-approval.py"), []byte("raise RuntimeError('crash')\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := run(pythonDir); code != 2 {
		t.Fatalf("crashed hook exited %d", code)
	}
}

func TestJavaScriptApprovalPollsAndHonorsCancellation(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	var mu sync.Mutex
	ids := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Params struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		ids[request.Params.Name] = append(ids[request.Params.Name], request.Params.ID)
		count := len(ids[request.Params.Name])
		mu.Unlock()
		if count == 1 && request.Params.Name == "write" {
			http.Error(w, "reconnect", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		allow := request.Params.Name == "write" && count >= 3
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"pending": !allow, "allow": allow}})
	}))
	defer server.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "approval.mjs"), []byte(conversationPiApproval), 0600); err != nil {
		t.Fatal(err)
	}
	probe := `import assert from 'node:assert/strict';
import install from './approval.mjs';
let hook; install({on:(_,handler)=>{hook=handler}});
assert.equal(await hook({toolName:'write',input:{path:'waiting.txt'}},{}),undefined);
const controller=new AbortController();setTimeout(()=>controller.abort(),200);
const cancelled=await hook({toolName:'cancelled-write',input:{path:'never.txt'}},{signal:controller.signal});
assert.equal(cancelled.block,true);assert.match(cancelled.reason,/本轮已停止/);
`
	path := filepath.Join(dir, "probe.mjs")
	if err := os.WriteFile(path, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", path)
	cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
	cmd.WaitDelay = 3 * time.Second
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("polling plugin: %s: %v", output, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ids["write"]) != 3 {
		t.Fatal("plugin did not retry and poll", ids)
	}
	for _, id := range ids["write"] {
		if id == "" || id != ids["write"][0] {
			t.Fatal("plugin lost invocation identity", ids)
		}
	}
}

func TestPiApprovalChecksConcreteToolsInsideCodemode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	var mu sync.Mutex
	var tools []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc struct {
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
			t.Error(err)
		}
		mu.Lock()
		tools = append(tools, rpc.Params.Name)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"allow": strings.HasPrefix(rpc.Params.Name, "mcp__agentflow_session__"), "reason": "native write denied"}})
	}))
	defer server.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "approval.mjs"), []byte(conversationPiApproval), 0600); err != nil {
		t.Fatal(err)
	}
	// Pi dispatches nested codemode tools through the same hook. Exercise that
	// contract with the generated extension, including a denied concrete write.
	probe := `import assert from 'node:assert/strict';
import install from './approval.mjs';
let hook; install({on:(event,handler)=>{assert.equal(event,'tool_call');hook=handler;}});
assert.equal(await hook({toolName:'codemode',input:{code:'tools.write(...)'}},{}),undefined);
assert.equal(await hook({toolName:'mcp__agentflow_session__workbench_tool_schema',input:{name:'projects_list'}},{}),undefined);
const denied=await hook({toolName:'write',input:{path:'effect.txt',content:'blocked'}},{});
assert.equal(denied.block,true);assert.match(denied.reason,/native write denied/);
`
	path := filepath.Join(dir, "probe.mjs")
	if err := os.WriteFile(path, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", path)
	cmd.Env = append(os.Environ(), "AGENTFLOW_NATIVE_APPROVAL_URL="+server.URL)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Pi nested approval: %s: %v", output, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(tools, ",") != "mcp__agentflow_session__workbench_tool_schema,write" {
		t.Fatalf("wrong concrete approvals: %v", tools)
	}
}

func TestOpenCodeApprovalDeclaresPluginDependencyInstalled(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "home", ".config", "opencode")
	if _, err := InstallConversationApproval(root, AgentCLIOpenCode, CommandSpec{}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(config, "node_modules")); err != nil || !info.IsDir() {
		t.Fatalf("node_modules = %v, %v", info, err)
	}
	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	data, err := os.ReadFile(filepath.Join(config, "package.json"))
	if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.Dependencies["@opencode-ai/plugin"] == "" {
		t.Fatalf("package.json = %s, %v", data, err)
	}
	var lock struct {
		Packages map[string]struct {
			Dependencies map[string]string `json:"dependencies"`
		} `json:"packages"`
	}
	data, err = os.ReadFile(filepath.Join(config, "package-lock.json"))
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.Packages[""].Dependencies["@opencode-ai/plugin"] == "" {
		t.Fatalf("package-lock.json = %s, %v", data, err)
	}

}

func TestOpenCodeApprovalKeepsExistingPluginDependencyInstall(t *testing.T) {
	manifest := `{"dependencies":{"@opencode-ai/plugin":"1.19.6","fixture":"1.0.0"}}`
	lock := `{"lockfileVersion":3,"packages":{"":{"dependencies":{"@opencode-ai/plugin":"1.19.6","fixture":"1.0.0"}}}}`
	for name, existing := range map[string]map[string]string{
		"manifests without node_modules": {"package.json": manifest, "package-lock.json": lock},
		"manifest only":                  {"package.json": manifest},
		"node_modules only":              {"node_modules/": ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			config := filepath.Join(root, "home", ".config", "opencode")
			if err := os.MkdirAll(config, 0o700); err != nil {
				t.Fatal(err)
			}
			for rel, data := range existing {
				var err error
				if strings.HasSuffix(rel, "/") {
					err = os.Mkdir(filepath.Join(config, rel), 0o700)
				} else {
					err = os.WriteFile(filepath.Join(config, rel), []byte(data), 0o600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := InstallConversationApproval(root, AgentCLIOpenCode, CommandSpec{}); err != nil {
				t.Fatal(err)
			}
			for _, rel := range []string{"node_modules/", "package.json", "package-lock.json"} {
				data, err := os.ReadFile(filepath.Join(config, rel))
				want, ok := existing[rel]
				switch {
				case strings.HasSuffix(rel, "/"):
					if _, statErr := os.Stat(filepath.Join(config, rel)); ok != (statErr == nil) {
						t.Fatalf("%s present=%v, want %v", rel, statErr == nil, ok)
					}
				case !ok && !os.IsNotExist(err):
					t.Fatalf("%s was created: %s", rel, data)
				case ok && string(data) != want:
					t.Fatalf("%s replaced: %s", rel, data)
				}
			}
		})
	}
}

func TestOpenCodeApprovalSupportsBothPluginContracts(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "home"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallConversationApproval(root, AgentCLIOpenCode, CommandSpec{}); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(root, "home", ".config", "opencode", "plugins", "loopforge-approval.js"))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(root, "approval.mjs")
	if err := os.WriteFile(plugin, source, 0600); err != nil {
		t.Fatal(err)
	}
	probe := `import assert from 'node:assert/strict';
const calls=[];
globalThis.fetch=async (_url, options)=>{
  const {name,input}=JSON.parse(options.body).params;
  calls.push({name,input});
  return Response.json({result:{allow:false,reason:'fixture tool denied'}});
};

const args={filePath:'fixture.read'};
process.env.AGENTFLOW_OPENCODE_APPROVAL_VERSION='1';
const {default:legacyPlugin}=await import('./approval.mjs?version=1');
const legacy=await legacyPlugin();
await assert.rejects(legacy['tool.execute.before']({tool:'read'},{args}), /fixture tool denied/);

let current;
process.env.AGENTFLOW_OPENCODE_APPROVAL_VERSION='2';
const {default:currentPlugin}=await import('./approval.mjs?version=2');
await currentPlugin.setup({tool:{hook:(name,callback)=>{assert.equal(name,'execute.before'); current=callback;}}});
await assert.rejects(current({tool:'read',input:args}), /fixture tool denied/);
assert.deepEqual(calls,[{name:'read',input:args},{name:'read',input:args}]);
`
	path := filepath.Join(root, "probe.mjs")
	if err := os.WriteFile(path, []byte(probe), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("OpenCode approval: %s: %v", output, err)
	}
}
