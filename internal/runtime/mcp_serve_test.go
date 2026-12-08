package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/mcpbridge"
)

func modernRuntimeMCPFixture(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request mcpbridge.Message
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Mcp-Method") != request.Method || r.Header.Get("Mcp-Protocol-Version") != "2026-07-28" || r.Header.Get("Mcp-Session-Id") != "" || r.Header.Get("Authorization") != "Bearer fixture-private" {
			t.Errorf("invalid modern request headers for %s", request.Method)
		}
		if !bytes.Contains(request.Params, []byte(`"io.modelcontextprotocol/protocolVersion":"2026-07-28"`)) {
			t.Errorf("missing per-request metadata: %s", request.Params)
		}
		var result json.RawMessage
		switch request.Method {
		case "server/discover":
			result = json.RawMessage(`{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}},"ttlMs":0,"cacheScope":"private"}`)
		case "tools/list":
			result = json.RawMessage(`{"resultType":"complete","ttlMs":0,"cacheScope":"private","tools":[{"name":"echo","inputSchema":{"type":"object"}},{"name":"fail","inputSchema":{"type":"object"}},{"name":"input","inputSchema":{"type":"object"}}]}`)
		case "tools/call":
			calls.Add(1)
			var params struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(request.Params, &params)
			if r.Header.Get("Mcp-Name") != params.Name {
				t.Error("tool header does not match name")
			}
			switch params.Name {
			case "echo":
				result = json.RawMessage(`{"resultType":"complete","content":[{"type":"text","text":"modern-ok"}],"structuredContent":{"id":1125383019005091841},"isError":false}`)
			case "fail":
				result = json.RawMessage(`{"resultType":"complete","content":[{"type":"text","text":"business-denied"}],"isError":true}`)
			case "input":
				result = json.RawMessage(`{"resultType":"input_required","inputRequests":[]}`)
			default:
				t.Errorf("unexpected tool %s", params.Name)
			}
		default:
			t.Errorf("legacy request sent upstream: %s", request.Method)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mcpbridge.Message{JSONRPC: "2.0", ID: request.ID, Result: result})
	}))
}

