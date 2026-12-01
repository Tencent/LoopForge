package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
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
	t.Run("local gate", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, ".agentflow/gate-results/approval-probe/attempt-1.json")
	})
	t.Run("runner without gate", func(t *testing.T) {
		runCodexSeatbeltApprovalFixture(t, binary, "")
	})
}

func runCodexSeatbeltApprovalFixture(t *testing.T, binary, gatePath string) {
	t.Helper()
	const model = "seatbelt-approval-test"
	const header = "loopforge-approval-fixture"
	const workspaceFile = "seatbelt-approval.txt"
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
	steps := []action{{name: "shell", args: "printf seatbelt-ok > " + workspaceFile}}
	for _, name := range tools {
		steps = append(steps, action{namespace: "mcp__fixture", name: name, args: "{}"})
	}
	if gatePath != "" {
		steps = append(steps, action{"mcp__agentflow_gate", "submit_gate_result", "{\"decision\":\"pass\",\"reason\":\"fixture approved\"}"})
	}

	var seen sync.Map
	var requests atomic.Int32
	var modelSawDenial atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/mcp":
			if r.Header.Get("X-Fixture") != header {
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
				Tools []codexApprovalFixtureTool
				Input json.RawMessage
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				http.Error(w, "invalid model request", http.StatusBadRequest)
				return
			}
			if strings.Contains(string(request.Input), codexUnattendedApprovalDenial) {
				modelSawDenial.Store(true)
			}
			turn := int(requests.Add(1))
			var item map[string]any
			switch {
			case turn <= len(steps):
				step := steps[turn-1]
				item = codexApprovalFixtureCall(request.Tools, step.namespace, step.name, step.args)
				if item == nil {
					http.Error(w, "expected tool "+step.name, http.StatusBadRequest)
					return
				}
				item["call_id"] = fmt.Sprintf("call_%d", turn)
			case turn == len(steps)+1:
				item = map[string]any{"type": "message", "role": "assistant",
					"content": []any{map[string]any{"type": "output_text", "text": "FIXTURE_DONE", "annotations": []any{}}}}
			default:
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
	workspace := t.TempDir()
	if output, err := exec.CommandContext(ctx, "git", "-C", workspace, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, output)
	}
	repoConfig := filepath.Join(workspace, ".codex")
	if err := os.Mkdir(repoConfig, 0700); err != nil {
		t.Fatal(err)
	}
	const repositoryHook = `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"printf fixture > repository-hook-ran"}]}]}}`
	if err := os.WriteFile(filepath.Join(repoConfig, "hooks.json"), []byte(repositoryHook), 0600); err != nil {
		t.Fatal(err)
	}
	sb, err := OpenRemoteSandbox(ctx, "codex-approval", workspace,
		domain.SandboxProfile{Driver: domain.SandboxDriverNative}, ProviderRequirements("codex"), SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sb.Close(context.Background()) })

	inv := RemoteInvocation{
		InvocationID: "codex-approval", Driver: sandboxDriver(sb), Options: InvocationOptions{GateResultPath: gatePath, DisableBrowser: true},
		Executor: domain.ExecutorDefinition{Kind: "codex", Binary: binary, Model: model, Args: []string{
			"exec", "--json", "-sdanger-full-access", "--skip-git-repo-check", "--ephemeral",
			"--disable=hooks", "--yolo", "-c", "features.plugins=false", "-c", "approval_policy=\"never\"",
			"-c", "mcp_servers.fixture.tools.explicit_prompt.approval_mode=\"prompt\"",
			"-c", "mcp_servers.fixture.tools.explicit_approve.approval_mode=\"approve\"",
		}},
		Agent: domain.AgentDefinition{ID: "approval-probe", Name: "Approval probe"},
		Assets: domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{{
			ID: "fixture", Transport: "http", URL: server.URL + "/mcp", Headers: map[string]string{"X-Fixture": header},
		}}},
		Prompt: "Run the approval fixture.",
	}
	bound := WithSandboxCredentials(sb, RunCredentials{Codex: ProviderCredential{APIKey: "fixture", BaseURL: server.URL + "/v1"}})
	runner := NewExecutorRunner()
	var output string
	if gatePath != "" {
		output, err = runner.Run(ctx, bound, inv.InvocationID, inv.Executor, inv.Agent, inv.Assets, inv.Prompt, inv.Options, nil)
	} else {
		prepared, prepareErr := runner.PrepareRemote(workspace, inv)
		if prepareErr != nil {
			t.Fatal(prepareErr)
		}
		output, err = bound.Exec(ctx, prepared.Command, nil)
	}
	if err != nil || !strings.Contains(output, "FIXTURE_DONE") || int(requests.Load()) != len(steps)+1 {
		t.Fatalf("Codex did not finish the scripted workflow: %v\n%s", err, output)
	}
	if data, err := os.ReadFile(filepath.Join(workspace, workspaceFile)); err != nil || string(data) != "seatbelt-ok" {
		t.Fatalf("workspace write = %q, %v\n%s", data, err, output)
	}
	if _, err := os.Stat(filepath.Join(workspace, "repository-hook-ran")); !os.IsNotExist(err) {
		t.Fatalf("repository hook was not isolated: %v\n%s", err, output)
	}
	if !modelSawDenial.Load() && !strings.Contains(output, codexUnattendedApprovalDenial) {
		t.Fatalf("no denial from the approval hook:\n%s", output)
	}
	for _, name := range tools {
		_, called := seen.Load(name)
		want := name == "read_only" || name == "explicit_approve"
		if called != want {
			t.Errorf("MCP tool %s called=%t, want %t\n%s", name, called, want, output)
		}
	}
	if gatePath != "" {
		var gate domain.GateResult
		data, err := os.ReadFile(filepath.Join(workspace, gatePath))
		if err != nil || json.Unmarshal(data, &gate) != nil || gate.Decision != "pass" {
			t.Fatalf("gate result = %q, %v\n%s", data, err, output)
		}
	}
}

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
