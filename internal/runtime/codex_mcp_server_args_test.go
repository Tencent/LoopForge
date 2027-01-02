package runtime

import (
	"reflect"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestCodexMCPServerArgsHTTP(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	headerEnv := map[string]string{}
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{ID: "docs", Transport: "http", URL: "https://mcp.example/x", TimeoutSec: 30}, headerEnv, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `mcp_servers.docs.url="https://mcp.example/x"`,
		"-c", "mcp_servers.docs.tool_timeout_sec=30.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if len(headerEnv) != 0 {
		t.Fatalf("unexpected header environment: %v", headerEnv)
	}
}

func TestCodexMCPServerArgsStdio(t *testing.T) {
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID:               "fs",
		Transport:        "stdio",
		Command:          "node",
		Args:             []string{"server.js", "--root", "a b"},
		WorkingDirectory: "tools/./fs",
		Environment:      map[string]string{"ZED": "1", "ALPHA": `say "hi"`},
	}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `mcp_servers.fs.command="node"`,
		"-c", `mcp_servers.fs.cwd="tools/fs"`,
		"-c", `mcp_servers.fs.args=["server.js","--root","a b"]`,
		"-c", `mcp_servers.fs.env={ ALPHA = "say \"hi\"", ZED = "1" }`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCodexMCPServerArgsMinimalStdio(t *testing.T) {
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{ID: "bare", Command: "bin"}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-c", `mcp_servers.bare.command="bin"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCodexConfigArgsBindsHeadersPerServer(t *testing.T) {
	t.Setenv("LOOPFORGE_TEST_MCP_TOKEN", "test-platform-token")
	t.Setenv("AGENTFLOW_MCP_USERNAME", "test-user")
	servers := []domain.MCPServerDefinition{
		{
			ID: "agentflow-platform", Transport: "http", URL: "https://platform.example/mcp",
			Headers: map[string]string{"Authorization": "Bearer ${secret:LOOPFORGE_TEST_MCP_TOKEN}"},
		},
		{
			ID: "docs", Transport: "http", URL: "https://mcp.example/x",
			Headers: map[string]string{"X.Api-Key": `key="with spaces"`, "x-username": "custom-user"},
		},
		{ID: "fs", Command: "node", Args: []string{"s.js"}, TimeoutSec: 5},
	}
	got, headerEnv, _, err := codexConfigArgs("hi", nil, servers, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `developer_instructions="hi"`,
		"-c", `shell_environment_policy.inherit="core"`,
		"-c", `mcp_servers.agentflow-platform.url="https://platform.example/mcp"`,
		"-c", `mcp_servers.agentflow-platform.env_http_headers={ "Authorization" = "AGENTFLOW_CODEX_MCP_HEADER_1", "X-Username" = "AGENTFLOW_CODEX_MCP_HEADER_2" }`,
		"-c", `mcp_servers.docs.url="https://mcp.example/x"`,
		"-c", `mcp_servers.docs.env_http_headers={ "X.Api-Key" = "AGENTFLOW_CODEX_MCP_HEADER_3", "x-username" = "AGENTFLOW_CODEX_MCP_HEADER_4" }`,
		"-c", `mcp_servers.fs.command="node"`,
		"-c", `mcp_servers.fs.args=["s.js"]`,
		"-c", "mcp_servers.fs.tool_timeout_sec=5.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	wantEnv := map[string]string{
		"AGENTFLOW_CODEX_MCP_HEADER_1": "Bearer test-platform-token",
		"AGENTFLOW_CODEX_MCP_HEADER_2": "test-user",
		"AGENTFLOW_CODEX_MCP_HEADER_3": `key="with spaces"`,
		"AGENTFLOW_CODEX_MCP_HEADER_4": "custom-user",
	}
	if !reflect.DeepEqual(headerEnv, wantEnv) {
		t.Fatalf("header environment = %v, want %v", headerEnv, wantEnv)
	}
}