func TestMCPServeSubprocessAdaptsModernHTTPAndPreservesResults(t *testing.T) {
	var calls atomic.Int32
	upstream := modernRuntimeMCPFixture(t, &calls)
	defer upstream.Close()
	workspace := t.TempDir()
	servers := []domain.MCPServerDefinition{{ID: "service", Name: "Friendly alias", Transport: "http", URL: upstream.URL, Headers: map[string]string{"Authorization": "Bearer fixture-private"}, TimeoutSec: 3}}
	env, err := PrepareMCPCall(t.Context(), &localSandbox{workspace: workspace}, workspace, servers)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(env[mcpCallBinEnv], "mcp", "serve", "service")
	command.Dir = workspace
	command.Env = appendEnvironment(os.Environ(), env)
	command.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":"list","method":"tools/list"}
{"jsonrpc":"2.0","id":"call","method":"tools/call","params":{"name":"echo","arguments":{"id":1125383019005091841}}}
{"jsonrpc":"2.0","id":"fail","method":"tools/call","params":{"name":"fail","arguments":{}}}
{"jsonrpc":"2.0","id":"input","method":"tools/call","params":{"name":"input","arguments":{}}}
`)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("serve: %v %s", err, output)
	}
	if calls.Load() != 3 || bytes.Contains(output, []byte("fixture-private")) {
		t.Fatalf("calls=%d output=%s", calls.Load(), output)
	}
	replies := map[string]mcpbridge.Message{}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		var message mcpbridge.Message
		if json.Unmarshal(scanner.Bytes(), &message) != nil {
			t.Fatalf("non-protocol stdout: %s", scanner.Bytes())
		}
		replies[string(message.ID)] = message
	}
	if len(replies) != 5 || replies[`"call"`].Error != nil || !bytes.Contains(replies[`"call"`].Result, []byte("1125383019005091841")) || !bytes.Contains(replies[`"fail"`].Result, []byte(`"isError":true`)) || replies[`"input"`].Error == nil {
		t.Fatalf("wrong protocol results: %s", output)
	}
}

func TestMCPServeRequiresExactBoundHTTPAsset(t *testing.T) {
	workspace := t.TempDir()
	env, err := PrepareMCPCall(t.Context(), &localSandbox{workspace: workspace}, workspace, []domain.MCPServerDefinition{{ID: "service", Name: "Friendly alias", Transport: "http", URL: "https://example.invalid/mcp"}})
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range env {
		t.Setenv(key, value)
	}
	if err := mcpCallServe([]string{"Friendly alias"}); err == nil {
		t.Fatal("serve accepted alias instead of bound asset ID")
	}
	if err := mcpCallServe([]string{"https://example.invalid/mcp"}); err == nil {
		t.Fatal("serve accepted arbitrary URL")
	}
}

func TestMaterializeHTTPMCPUsesBoundHelperAcrossProvidersAndDocker(t *testing.T) {
	for _, driver := range []string{"native", "docker"} {
		for _, kind := range []string{"claude-code", "codex"} {
			t.Run(driver+"/"+kind, func(t *testing.T) {
				workspace := t.TempDir()
				original := domain.MCPServerDefinition{ID: "service", Name: "Service", Transport: "http", URL: "https://example.invalid/mcp?secret=fixture-url-secret", Headers: map[string]string{"Authorization": "Bearer fixture-private"}, TimeoutSec: 7}
				assets := domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{original}}
				compiled, err := materializeInvocationForDriver(workspace, "invocation", domain.ExecutorDefinition{Kind: kind}, domain.AgentDefinition{ID: "employee"}, assets, InvocationOptions{}, driver)
				if err != nil {
					t.Fatal(err)
				}
				command, err := providerForKind(kind).Prepare(providerInvocation{Executor: domain.ExecutorDefinition{Kind: kind, Binary: kind}, Compiled: compiled, Prompt: "test", Driver: driver})
				if err != nil {
					t.Fatal(err)
				}
				var sandbox Sandbox = &localSandbox{workspace: workspace}
				// Bind on the host to verify installation without executing a container.
				// The materialized config above still uses Docker guest paths.
				credentials := RunCredentials{Codex: ProviderCredential{APIKey: "model-fixture", BaseURL: "https://models.invalid/v1"}, ClaudeCode: ProviderCredential{APIKey: "model-fixture", BaseURL: "https://models.invalid"}, MCPServers: assets.MCPServers}
				if _, err := bindCommand(t.Context(), sandbox, workspace, command, credentials); err != nil {
					t.Fatalf("provider MCP binding failed before CLI start: %v", err)
				}
				helper, err := os.Stat(filepath.Join(workspace, ".agentflow", "runtime", "bin", "agentflow-helper"))
				if err != nil || !helper.Mode().IsRegular() || helper.Mode().Perm()&0100 == 0 {
					t.Fatalf("provider helper unavailable before CLI start: %v %v", helper, err)
				}
				raw, err := os.ReadFile(filepath.Join(workspace, ".agentflow", "config", "employee", "mcp.json"))
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(raw, []byte("fixture-private")) || bytes.Contains(raw, []byte("fixture-url-secret")) || strings.Contains(strings.Join(compiled.Args, " "), "fixture-private") || strings.Contains(strings.Join(compiled.Args, " "), "fixture-url-secret") {
					t.Fatal("upstream secrets leaked into CLI configuration/argv")
				}
				if !bytes.Contains(raw, []byte("mcp")) || !bytes.Contains(raw, []byte("serve")) || !bytes.Contains(raw, []byte(mcpCallConfigEnv)) {
					t.Fatalf("not using managed helper: %s", raw)
				}
				if driver == "docker" && (!bytes.Contains(raw, []byte("/workspace/.agentflow/runtime/bin/agentflow-helper")) || bytes.Contains(raw, []byte(workspace))) {
					t.Fatalf("wrong docker helper paths: %s", raw)
				}
				boundPath := filepath.Join(workspace, ".agentflow", "config", "employee", "mcp-upstreams.json")
				bound, err := os.ReadFile(boundPath)
				if err != nil {
					t.Fatal(err)
				}
				info, _ := os.Stat(boundPath)
				if info.Mode().Perm() != 0600 || !bytes.Contains(bound, []byte("fixture-private")) || !bytes.Contains(bound, []byte(`"transport": "http"`)) {
					t.Fatalf("wrong bound config mode/content: %v %s", info.Mode(), bound)
				}
				if assets.MCPServers[0].Transport != "http" || assets.MCPServers[0].URL != original.URL || assets.MCPServers[0].Headers["Authorization"] != original.Headers["Authorization"] {
					t.Fatal("HTTP asset snapshot was mutated")
				}
			})
		}
	}
}

func TestBoundHTTPMCPCancellationDoesNotRepeatTool(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var output bytes.Buffer
	err := serveBoundHTTPMCP(ctx, mcpCallServer{ID: "service", Transport: "http", URL: "https://example.invalid/mcp"}, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`+"\n"), &output)
	if err != context.Canceled {
		t.Fatalf("cancelled adapter returned %v", err)
	}
}

func TestMCPCallCLIUsesModernHTTPAssetWithoutBusinessReplay(t *testing.T) {
	var calls atomic.Int32
	upstream := modernRuntimeMCPFixture(t, &calls)
	defer upstream.Close()
	workspace := t.TempDir()
	env, err := PrepareMCPCall(t.Context(), &localSandbox{workspace: workspace}, workspace, []domain.MCPServerDefinition{{ID: "service", Transport: "http", URL: upstream.URL, Headers: map[string]string{"Authorization": "Bearer fixture-private"}}})
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range env {
		t.Setenv(key, value)
	}
	stdout, stderr, code := captureMCPCall(t, []string{"call", "service", "echo", `{"id":1125383019005091841}`})
	if code != 0 || strings.TrimSpace(stdout) != "modern-ok" || strings.Contains(stderr, "fixture-private") || calls.Load() != 1 {
		t.Fatalf("call exit=%d stdout=%s stderr=%s calls=%d", code, stdout, stderr, calls.Load())
	}
	_, _, code = captureMCPCall(t, []string{"call", "service", "echo", `{} {}`})
	if code == 0 || calls.Load() != 1 {
		t.Fatalf("invalid trailing JSON reached the upstream: exit=%d calls=%d", code, calls.Load())
	}
}
