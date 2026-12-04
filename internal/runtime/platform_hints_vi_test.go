package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestVietnameseMCPGuidanceKeepsToolContractsAndPlatformSafety(t *testing.T) {
	servers := []domain.MCPServerDefinition{
		{ID: "gongfeng-delivery", Transport: "http", URL: "https://gongfeng.example/mcp"},
		{ID: "agentflow-gate", Transport: "stdio"},
	}
	got := mcpUsageHint("claude-code", servers, locale.Vietnamese)
	for _, want := range []string{
		"## Cách dùng MCP",
		"gongfeng-delivery", "agentflow-gate", "gongfeng-delivery=gongfeng",
		"--mcp-config .agentflow/config/<agent>/mcp.json", "mcp__<server>__*",
		"AGENTFLOW_MCP_CONFIG", "agentflow mcp call", "curl", "mcporter",
		"mr-body.md", "get_commit_combined_status", "search_merge_request_notes",
		"get_review_intelligent_result", "create_merge_request",
		"update_merge_request", "create_merge_request_note", "SKIP_INFRA",
		"20", "90", "HEAD", "401",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Vietnamese platform MCP system guidance missing %q", want)
		}
	}
	if locale.ContainsHan(got) {
		t.Error("Vietnamese platform MCP system guidance still contains Chinese prose")
	}
	if got := mcpUsageHint("claude-code", nil, locale.Vietnamese); got != "" {
		t.Errorf("empty MCP config should not create guidance: %q", got)
	}

	// MCP IDs are provider/user data. Even an ID identical to a translation
	// dictionary key must remain byte-exact in the generated system prompt.
	rawID := "SOP 运行"
	raw := mcpUsageHint("claude-code", []domain.MCPServerDefinition{{ID: rawID, Transport: "stdio"}}, locale.Vietnamese)
	if !strings.Contains(raw, rawID) || strings.Contains(raw, "SOP run") {
		t.Fatalf("MCP ID must stay byte-exact, got %q", raw)
	}
}

func TestVietnameseMCPGuidanceCoversNativeExecutorPaths(t *testing.T) {
	cases := []struct{ kind, token string }{
		{"claude-code", "--mcp-config .agentflow/config/<agent>/mcp.json"},
		{"codebuddy", "--mcp-config .agentflow/config/<agent>/mcp.json"},
		{"codex", "-c mcp_servers.<server>.*"},
		{AgentCLICursor, "$HOME/" + agentCLIMCPPaths[AgentCLICursor]},
		{AgentCLIKimi, "$HOME/" + agentCLIMCPPaths[AgentCLIKimi]},
		{"nonstandard", "công cụ gốc"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			got := mcpUsageHint(tc.kind, []domain.MCPServerDefinition{{ID: "tools", Transport: "stdio"}}, locale.Vietnamese)
			if !strings.Contains(got, tc.token) {
				t.Errorf("%s Vietnamese MCP hint missing exact CLI path/flag %q", tc.kind, tc.token)
			}
			if locale.ContainsHan(got) {
				t.Errorf("%s Vietnamese MCP hint contains untranslated Chinese guidance", tc.kind)
			}
		})
	}
}

func TestVietnameseBrowserGuidanceKeepsSharedSessionAndRawToolIdentity(t *testing.T) {
	browser := []domain.MCPServerDefinition{{ID: BrowserMCPServerID, Transport: "http"}}
	got := browserUsageHint(browser, locale.Vietnamese)
	for _, want := range []string{
		"### Trình duyệt Agent", "Chromium", "Playwright",
		"mcp__" + BrowserMCPServerID + "__*",
		".agentflow/browser/", "người dùng", "ảnh chụp",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Vietnamese browser system guidance missing %q", want)
		}
	}
	if locale.ContainsHan(got) {
		t.Error("Vietnamese browser system guidance still contains Chinese prose")
	}
	if other := browserUsageHint(nil, locale.Vietnamese); other != "" {
		t.Errorf("no browser MCP must not emit browser guidance: %q", other)
	}
	if en := browserUsageHint(browser, locale.English); !strings.HasPrefix(en, "\n### Agent browser\n") {
		t.Fatalf("existing English browser guidance changed: %q", en)
	}
	if zh := browserUsageHint(browser, locale.Chinese); !strings.HasPrefix(zh, "\n### Agent 浏览器\n") {
		t.Fatalf("existing Chinese browser guidance changed: %q", zh)
	}
}

func TestVietnameseMaterializedSystemPromptKeepsCustomRoleRuleAndMCPIdentity(t *testing.T) {
	workspace := t.TempDir()
	const raw = "SOP 运行"
	role := domain.AgentDefinition{ID: "client-role", Name: "Agent 浏览器", Prompt: raw}
	bundle := domain.AgentAssetBundle{
		Rules: []domain.RuleDefinition{{
			ID: "client-rule", Name: raw, ProjectID: "client-project", Shared: true, Global: true, Content: raw,
		}},
		MCPServers: []domain.MCPServerDefinition{
			{ID: "gongfeng-delivery", Transport: "http", URL: "https://gongfeng.example/mcp"},
			{ID: BrowserMCPServerID, Transport: "http", URL: "http://127.0.0.1:9222/mcp"},
		},
	}
	_, err := materializeInvocation(workspace, "client-invocation", domain.ExecutorDefinition{Kind: "codex"}, role, bundle,
		InvocationOptions{Language: "vi", LocalizeBuiltinAssets: true})
	if err != nil {
		t.Fatal(err)
	}
	systemBytes, err := os.ReadFile(filepath.Join(workspace, ".agentflow", role.ID, "agent-system.md"))
	if err != nil {
		t.Fatal(err)
	}
	system := string(systemBytes)
	for _, want := range []string{
		"# Agent 浏览器", "### SOP 运行", "## Cách dùng MCP",
		"### Trình duyệt Agent", "mcp__" + BrowserMCPServerID + "__*",
		"gongfeng-delivery", "get_commit_combined_status", ".agentflow/browser/",
	} {
		if !strings.Contains(system, want) {
			t.Errorf("actual VI agent-system.md missing %q", want)
		}
	}
	ruleBytes, err := os.ReadFile(filepath.Join(workspace, ".agentflow", "rules", "client-rule.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(ruleBytes) != raw {
		t.Fatalf("user rule was rewritten while localizing system instructions: %q", ruleBytes)
	}
}
