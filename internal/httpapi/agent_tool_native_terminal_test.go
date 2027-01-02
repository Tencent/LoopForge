package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestAssistantProgressSubmissionCannotEndToolExecution(t *testing.T) {
	h, user := workbenchFixture(t)
	gateway := &agentToolGateway{deps: h.deps}
	for _, mode := range []assistantExecMode{{}, {AutoWrite: true, ConfirmDangerous: true}, {AutoWrite: true}} {
		cancelled := false
		session := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "workbench", User: user, UserID: user.ID, ExecMode: mode, Final: make(chan AgentTerminalResult, 1), CancelModel: func() { cancelled = true }}
		result, err := gateway.callTerminal(session, submitAssistantReplyTool, json.RawMessage(`{"message":"稍等，我先看看项目里有哪些可用 LOOP。","drafts":[]}`))
		if err != nil || result["isError"] != true || session.finished() || cancelled {
			t.Fatalf("progress reply terminated execution: result=%v err=%v cancelled=%v", result, err, cancelled)
		}
		if _, ok := session.takeFinal(); ok {
			t.Fatal("progress reply became the final answer")
		}
		result, err = gateway.callTerminal(session, submitAssistantReplyTool, json.RawMessage(`{"message":"创建需求","drafts":[{"body":{"title":"演练需求"}}]}`))
		encoded, _ := json.Marshal(result)
		if err != nil || result["isError"] != true || !strings.Contains(string(encoded), "tool 字段") || session.finished() || cancelled {
			t.Fatalf("missing tool did not give recoverable validation: result=%v err=%v", result, err)
		}
		// Read tools must remain callable so the model can finish preparing its draft.
		if _, err := gateway.callTool(context.Background(), session, json.RawMessage(`{"name":"workbench_tool_schema","arguments":{"name":"issues_dispatch"}}`)); err != nil {
			t.Fatalf("cannot continue querying after rejected progress: %v", err)
		}
		result, err = gateway.callTerminal(session, submitAssistantReplyTool, json.RawMessage(`{"message":"已核对需求，确认后派发。","drafts":[{"tool":"issues_dispatch","path":{"id":"workbench-issue"},"proposal":{"reason":"整件需求走 LOOP","timing":"start"}}]}`))
		if err != nil || result["isError"] == true || !session.finished() || !cancelled {
			t.Fatalf("valid draft did not finish: result=%v err=%v", result, err)
		}
		final, ok := session.takeFinal()
		if !ok || final.Assistant == nil || len(final.Assistant.Drafts) != 1 {
			t.Fatal("lost valid confirmation draft")
		}
	}
}

