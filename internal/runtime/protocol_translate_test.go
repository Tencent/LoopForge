package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestAnthropicToOpenAIRequest(t *testing.T) {
	req := anthropicMessagesRequest{
		Model:     "claude-sonnet-4-5",
		MaxTokens: 4096,
		System:    json.RawMessage(`"You are a coding agent."`),
		Messages: []anthropicMessage{
			{Role: "user", Content: json.RawMessage(`"Fix the bug."`)},
			{Role: "assistant", Content: json.RawMessage(`[{"type":"text","text":"ok"},{"type":"tool_use","id":"tu_1","name":"bash","input":{"cmd":"ls"}}]`)},
			{Role: "user", Content: json.RawMessage(`[{"type":"tool_result","tool_use_id":"tu_1","content":"file.go"}]`)},
		},
		Tools: []anthropicTool{{Name: "bash", Description: "run a command", InputSchema: json.RawMessage(`{"type":"object"}`)}},
	}
	got := anthropicToOpenAI(req, "deepseek-chat")
	if got.Model != "deepseek-chat" {
		t.Fatalf("model override lost: %q", got.Model)
	}
	if len(got.Messages) != 4 {
		t.Fatalf("expected 4 messages, got %d: %+v", len(got.Messages), got.Messages)
	}
	if got.Messages[0].Role != "system" || !strings.Contains(string(got.Messages[0].Content), "coding agent") {
		t.Fatalf("system message wrong: %+v", got.Messages[0])
	}
	assistant := got.Messages[2]
	if assistant.Role != "assistant" || len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].Function.Name != "bash" {
		t.Fatalf("assistant tool_use lost: %+v", assistant)
	}
	toolMsg := got.Messages[3]
	if toolMsg.Role != "tool" || toolMsg.ToolCallID != "tu_1" || !strings.Contains(string(toolMsg.Content), "file.go") {
		t.Fatalf("tool_result lost: %+v", toolMsg)
	}
	if len(got.Tools) != 1 || got.Tools[0].Function.Name != "bash" {
		t.Fatalf("tools lost: %+v", got.Tools)
	}
}

func TestOpenAIToAnthropicRequest(t *testing.T) {
	req := openAIChatRequest{
		Model:     "deepseek-chat",
		MaxTokens: 4096,
		Messages: []openAIMessage{
			{Role: "system", Content: json.RawMessage(`"You are a coding agent."`)},
			{Role: "user", Content: json.RawMessage(`"Fix the bug."`)},
			{Role: "assistant", Content: json.RawMessage(`"ok"`), ToolCalls: []openAIToolCall{{ID: "call_1", Type: "function", Function: openAIToolCallFn{Name: "bash", Arguments: `{"cmd":"ls"}`}}}},
			{Role: "tool", ToolCallID: "call_1", Content: json.RawMessage(`"file.go"`)},
		},
		Tools: []openAITool{{Type: "function", Function: openAIFunction{Name: "bash", Description: "run a command", Parameters: json.RawMessage(`{"type":"object"}`)}}},
	}
	got := openAIToAnthropic(req, "claude-sonnet-4-5")
	if got.Model != "claude-sonnet-4-5" {
		t.Fatalf("model override lost: %q", got.Model)
	}
	if !strings.Contains(string(got.System), "coding agent") {
		t.Fatalf("system lost: %s", got.System)
	}
	if len(got.Messages) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(got.Messages))
	}
	assistant := got.Messages[1]
	var blocks []anthropicContentBlock
	if err := json.Unmarshal(assistant.Content, &blocks); err != nil {
		t.Fatalf("assistant content: %v", err)
	}
	var hasToolUse bool
	for _, b := range blocks {
		if b.Type == "tool_use" && b.Name == "bash" {
			hasToolUse = true
		}
	}
	if !hasToolUse {
		t.Fatalf("assistant tool_use lost: %s", assistant.Content)
	}
	toolResult := got.Messages[2]
	var resultBlocks []anthropicContentBlock
	_ = json.Unmarshal(toolResult.Content, &resultBlocks)
	if len(resultBlocks) != 1 || resultBlocks[0].Type != "tool_result" || resultBlocks[0].ToolUseID != "call_1" {
		t.Fatalf("tool result lost: %s", toolResult.Content)
	}
	if len(got.Tools) != 1 || got.Tools[0].Name != "bash" {
		t.Fatalf("tools lost: %+v", got.Tools)
	}
}

