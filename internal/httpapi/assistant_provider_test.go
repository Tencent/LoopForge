package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

func TestAssistantGenerationWithOnlySelectedProviderCredentials(t *testing.T) {
	for _, provider := range []string{"codex", "claude"} {
		t.Run(provider, func(t *testing.T) {
			h, _ := workbenchFixture(t)
			user := domain.User{LoginName: provider + "-owner"}
			if provider == "codex" {
				user.CodexAPIKey = "fixture-codex"
			} else {
				user.ClaudeCodeAPIKey = "fixture-claude"
			}
			if err := h.repo.PutUser(user); err != nil {
				t.Fatal(err)
			}
			user, _ = h.repo.UserByLoginName(user.LoginName)
			if err := h.repo.PutProject(domain.Project{ID: "workbench", Name: "Workbench", OwnerID: user.ID}); err != nil {
				t.Fatal(err)
			}
			h.generate = func(_ context.Context, _ string, actor domain.User) (string, error) {
				if actor.ID != user.ID || actor.CodeBuddyAPIKey != "" {
					return "", fmt.Errorf("wrong actor credentials")
				}
				return `{"message":"provider reply","drafts":[]}`, nil
			}
			c, response := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBufferString(`{"projectId":"workbench","sessionId":"provider-test","executor":"`+provider+`","model":"custom-model","messages":[{"role":"user","content":"Hello"}]}`))
			h.startGeneration(c)
			if response.Code != 202 {
				t.Fatalf("start: %d %s", response.Code, response.Body.String())
			}
			wantEngine, wantModel := "codex", "codex:custom-model"
			if provider == "claude" {
				wantEngine, wantModel = "claude-code", "claude-code:custom-model"
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				generation, _ := h.repo.AssistantGeneration(user.ID, "provider-test")
				if generation.Status != "running" {
					if generation.Status != "completed" {
						t.Fatalf("generation failed: %s", generation.Error)
					}
					session, _ := h.repo.AssistantSession(user.ID, "provider-test")
					if session.Executor != wantEngine || session.Model != wantModel || len(session.Messages) != 2 {
						t.Fatalf("provider conversation lost: executor=%s model=%s messages=%d", session.Executor, session.Model, len(session.Messages))
					}
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatal("generation never completed")
		})
	}
}

func TestAssistantProviderCredentialBoundary(t *testing.T) {
	for _, provider := range []string{"codebuddy", "codex", "claude"} {
		req := assistantRequest{Executor: provider}
		if validateAssistantProvider(&req, domain.User{}) == nil {
			t.Fatalf("%s accepted missing credentials", provider)
		}
	}
	u := domain.User{CodexAPIKey: "fixture", ClaudeCodeAPIKey: "fixture"}
	for _, provider := range []string{"codex", "claude"} {
		req := assistantRequest{Executor: provider, Model: "custom-model"}
		if err := validateAssistantProvider(&req, u); err != nil {
			t.Fatal(err)
		}
		if req.Model != "custom-model" {
			t.Fatal("custom model lost")
		}
	}
	if validateAssistantProvider(&assistantRequest{Executor: "shell"}, u) == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestAssistantCodexGuard(t *testing.T) {
	for _, tc := range []struct {
		tool      string
		subagents bool
		allowed   bool
	}{
		{tool: "mcp__agentflow_session__submit_assistant_reply", allowed: true},
		{tool: "shell_command"},
		{tool: "apply_patch"},
		{tool: "exec_command"},
		{tool: ""},
		{tool: "mcp__other__write"},
		{tool: "multi_agent_v1wait_agent", subagents: true, allowed: true},
		{tool: "multi_agent_v1close_agent", subagents: true, allowed: true},
		{tool: "multi_agent_v1wait_agent"},
		{tool: "multi_agent_v1exec_command", subagents: true},
		{tool: "other.multi_agent_v1wait_agent", subagents: true},
		{tool: "spawn_agent", subagents: true, allowed: true},
		{tool: "collaboration.spawn_agent", subagents: true, allowed: true},
		{tool: "collaborationspawn_agent", subagents: true, allowed: true},
		{tool: "collaborationwait_agent", subagents: true, allowed: true},
		{tool: "collaborationspawn_agent"},
		{tool: "collaborationexec_command", subagents: true},
		{tool: "collaborationspawn_agent_extra", subagents: true},
		{tool: "other.collaborationspawn_agent", subagents: true},
	} {
		args := []string{"-c", assistantCodexGuard}
		if tc.subagents {
			args = append(args, "allow-subagents")
		}
		cmd := exec.Command("python3", args...)
		body, _ := json.Marshal(map[string]string{"tool_name": tc.tool})
		cmd.Stdin = strings.NewReader(string(body))
		out, err := cmd.CombinedOutput()
		if tc.allowed && err != nil {
			t.Errorf("%q was denied: %s (%v)", tc.tool, out, err)
		}
		if !tc.allowed && (err == nil || !bytes.Contains(out, []byte(`"permissionDecision": "deny"`))) {
			t.Errorf("%q was not denied: %s (%v)", tc.tool, out, err)
		}
	}
}

func TestAssistantCodexGuardBlocksSubagentTurnControls(t *testing.T) {
	args := append([]string{"-c", assistantCodexGuard, "allow-subagents"}, subagentBlockedTools...)
	for _, name := range append(append([]string{}, subagentBlockedTools...), "mcp__agentflow_session__workbench_publish_artifact") {
		for _, agentID := range []string{"", "child-thread"} {
			command := exec.Command("python3", args...)
			input, _ := json.Marshal(map[string]string{"tool_name": name, "agent_id": agentID})
			command.Stdin = bytes.NewReader(input)
			var stderr bytes.Buffer
			command.Stderr = &stderr
			out, err := command.Output()
			allowed := agentID == "" || name == "mcp__agentflow_session__workbench_publish_artifact"
			if allowed && err != nil {
				t.Fatalf("allowed tool %s was blocked for %q: %s (%v)", name, agentID, &stderr, err)
			}
			if !allowed && (err == nil || !bytes.Contains(out, []byte(`"permissionDecision": "deny"`)) || !strings.Contains(stderr.String(), "Only Main Bot")) {
				t.Fatalf("subagent tool %s was not blocked: stdout=%s stderr=%s (%v)", name, out, &stderr, err)
			}
		}
	}
}

// Opt-in, zero-cost protocol integration. Real installed CLIs use the exact
// Main Bot command, private HOME, credentials, HTTP MCP and streamed results.
// This is NOT verification against paid OpenAI/Anthropic services.
func TestAssistantNativeProviderGateway(t *testing.T) {
	if os.Getenv("AGENTFLOW_TEST_NATIVE_PROVIDERS") != "1" {
		t.Skip("set AGENTFLOW_TEST_NATIVE_PROVIDERS=1 with both pinned CLIs installed")
	}
	for _, provider := range []string{"codex", "claude"} {
		t.Run(provider, func(t *testing.T) {
			var mu sync.Mutex
			requests, calls := 0, 0
			deniedNative := false
			mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" {
					w.WriteHeader(405)
					return
				}
				var req struct {
					ID     any    `json:"id"`
					Method string `json:"method"`
					Params struct {
						ProtocolVersion string `json:"protocolVersion"`
					} `json:"params"`
				}
				if json.NewDecoder(r.Body).Decode(&req) != nil {
					w.WriteHeader(400)
					return
				}
				if req.ID == nil {
					w.WriteHeader(202)
					return
				}
				var result any
				switch req.Method {
				case "initialize":
					result = map[string]any{"protocolVersion": req.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "fixture", "version": "1"}}
				case "tools/list":
					result = map[string]any{"tools": []any{map[string]any{"name": "read_demo", "description": "Read fixture", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}}}}
				case "tools/call":
					mu.Lock()
					calls++
					mu.Unlock()
					result = map[string]any{"content": []any{map[string]string{"type": "text", "text": "TOOL_OK"}}}
				default:
					result = map[string]any{}
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
			}))
			defer mcp.Close()
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "count_tokens") {
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, `{"input_tokens":10}`)
					return
				}
				if r.Method != "POST" {
					http.NotFound(w, r)
					return
				}
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					http.Error(w, "body", 400)
					return
				}
				key := r.Header.Get("Authorization")
				if provider == "claude" {
					key = r.Header.Get("X-Api-Key")
				}
				expected := "Bearer fixture-provider-key"
				if provider == "claude" {
					expected = "fixture-provider-key"
				}
				if key != expected || body["model"] != "gateway-test-model" {
					t.Error("wrong credential or model")
				}
				if input, ok := body["input"].([]any); ok {
					for _, value := range input {
						if item, ok := value.(map[string]any); ok && item["type"] == "function_call_output" {

							if strings.Contains(fmt.Sprint(item["output"]), "native tools are disabled") || strings.Contains(fmt.Sprint(item["output"]), "unsupported call: view_image") {
								deniedNative = true
							}
						}
					}
				}
				mu.Lock()
				requests++
				first := requests == 1
				callMCP := first || (provider == "codex" && requests == 2)
				mu.Unlock()
				if first {
					field, imageType := "messages", "image"
					if provider == "codex" {
						field, imageType = "input", "input_image"
					}
					modelInput, _ := json.Marshal(body[field])
					if !bytes.Contains(modelInput, []byte(`"type":"`+imageType+`"`)) {
						t.Errorf("first model request did not include the user image as %s", imageType)
					}
				}
				tools, _ := json.Marshal(body["tools"])
				if provider == "codex" {
					if !bytes.Contains(tools, []byte(`"name":"spawn_agent"`)) {
						t.Error("native Codex dispatch tool not available")
					}
					for _, name := range []string{"view_image", "shell_command", "exec_command", "apply_patch", "create_goal"} {
						if strings.Contains(string(tools), `"name":"`+name+`"`) {
							t.Errorf("native tool exposed: %s", name)
						}
					}
				}

				if !strings.Contains(string(tools), "read_demo") {
					t.Error("session MCP tool not available")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				emit := func(event string, data any) {
					raw, _ := json.Marshal(data)
					fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
				}
				answer := `{"message":"GATEWAY_OK","drafts":[]}`
				if provider == "codex" {
					item := map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "status": "completed", "content": []any{map[string]any{"type": "output_text", "text": answer, "annotations": []any{}}}}
					if callMCP {
						item = map[string]any{"id": "fc_fixture", "type": "function_call", "call_id": "call_fixture", "name": "read_demo", "namespace": "mcp__agentflow_session", "arguments": "{}", "status": "completed"}
					}
					if first {
						item = map[string]any{"id": "fc_native", "type": "function_call", "call_id": "call_native", "name": "view_image", "arguments": `{"path":"/tmp/loopforge-no-native-read"}`, "status": "completed"}
					}
					emit("response.created", map[string]any{"type": "response.created", "response": map[string]any{"id": "resp_fixture", "status": "in_progress", "output": []any{}}})
					emit("response.output_item.added", map[string]any{"type": "response.output_item.added", "output_index": 0, "item": item})
					emit("response.output_item.done", map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item})
					emit("response.completed", map[string]any{"type": "response.completed", "response": map[string]any{"id": "resp_fixture", "object": "response", "status": "completed", "model": "gateway-test-model", "output": []any{item}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 3, "total_tokens": 13}}})
				} else {
					emit("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_fixture", "type": "message", "role": "assistant", "model": "gateway-test-model", "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 0}}})
					block := map[string]any{"type": "text", "text": ""}
					delta := map[string]string{"type": "text_delta", "text": answer}
					stop := "end_turn"
					if first {
						block = map[string]any{"type": "tool_use", "id": "call_fixture", "name": "mcp__agentflow_session__read_demo", "input": map[string]any{}}
						delta = map[string]string{"type": "input_json_delta", "partial_json": "{}"}
						stop = "tool_use"
					}
					emit("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": block})
					emit("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": delta})
					emit("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
					emit("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 3}})
					emit("message_stop", map[string]string{"type": "message_stop"})
				}
			}))
			defer gateway.Close()
			dir := t.TempDir()
			imagePath := filepath.Join(dir, "screenshot.png")
			if err := os.WriteFile(imagePath, conversationTestPNG(t), 0o600); err != nil {
				t.Fatal(err)
			}
			config := filepath.Join(dir, "mcp.json")
			raw, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"agentflow_session": map[string]string{"type": "http", "url": mcp.URL}}})
			os.WriteFile(config, raw, 0600)
			user := domain.User{CodexAPIKey: "fixture-provider-key", CodexBaseURL: gateway.URL + "/v1", ClaudeCodeAPIKey: "fixture-provider-key", ClaudeCodeBaseURL: gateway.URL}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			out, _, err := runAssistantCLI(ctx, assistantCLIRequest{
				Executor: provider, Model: "gateway-test-model", Prompt: "Read demo then reply JSON.",
				MCPConfig: config, Native: true, SessionRoot: dir, ImagePaths: []string{imagePath},
			}, user, nil)
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if provider == "codex" && !deniedNative {
				t.Fatal("native tool did not pass through the denial hook")
			}
			if calls != 1 || requests < 2 || !strings.Contains(out, "GATEWAY_OK") {
				t.Fatalf("MCP/stream mismatch: requests=%d calls=%d output=%q", requests, calls, out)
			}
		})
	}
}

