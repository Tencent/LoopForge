package runtime

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestCodexMCPServerArgsHTTP(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{ID: "docs", Transport: "http", URL: "https://mcp.example/x", TimeoutSec: 30}, map[string]string{})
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
}

func TestCodexMCPServerArgsStdio(t *testing.T) {
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{
		ID:               "fs",
		Transport:        "stdio",
		Command:          "node",
		Args:             []string{"server.js", "--root", "a b"},
		WorkingDirectory: "tools/./fs",
		Environment:      map[string]string{"ZED": "1", "ALPHA": `say "hi"`},
		Headers:          map[string]string{"Authorization": "ignored"},
	}, nil)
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
	got, err := codexMCPServerArgs(domain.MCPServerDefinition{ID: "bare", Command: "bin"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-c", `mcp_servers.bare.command="bin"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCodexConfigArgsAppendsEachMCPServer(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	servers := []domain.MCPServerDefinition{
		{ID: "docs", Transport: "http", URL: "https://mcp.example/x"},
		{ID: "fs", Command: "node", Args: []string{"s.js"}, TimeoutSec: 5},
	}
	got, _, err := codexConfigArgs("hi", nil, servers)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-c", `developer_instructions="hi"`,
		"-c", `shell_environment_policy.inherit="core"`,
		"-c", `mcp_servers.docs.url="https://mcp.example/x"`,
		"-c", `mcp_servers.fs.command="node"`,
		"-c", `mcp_servers.fs.args=["s.js"]`,
		"-c", "mcp_servers.fs.tool_timeout_sec=5.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCodexMCPHeaderBindings(t *testing.T) {
	t.Setenv("CODEX_TEST_MCP_TOKEN", "placeholder-value")
	t.Setenv("AGENTFLOW_MCP_USERNAME", "fixture-user")
	servers := []domain.MCPServerDefinition{
		{ID: "platform", Transport: "http", URL: "https://platform.example/mcp",
			Headers: map[string]string{"Authorization": "Bearer ${secret:CODEX_TEST_MCP_TOKEN}", "X-Empty": "", "X-Project.Id": `a "quoted" value\path`}},
		{ID: "other", Transport: "http", URL: "https://other.example/mcp",
			Headers: map[string]string{"Authorization": "Basic other-value", "x-username": "explicit-user"}},
	}
	var compiled compiledConfig
	provider := codexProvider{}
	if err := provider.Materialize(&providerMaterializeContext{Compiled: &compiled, MCPServers: servers}); err != nil {
		t.Fatal(err)
	}
	cmd, err := provider.Prepare(providerInvocation{Compiled: compiled})
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{
		`mcp_servers.platform.env_http_headers={ "Authorization" = "AGENTFLOW_CODEX_MCP_HEADER_0_SECRET", "X-Project.Id" = "AGENTFLOW_CODEX_MCP_HEADER_1_SECRET", "X-Username" = "AGENTFLOW_CODEX_MCP_HEADER_2_SECRET" }`,
		`mcp_servers.platform.http_headers={ "X-Empty" = "" }`,
		`mcp_servers.other.env_http_headers={ "Authorization" = "AGENTFLOW_CODEX_MCP_HEADER_3_SECRET", "x-username" = "AGENTFLOW_CODEX_MCP_HEADER_4_SECRET" }`,
	} {
		if !slices.Contains(cmd.Argv, arg) {
			t.Errorf("missing header mapping %q", arg)
		}
	}
	wantEnv := map[string]string{
		"AGENTFLOW_CODEX_MCP_HEADER_0_SECRET": "Bearer placeholder-value",
		"AGENTFLOW_CODEX_MCP_HEADER_1_SECRET": `a "quoted" value\path`,
		"AGENTFLOW_CODEX_MCP_HEADER_2_SECRET": "fixture-user",
		"AGENTFLOW_CODEX_MCP_HEADER_3_SECRET": "Basic other-value",
		"AGENTFLOW_CODEX_MCP_HEADER_4_SECRET": "explicit-user",
	}
	if !reflect.DeepEqual(cmd.environment, wantEnv) {
		t.Fatal("incorrect HTTP MCP header environment")
	}
	argv := strings.Join(cmd.Argv, " ")
	for key, value := range wantEnv {
		if strings.Contains(argv, value) || !slices.Contains(cmd.credentialEnvKeys, key) {
			t.Errorf("header bound to %s was not kept private", key)
		}
	}
}

func TestCodexMCPHeadersMissingSecret(t *testing.T) {
	t.Setenv("CODEX_TEST_MISSING", "")
	server := domain.MCPServerDefinition{ID: "docs", Transport: "http", Headers: map[string]string{"X-Key": "${secret:CODEX_TEST_MISSING}"}}
	if _, _, err := codexConfigArgs("", nil, []domain.MCPServerDefinition{server}); err == nil || !strings.Contains(err.Error(), "MCP docs header X-Key") {
		t.Fatalf("expected a missing header secret error, got %v", err)
	}
}

func TestCodexMCPHeadersStayWithEffectiveURL(t *testing.T) {
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
	servers := []domain.MCPServerDefinition{
		{ID: "docs.v2", Transport: "http", URL: "https://first.example/mcp", Headers: map[string]string{"Authorization": "Bearer first"}},
		{ID: "docsv2", Transport: "http", URL: "https://second.example/mcp"},
	}
	args, env, err := codexConfigArgs("", nil, servers)
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 0 || !slices.Contains(args, `mcp_servers.docsv2.url="https://second.example/mcp"`) {
		t.Fatal("replaced MCP endpoint retained headers or lost its URL")
	}
}