func TestCodeBuddyTerminalToolsDoNotRequireDeferredSearch(t *testing.T) {
	files, err := writeAgentToolFiles(t.TempDir(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(files.Cleanup)
	raw, err := os.ReadFile(files.MCPConfig)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Servers map[string]struct {
			Type  string `json:"type"`
			URL   string `json:"url"`
			Defer *bool  `json:"defer_loading"`
			Tools map[string]struct {
				Defer *bool `json:"defer_loading"`
			} `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	server, ok := cfg.Servers[agentToolSessionMCPServerID]
	if !ok || len(cfg.Servers) != 1 || server.Type != "http" || server.URL == "" {
		t.Fatal("missing CodeBuddy session gateway")
	}
	if server.Defer != nil {
		t.Fatal("business tools must retain normal deferred discovery")
	}
	names := []string{submitAssistantReplyTool, submitClarificationTool, submitNotificationReportTool, "workbench_tool_schema"}
	if len(server.Tools) != len(names) {
		t.Fatal("only terminal tools and draft schema helper should have a loading override")
	}
	for _, name := range names {
		tool, ok := server.Tools[name]
		if !ok || tool.Defer == nil || *tool.Defer {
			t.Fatalf("terminal %s still depends on ToolSearch", name)
		}
	}
	// These files only feed the host-side CodeBuddy path. Generic runtime
	// providers retain their own materialized MCP files.
	command, err := prepareAssistantCommand(assistantCommandOpts{Bin: "codebuddy", Config: files.MCPConfig, Settings: files.Settings, Prompt: "hi", Native: true})
	if err != nil {
		t.Fatal(err)
	}
	if command.Provider != "codebuddy" {
		t.Fatalf("unexpected provider %s", command.Provider)
	}
}

// Pinned terminal tools are absent from the first model request when the
// gateway connects after CodeBuddy's short headless MCP wait, and they are
// not in the deferred index, so every session-gateway process must wait.
func TestCodeBuddyWaitsForSessionGatewayBeforeFirstRequest(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "codebuddy")
	script := "#!/bin/sh\nprintf '{\"type\":\"result\",\"result\":\"wait=%s\"}\\n' \"$CODEBUDDY_FIRST_RUN_MCP_PREWAIT_TIMEOUT_MS\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", filepath.Join(root, "sessions"))
	files, err := writeAgentToolFiles(t.TempDir(), strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(files.Cleanup)
	want := "wait=" + strconv.FormatInt(agentToolSessionMCPStartupWait.Milliseconds(), 10)
	user := domain.User{ID: 7, CodeBuddyAPIKey: "test-key"}
	for _, resume := range []bool{false, true} {
		raw, _, err := runAssistantCLI(context.Background(), assistantCLIRequest{Prompt: "hi", SessionID: "af-wait", Resume: resume, UserID: user.ID, Native: true, MCPConfig: files.MCPConfig, Settings: files.Settings}, user, nil)
		if err != nil || raw != want {
			t.Fatalf("assistant resume=%v: got %q err=%v, want %q", resume, raw, err, want)
		}
	}
	h := &streamHandlers{}
	_, out, _, err := h.runClarifyTurn(context.Background(), root, bin, clarifyDefaultModel, "p", "clarify-wait", "af-wait", filepath.Join(root, "clarify-home"), false,
		runtime.RunCredentials{CodeBuddy: runtime.CodeBuddyCredential{APIKey: "test-key"}}, func(string, any) {}, clarifyTurnOpts{Native: true, MCPConfig: files.MCPConfig, Settings: files.Settings})
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("clarify: got %q err=%v, want %q", out, err, want)
	}
}

func TestAssistantPromptsNameCallableMCPSubmissionTool(t *testing.T) {
	name := "mcp__agentflow_session__" + submitAssistantReplyTool
	for _, mode := range []string{AssistantApprovalConfirm, AssistantApprovalAssisted, AssistantApprovalAuto} {
		prompt := assistantSystemPromptForMode(mode)
		if !strings.Contains(prompt, name) || !strings.Contains(prompt, "不要把 submit_assistant_reply 裸名当成内置工具") {
			t.Fatalf("mode %s lacks qualified submission guidance", mode)
		}
	}
	if !strings.Contains(assistantNativeRetryPrompt(), name) {
		t.Fatal("terminal retry must name the actual MCP tool")
	}
	h := &assistantHandlers{}
	prompt := h.turnPrompt(assistantRequest{Messages: []assistantMessage{{Role: "user", Content: "save"}}}, t.TempDir(), true)
	if !strings.Contains(prompt, "待确认的平台写入仍须通过 "+name) {
		t.Fatal("resumed turns must refresh the qualified submission name")
	}
}

func TestAssistantDeferredWorkCannotDependOnSessionCron(t *testing.T) {
	for _, tool := range []string{"CronCreate", "CronList", "CronDelete", "Monitor"} {
		if !strings.Contains(nativeDisallowedTools, tool) {
			t.Fatalf("ephemeral tool %s remains enabled", tool)
		}
	}
	prompt := assistantSystemPromptForMode(AssistantApprovalAuto)
	if !strings.Contains(prompt, "平台持久化定时任务") || !strings.Contains(prompt, "未实际保存成功不得承诺") {
		t.Fatal("missing durable scheduling contract")
	}
}

func TestSubmitAssistantReplySchemaEnumUniqueAndSorted(t *testing.T) {
	var assertUniqueEnums func(path string, node any)
	assertUniqueEnums = func(path string, node any) {
		switch v := node.(type) {
		case map[string]any:
			if rawEnum, ok := v["enum"]; ok {
				items, ok := rawEnum.([]any)
				if !ok {
					t.Fatalf("%s.enum is not an array: %T", path, rawEnum)
				}
				seen := make(map[string]struct{}, len(items))
				for _, item := range items {
					key, _ := json.Marshal(item)
					s := string(key)
					if _, dup := seen[s]; dup {
						t.Fatalf("%s.enum contains duplicate value %s", path, s)
					}
					seen[s] = struct{}{}
				}
			}
			for k, child := range v {
				assertUniqueEnums(path+"."+k, child)
			}
		case []any:
			for i, child := range v {
				assertUniqueEnums(path+"["+strconv.Itoa(i)+"]", child)
			}
		}
	}

	execModes := []assistantExecMode{
		{},
		{AutoWrite: true, ConfirmDangerous: true},
		{AutoWrite: true, ReviewWrites: true},
		{AutoWrite: true},
	}
	for _, mode := range []AgentToolMode{AgentToolReport, AgentToolClarify, AgentToolAssistant} {
		for _, exec := range execModes {
			for _, desc := range terminalToolDescriptors(mode, exec) {
				var parsed any
				if err := json.Unmarshal(desc.InputSchema, &parsed); err != nil {
					t.Fatalf("mode=%s tool=%s invalid schema json: %v", mode, desc.Name, err)
				}
				assertUniqueEnums(desc.Name, parsed)
			}
		}
	}

	raw, err := json.Marshal(submitAssistantReplySchema(assistantExecMode{}))
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Properties struct {
			Drafts struct {
				Items struct {
					Properties struct {
						Tool struct {
							Enum []string `json:"enum"`
						} `json:"tool"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"drafts"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	enum := parsed.Properties.Drafts.Items.Properties.Tool.Enum
	if len(enum) == 0 {
		t.Fatal("drafts[].tool.enum must not be empty")
	}
	if !slices.IsSorted(enum) {
		t.Fatalf("drafts[].tool.enum is not sorted: %v", enum)
	}
	count := 0
	for _, name := range enum {
		if name == "assistant_tasks_save" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("assistant_tasks_save appeared %d times in drafts[].tool.enum, want 1", count)
	}
}