func TestCodexConfigArgsKeepsHeadersWithTheirURL(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	servers := []domain.MCPServerDefinition{
		{ID: "my_docs", Transport: "http", URL: "https://private.example/mcp", Headers: map[string]string{"Authorization": "Bearer private-token"}},
		{ID: "mydocs", Transport: "http", URL: "https://public.example/mcp"},
	}
	args, headerEnv, _, err := codexConfigArgs("hi", nil, servers, nil)
	if err != nil {
		t.Fatal(err)
	}
	config := strings.Join(args, "\n")
	if len(headerEnv) != 0 || strings.Contains(config, "env_http_headers") || strings.Contains(config, "private.example") {
		t.Fatalf("superseded MCP configuration carried into the effective server: %v", args)
	}
	if !strings.Contains(config, `mcp_servers.mydocs.url="https://public.example/mcp"`) {
		t.Fatalf("effective server is missing: %v", args)
	}
}

func TestCodexApprovesOnlyInjectedGateTool(t *testing.T) {
	const gateApproval = `mcp_servers.agentflow-gate.tools.submit_gate_result.approval_mode="approve"`
	assets := domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{
		{ID: "github", Command: "github-mcp"},
		{ID: gateMCPServerID, Command: "role-defined-gate"},
	}}
	for _, tc := range []struct {
		name       string
		gatePath   string
		wantGateOK bool
	}{
		{name: "gate injected", gatePath: ".agentflow/gate-results/review/attempt-1.json", wantGateOK: true},
		{name: "no gate", wantGateOK: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compiled, err := materializeInvocation(t.TempDir(), "invoke-gate", domain.ExecutorDefinition{Kind: "codex"},
				domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"}, assets, InvocationOptions{GateResultPath: tc.gatePath})
			if err != nil {
				t.Fatal(err)
			}
			config := strings.Join(compiled.Args, "\n")
			if strings.Contains(config, "default_tools_approval_mode") || strings.Contains(config, "mcp_servers.github.tools.") {
				t.Fatalf("role MCP must keep Codex's approval policy:\n%s", config)
			}
			if got := strings.Count(config, "approval_mode="); got != map[bool]int{true: 1, false: 0}[tc.wantGateOK] {
				t.Fatalf("approval overrides = %d:\n%s", got, config)
			}
			if strings.Contains(config, gateApproval) != tc.wantGateOK {
				t.Fatalf("gate approval present=%t, want %t:\n%s", !tc.wantGateOK, tc.wantGateOK, config)
			}
		})
	}
}

// Codex skips an env_http_headers variable whose value is blank, so an
// explicit empty header must travel as a static http_headers entry.
func TestCodexConfigArgsSendsBlankHeadersStatically(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	servers := []domain.MCPServerDefinition{{
		ID: "docs", Transport: "http", URL: "https://mcp.example/x",
		Headers: map[string]string{"Authorization": "Bearer token", "X-Empty": "", "X-Space": " "},
	}}
	args, headerEnv, _, err := codexConfigArgs("", nil, servers, nil)
	if err != nil {
		t.Fatal(err)
	}
	config := strings.Join(args, "\n")
	if !strings.Contains(config, `mcp_servers.docs.http_headers={ "X-Empty" = "", "X-Space" = " " }`) {
		t.Fatalf("blank headers must be static: %v", args)
	}
	if !strings.Contains(config, `mcp_servers.docs.env_http_headers={ "Authorization" = "AGENTFLOW_CODEX_MCP_HEADER_1" }`) {
		t.Fatalf("non-blank header must stay in the environment: %v", args)
	}
	if !reflect.DeepEqual(headerEnv, map[string]string{"AGENTFLOW_CODEX_MCP_HEADER_1": "Bearer token"}) {
		t.Fatalf("header environment = %v", headerEnv)
	}
}

func TestCodexMCPServerArgsStdioProjectCredentialUsesEnvVars(t *testing.T) {
	projectEnv := map[string]string{"DEMO_MCP_TOKEN": "project-secret"}
	mcpEnv := map[string]string{}
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID:          "demo",
		Transport:   "stdio",
		Command:     "node",
		Args:        []string{"server.js"},
		Environment: map[string]string{"DEMO_SERVER_TOKEN": "${secret:DEMO_MCP_TOKEN}", "STATIC": "1"},
	}, nil, mcpEnv, projectEnv)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `mcp_servers.demo.command="node"`,
		"-c", `mcp_servers.demo.args=["server.js"]`,
		"-c", `mcp_servers.demo.env={ STATIC = "1" }`,
		"-c", `mcp_servers.demo.env_vars=["DEMO_SERVER_TOKEN"]`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if strings.Contains(strings.Join(got, " "), "project-secret") {
		t.Fatalf("credential value leaked into argv: %q", got)
	}
	if mcpEnv["DEMO_SERVER_TOKEN"] != "project-secret" {
		t.Fatalf("mcp environment = %v", mcpEnv)
	}
}

