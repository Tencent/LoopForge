package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestEnglishSessionToolsDescribeTheActualApprovalPolicy(t *testing.T) {
	reply := agentToolDescriptor{Name: submitAssistantReplyTool, Description: "提交待确认草稿"}
	write := agentToolDescriptor{
		Name:        "agentflow__issues_save",
		Description: "平台写入工具（已授权直接执行）：Save a requirement.",
	}
	for _, tt := range []struct {
		mode        string
		instruction string
		writePolicy string
	}{
		{AssistantApprovalConfirm, "It executes only after confirmation.", ""},
		{AssistantApprovalAssisted, "Call platform write tools directly for AI approval.", "Platform write subject to independent AI approval. "},
		{AssistantApprovalAuto, "Call authorized writes directly in full access mode", "Authorized platform write. "},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			session := &AgentToolSession{
				ctx:      locale.WithContext(context.Background(), locale.English),
				ExecMode: assistantExecModeForApproval(tt.mode),
			}
			if got := localizeSessionTool(session, reply).Description; !strings.Contains(got, tt.instruction) {
				t.Errorf("reply tool describes the wrong approval policy: %q", got)
			}
			if tt.writePolicy != "" {
				want := tt.writePolicy + "Save a requirement."
				if got := localizeSessionTool(session, write).Description; got != want {
					t.Errorf("write tool description = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestEnglishSessionToolSchemaPreservesArgumentNamesAndValues(t *testing.T) {
	const original = `{
		"type":"object",
		"required":["人工验收"],
		"properties":{
			"人工验收":{"type":"string","description":"人工验收","enum":["人工验收","开发实现"],"default":"人工验收"},
			"options":{"anyOf":[{"type":"array","description":"交付汇总"},{"type":"boolean","description":"调用方自定义说明"}]}
		}
	}`
	const translated = `{
		"type":"object",
		"required":["人工验收"],
		"properties":{
			"人工验收":{"type":"string","description":"Human acceptance","enum":["人工验收","开发实现"],"default":"人工验收"},
			"options":{"anyOf":[{"type":"array","description":"Summarize delivery"},{"type":"boolean","description":"调用方自定义说明"}]}
		}
	}`
	session := &AgentToolSession{ctx: locale.WithContext(context.Background(), locale.English)}
	tool := agentToolDescriptor{
		Name:        submitClarificationTool,
		Description: "提交澄清结果",
		InputSchema: json.RawMessage(original),
	}
	got := localizeSessionTool(session, tool)
	if !strings.Contains(got.Description, "at least two distinct options") {
		t.Errorf("clarification tool description = %q", got.Description)
	}
	var gotSchema, wantSchema any
	if err := json.Unmarshal(got.InputSchema, &gotSchema); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(translated), &wantSchema); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotSchema, wantSchema) {
		t.Errorf("localized schema = %s, want %s", got.InputSchema, translated)
	}

	// The same cached descriptor can be served to a legacy client or belong
	// to a third-party tool whose own schema copy the platform does not own.
	legacy := localizeSessionTool(nil, tool)
	if legacy.Description != tool.Description || string(legacy.InputSchema) != original {
		t.Errorf("legacy tool changed: %+v", legacy)
	}
	upstream := tool
	upstream.Name, upstream.ServerID = "notes__publish", "notes"
	if got := localizeSessionTool(session, upstream); got.Description != upstream.Description || string(got.InputSchema) != original {
		t.Errorf("third-party tool changed: %+v", got)
	}
}

func TestAgentToolHandoffErrorUsesTurnLanguage(t *testing.T) {
	gateway := &agentToolGateway{}
	call := json.RawMessage(`{"name":"workbench_tool_schema","arguments":{"name":"issues_list"}}`)
	for _, tt := range []struct {
		turnLanguage    locale.Language
		requestLanguage locale.Language
		instruction     string
	}{
		{locale.English, locale.Chinese, "Reply only “Okay.” and end this phase"},
		{locale.Chinese, locale.English, "只回复一句「好的。」并结束本阶段"},
	} {
		t.Run(string(tt.turnLanguage), func(t *testing.T) {
			session := &AgentToolSession{ctx: locale.WithContext(context.Background(), tt.turnLanguage), Token: "test-turn"}
			session.requestMode(domain.AssistantModeWorkspace)
			request := withAgentToolToken(locale.WithContext(context.Background(), tt.requestLanguage), session.Token)

			result, err := gateway.callTool(request, session, call)
			if err != nil {
				t.Fatal(err)
			}
			content, ok := result["content"].([]map[string]any)
			if result["isError"] != true || !ok || len(content) != 1 {
				t.Fatalf("expected the tool to decline the call during handoff, got %#v", result)
			}
			text, _ := content[0]["text"].(string)
			if !strings.Contains(text, tt.instruction) {
				t.Errorf("handoff response = %q, want the turn's language (%s)", text, tt.turnLanguage)
			}
		})
	}
}