func TestTranslatorNonStreamingRoundTrip(t *testing.T) {
	// Upstream: a fake OpenAI Chat Completions backend.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var req openAIChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if req.Model != "deepseek-chat" {
			t.Fatalf("upstream model = %q", req.Model)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openAIChatResponse{
			ID: "chatcmpl-1",
			Choices: []openAIChatChoice{{
				Message:      openAIMessage{Role: "assistant", Content: json.RawMessage(`"done"`)},
				FinishReason: "stop",
			}},
			Usage: openAIUsage{PromptTokens: 10, CompletionTokens: 3, TotalTokens: 13},
		})
	}))
	defer upstream.Close()

	translator := NewTranslator(TranslateTarget{BaseURL: upstream.URL, Protocol: AgentCLIProtocolChat, APIKey: "sk-upstream", Model: "deepseek-chat"}, "")
	ts := httptest.NewServer(translator)
	defer ts.Close()

	body := `{"model":"claude-sonnet-4-5","max_tokens":100,"system":"hi","messages":[{"role":"user","content":"hello"}],"stream":false}`
	resp, err := http.Post(ts.URL+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out anthropicMessageResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.StopReason != "end_turn" || out.Usage.OutputTokens != 3 || len(out.Content) != 1 || out.Content[0].Text != "done" {
		t.Fatalf("unexpected response: %+v", out)
	}
}

func TestTranslatorAuthRequired(t *testing.T) {
	translator := NewTranslator(TranslateTarget{BaseURL: "http://example.invalid", Protocol: AgentCLIProtocolChat}, "secret-token")
	ts := httptest.NewServer(translator)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", resp.StatusCode)
	}
}

func TestBindClaudeCodeProviderArgvRoutesThroughTranslator(t *testing.T) {
	// A Chat Completions provider must route Claude Code through the translator.
	argv := []string{"claude", "-p", "--model", "deepseek-chat", "--", "prompt"}
	env := map[string]string{}
	argv, env, server, err := BindClaudeCodeProviderArgv(argv, env, ProviderCredential{
		APIKey: "ds-key", BaseURL: "https://api.deepseek.com/v1", Protocol: AgentCLIProtocolChat,
	}, "local")
	if err != nil {
		t.Fatal(err)
	}
	if server == nil {
		t.Fatal("expected a translator server for a Chat provider")
	}
	defer server.Close()
	if env["ANTHROPIC_AUTH_TOKEN"] == "" || env["ANTHROPIC_BASE_URL"] != server.SandboxURL("local") {
		t.Fatalf("CLI env not pointed at translator: %v", env)
	}
	for _, a := range argv {
		if a == "--model" || a == "deepseek-chat" {
			t.Fatalf("--model should be dropped before the translator rewrites it: %v", argv)
		}
	}
	// A Messages provider binds directly, no translator.
	argv2 := []string{"claude", "-p", "--model", "claude-sonnet-4-5", "--", "prompt"}
	_, env2, server2, err := BindClaudeCodeProviderArgv(argv2, map[string]string{}, ProviderCredential{
		APIKey: "anthropic-key", BaseURL: "https://api.anthropic.com",
	}, "local")
	if err != nil {
		t.Fatal(err)
	}
	if server2 != nil {
		t.Fatal("Messages provider must not start a translator")
	}
	if env2["ANTHROPIC_API_KEY"] != "anthropic-key" {
		t.Fatalf("direct binding lost: %v", env2)
	}
}

func TestResolveClaudeCodeCredential(t *testing.T) {
	user := domain.User{
		ClaudeCodeAPIKey: "legacy-key", ClaudeCodeBaseURL: "https://api.anthropic.com",
		ClaudeCodeProviderID: "deepseek",
		ModelProviders: []domain.ModelProvider{
			{ID: "deepseek", BaseURL: "https://api.deepseek.com/v1", Protocol: domain.AgentCLIProtocolChat, APIKey: "ds-key"},
		},
	}
	cred := ResolveClaudeCodeCredential(user)
	if cred.APIKey != "ds-key" || cred.Protocol != domain.AgentCLIProtocolChat || cred.BaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("provider credential not resolved: %+v", cred)
	}
	// No provider binding → legacy fields.
	user.ClaudeCodeProviderID = ""
	if cred := ResolveClaudeCodeCredential(user); cred.APIKey != "legacy-key" {
		t.Fatalf("legacy credential not used: %+v", cred)
	}
}