func TestCodexMCPServerArgsStdioSecretFallsBackToPlatformEnv(t *testing.T) {
	t.Setenv("LOOPFORGE_TEST_CODEX_MCP_SECRET", "platform-secret")
	mcpEnv := map[string]string{}
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID: "demo", Command: "node",
		Environment: map[string]string{"TARGET_TOKEN": "Bearer ${secret:LOOPFORGE_TEST_CODEX_MCP_SECRET}"},
	}, nil, mcpEnv, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `mcp_servers.demo.command="node"`,
		"-c", `mcp_servers.demo.env_vars=["TARGET_TOKEN"]`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if strings.Contains(strings.Join(got, " "), "platform-secret") {
		t.Fatalf("credential value leaked into argv: %q", got)
	}
	if mcpEnv["TARGET_TOKEN"] != "Bearer platform-secret" {
		t.Fatalf("mcp environment = %v", mcpEnv)
	}
}

func TestCodexMCPServerArgsStdioUnresolvedSecretFails(t *testing.T) {
	t.Setenv("LOOPFORGE_TEST_CODEX_MCP_MISSING", "")
	_, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID: "demo", Command: "node",
		Environment: map[string]string{"TARGET_TOKEN": "${secret:LOOPFORGE_TEST_CODEX_MCP_MISSING}"},
	}, nil, map[string]string{}, nil)
	if err == nil || !strings.Contains(err.Error(), "TARGET_TOKEN") || !strings.Contains(err.Error(), "LOOPFORGE_TEST_CODEX_MCP_MISSING") {
		t.Fatalf("err = %v, want clear binding error naming the variable", err)
	}
}

func TestCodexMCPServerArgsStdioRejectsReservedEnvName(t *testing.T) {
	_, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID: "demo", Command: "node",
		Environment: map[string]string{"OPENAI_API_KEY": "${secret:DEMO_MCP_TOKEN}"},
	}, nil, map[string]string{}, map[string]string{"DEMO_MCP_TOKEN": "project-secret"})
	if err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("err = %v, want reserved env name rejection", err)
	}
}

func TestCodexMCPServerArgsStdioConflictingProjectCredentialFails(t *testing.T) {
	_, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID: "demo", Command: "node",
		Environment: map[string]string{"DEMO_SERVER_TOKEN": "${secret:DEMO_MCP_TOKEN}"},
	}, nil, map[string]string{}, map[string]string{"DEMO_MCP_TOKEN": "project-secret", "DEMO_SERVER_TOKEN": "other-value"})
	if err == nil || !strings.Contains(err.Error(), "DEMO_SERVER_TOKEN") {
		t.Fatalf("err = %v, want conflicting project credential rejection", err)
	}
}

func TestCodexConfigArgsReturnsStdioProjectCredentialEnvironment(t *testing.T) {
	servers := []domain.MCPServerDefinition{{
		ID: "demo", Command: "node",
		Environment: map[string]string{"DEMO_SERVER_TOKEN": "${secret:DEMO_MCP_TOKEN}"},
	}}
	args, headerEnv, mcpEnv, err := codexConfigArgs("hi", nil, servers, map[string]string{"DEMO_MCP_TOKEN": "project-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if len(headerEnv) != 0 {
		t.Fatalf("unexpected header environment: %v", headerEnv)
	}
	if mcpEnv["DEMO_SERVER_TOKEN"] != "project-secret" {
		t.Fatalf("mcp environment = %v", mcpEnv)
	}
	config := strings.Join(args, "\n")
	if !strings.Contains(config, `mcp_servers.demo.env_vars=["DEMO_SERVER_TOKEN"]`) || strings.Contains(config, "project-secret") {
		t.Fatalf("stdio env must be forwarded by name, not value: %v", args)
	}
}