func TestAssistantConversationEngineKeepsLegacyExecutor(t *testing.T) {
	reply := []assistantMessage{{Role: "user", Content: "hi"}, {Role: "assistant", Model: "gpt-5.4", Content: "ok"}}
	if got := assistantConversationEngine(reply, "codex"); got != assistantEngineCodex {
		t.Fatalf("codex legacy = %q", got)
	}
	if got := assistantConversationEngine(reply, "claude"); got != assistantEngineClaude {
		t.Fatalf("claude legacy = %q", got)
	}
	if got := assistantConversationEngine(reply, "agy"); got != "agy" {
		t.Fatalf("agy legacy = %q", got)
	}
	if got := assistantConversationEngine(reply); got != assistantEngineCodeBuddy {
		t.Fatalf("unprefixed = %q", got)
	}
	if got := assistantConversationEngine(reply, "codebuddy"); got != assistantEngineCodeBuddy {
		t.Fatalf("codebuddy legacy = %q", got)
	}
	prefixed := []assistantMessage{{Role: "assistant", Model: "codex:gpt-5.4", Content: "ok"}}
	if got := assistantConversationEngine(prefixed, ""); got != assistantEngineCodex {
		t.Fatalf("prefix wins = %q", got)
	}
	role := []assistantMessage{{Role: "assistant", Model: "gpt-5.4", SpeakerAgentID: "role", Content: "ok"}}
	if got := assistantConversationEngine(role, "codex"); got != "" {
		t.Fatalf("role reply locked = %q", got)
	}
	if refusal := assistantEngineSwitchRefusal(assistantConversationEngine(reply, "codex"), "codex:gpt-5.4"); refusal != "" {
		t.Fatal(refusal)
	}
	if refusal := assistantEngineSwitchRefusal(assistantConversationEngine(reply, "codex"), "default"); refusal == "" {
		t.Fatal("expected refusal when a legacy codex session continues on CodeBuddy")
	}
}

func TestAssistantCodexAppServerDisablesNativeTools(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(config, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	inv, err := prepareAssistantCodexInvocation(assistantEngineInvocationOpts{Bin: "codex", Root: dir, Config: config, Prompt: "hi", Model: "gpt", SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if closer, ok := inv.command.Stdin.(interface{ Close() error }); ok {
		closer.Close()
	}
	joined := strings.Join(inv.command.Argv, "\n")
	for _, feature := range []string{"view_image", "goals", "shell_tool", "unified_exec"} {
		if !strings.Contains(joined, "features."+feature+"=false") {
			t.Fatalf("missing features.%s=false:\n%s", feature, joined)
		}
	}
	if !strings.Contains(joined, "features.hooks=true") || !strings.Contains(joined, "hooks.PreToolUse=") {
		t.Fatalf("guard hook missing:\n%s", joined)
	}
	// Hook trust is configured per thread and verified by TestCodexAppServerTurn.
	if strings.Contains(joined, "--dangerously-bypass-hook-trust") {
		t.Fatalf("app-server argv must not use the exec-only trust flag:\n%s", joined)
	}
	guard, err := os.ReadFile(filepath.Join(dir, "codex-native-guard.py"))
	if err != nil || !strings.Contains(string(guard), "native tools are disabled") {
		t.Fatalf("guard script = %q err=%v", guard, err)
	}
}

func TestAssistantUsesBoundRunnerLoginWithoutPersonalKey(t *testing.T) {
	// Keep reply-asset discovery inside the test's temporary directory.
	t.Setenv("TMPDIR", t.TempDir())
	h, user := workbenchFixture(t)
	runner := domain.Runner{
		ID: "local-login", OwnerUserID: user.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings,
		Runtimes: []domain.RunnerRuntime{
			{Provider: "codex", AuthMode: domain.RuntimeAuthLocal},
			{Provider: "claude-code", AuthMode: domain.RuntimeAuthLocal},
		},
	}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	h.generate = func(_ context.Context, _ string, actor domain.User) (string, error) {
		if actor.CodexAPIKey != "" || actor.ClaudeCodeAPIKey != "" {
			return "", fmt.Errorf("fixture unexpectedly has personal provider credentials")
		}
		return "runner reply", nil
	}
	target := domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: runner.ID}
	messages := []assistantMessage{{Role: "user", Content: "Hello"}}

	// A saved session owns the choice of machine on both generation entry points.
	if err := h.repo.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "bound-runner", ExecutionTarget: &target, ExecutionTargetLocked: true,
	}); err != nil {
		t.Fatal(err)
	}
	start := assistantRequest{SessionID: "bound-runner", Executor: "codex", Model: "gpt-local", Messages: messages}
	data, _ := json.Marshal(start)
	c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(data))
	h.startGeneration(c)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("generate on bound runner: %d %s", rec.Code, rec.Body)
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		generation, _ := h.repo.AssistantGeneration(user.ID, start.SessionID)
		if generation.Status == "completed" {
			break
		}
		if generation.Status == "failed" || time.Now().After(deadline) {
			t.Fatalf("generation = %s: %s", generation.Status, generation.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	saved, _ := h.repo.AssistantSession(user.ID, start.SessionID)
	if saved.Model != "codex:gpt-local" || saved.Execution() != target {
		t.Fatalf("saved model or runner changed: %q, %+v", saved.Model, saved.Execution())
	}

	for _, tc := range []struct {
		name   string
		target *domain.AssistantExecutionTarget
		want   int
	}{
		{"runner", &target, http.StatusOK},
		{"cloud", nil, http.StatusBadRequest},
		{"foreign", &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: "someone-else"}, http.StatusBadRequest},
		{"personal-key", &target, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "personal-key" {
				runner.Runtimes[1].AuthMode = domain.RuntimeAuthPersonal
				if err := h.repo.PutRunner(runner); err != nil {
					t.Fatal(err)
				}
			}
			req := assistantRequest{SessionID: tc.name + "-claude", Executor: "claude-code", Model: "sonnet", Messages: messages, ExecutionTarget: tc.target}
			body, _ := json.Marshal(req)
			c, rec := workbenchContext(user, "POST", "/api/assistant/chat", bytes.NewBuffer(body))
			h.chat(c)
			if rec.Code != tc.want {
				t.Fatalf("chat status %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
