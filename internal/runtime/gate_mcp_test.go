package runtime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGateMCPSubmitWritesStructuredResult(t *testing.T) {
	workspace := t.TempDir()
	configRoot := filepath.Join(workspace, ".agentflow", "config", "reviewer")
	if err := os.MkdirAll(configRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	resultPath := ".agentflow/gate-results/review/attempt-1.json"
	server, err := materializeGateMCP(workspace, configRoot, ".agentflow/config/reviewer/gate-mcp", resultPath, "local")
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"submit_gate_result","arguments":{"decision":"human","reason":"ambiguous evidence"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"submit_gate_result","arguments":{"decision":"rework","reason":"blocking test failure","actionRequired":"fix the failed case","findings":[{"title":"case failed","evidence":"go test ./..."}]}}}`,
	}, "\n") + "\n"
	cmd := exec.Command(server.Command, server.Args...)
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(), "AGENTFLOW_GATE_RESULT_PATH="+resultPath)
	cmd.Stdin = strings.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gate MCP: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "submit_gate_result") || !strings.Contains(string(output), "actionRequired is required") || !strings.Contains(string(output), "Gate result submitted") {
		t.Fatalf("unexpected MCP output: %s", output)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(resultPath)))
	if err != nil {
		t.Fatal(err)
	}
	var result domain.GateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Decision != "rework" || result.Reason != "blocking test failure" || len(result.Findings) != 1 {
		t.Fatalf("result=%+v", result)
	}
}

func TestMaterializeInvocationInjectsGateMCP(t *testing.T) {
	workspace := t.TempDir()
	compiled, err := materializeInvocation(
		workspace,
		"invoke-gate",
		domain.ExecutorDefinition{Kind: "codebuddy"},
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		InvocationOptions{GateResultPath: ".agentflow/gate-results/review/attempt-1.json"},
	)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(compiled.AgentRoot), "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"agentflow-gate", "gate-mcp", "AGENTFLOW_GATE_RESULT_PATH", "attempt-1.json"} {
		if !strings.Contains(text, want) {
			t.Fatalf("mcp config missing %q:\n%s", want, text)
		}
	}
	var config struct {
		MCPServers map[string]map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if args, ok := config.MCPServers[gateMCPServerID]["args"]; ok {
		t.Fatalf("gate MCP has no command-line arguments, got args %s", args)
	}
	if info, err := os.Stat(filepath.Join(workspace, ".agentflow", "config", "reviewer", "gate-mcp")); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatal(err)
	}
}

func TestMaterializeCursorGateMCPHintMatchesItsConfig(t *testing.T) {
	workspace := t.TempDir()
	options := InvocationOptions{GateResultPath: ".agentflow/gate-results/review/attempt-1.json"}
	agent := domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"}
	compiled, err := materializeInvocation(workspace, "invoke-cursor", domain.ExecutorDefinition{Kind: AgentCLICursor}, agent, domain.AgentAssetBundle{}, options)
	if err != nil {
		t.Fatal(err)
	}
	home := WorkspaceAgentCLIHome(workspace, AgentCLIPrivateHomeKey(AgentCLICursor, agent.ID)).Path()
	raw, err := os.ReadFile(filepath.Join(home, ".cursor", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), gateMCPServerID) || !strings.Contains(string(raw), "attempt-1.json") {
		t.Fatalf("cursor mcp.json misses the gate server:\n%s", raw)
	}
	system := compiled.SystemPrompt
	if strings.Contains(system, "已写入 `--mcp-config") {
		t.Fatalf("cursor-agent has no --mcp-config; the hint must not claim it:\n%s", system)
	}
	for _, want := range []string{"$HOME/.cursor/mcp.json", "agentflow-gate-submit_gate_result", "不要根据进程命令行有没有 `--mcp-config`"} {
		if !strings.Contains(system, want) {
			t.Fatalf("cursor system prompt missing %q:\n%s", want, system)
		}
	}

	claudeWorkspace := t.TempDir()
	if _, err := materializeInvocation(claudeWorkspace, "invoke-claude", domain.ExecutorDefinition{Kind: "claude-code"}, agent, domain.AgentAssetBundle{}, options); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(claudeWorkspace, ".agentflow", "config", agent.ID, "agent-system.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "已写入 `--mcp-config .agentflow/config/<agent>/mcp.json`") {
		t.Fatalf("claude-code loads MCP through --mcp-config; the hint must say so:\n%s", raw)
	}
}

func TestMockGateDecisionSupportsAttemptSequence(t *testing.T) {
	agent := domain.AgentDefinition{Prompt: "demo [[mock:gate=rework,pass]]"}
	if got := mockGateDecision(agent, ".agentflow/gate-results/review/attempt-1.json"); got != "rework" {
		t.Fatalf("attempt 1 decision=%q", got)
	}
	if got := mockGateDecision(agent, ".agentflow/gate-results/review/attempt-2.json"); got != "pass" {
		t.Fatalf("attempt 2 decision=%q", got)
	}
	if got := mockGateDecision(agent, ".agentflow/gate-results/review/attempt-3.json"); got != "pass" {
		t.Fatalf("later attempt should retain final decision, got %q", got)
	}
}

func TestMockGateResultSupportsRealisticDetails(t *testing.T) {
	agent := domain.AgentDefinition{Prompt: strings.Join([]string{
		"[[mock:gate=human]]",
		"[[mock:reason=自动化证据无法覆盖业务例外]]",
		"[[mock:action=请产品负责人确认是否接受该例外]]",
		"[[mock:summary=核心路径通过，例外策略待确认]]",
		"[[mock:finding=warning|退款策略存在歧义|需求文档未定义超过 30 天退款的处理方式]]",
	}, "\n")}
	result := mockGateResult(agent, ".agentflow/gate-results/review/attempt-1.json")
	if result.Decision != "human" || result.ActionRequired != "请产品负责人确认是否接受该例外" || len(result.Findings) != 1 {
		t.Fatalf("result=%+v", result)
	}
	if result.Findings[0].Severity != "warning" || !strings.Contains(result.Findings[0].Evidence, "30 天") {
		t.Fatalf("finding=%+v", result.Findings[0])
	}
}

func TestMaterializeGateMCPSelectsLinuxForDocker(t *testing.T) {
	dir := t.TempDir()
	pattern := filepath.Join(dir, "agentflow-gate-mcp-{os}-{arch}")
	host := expandPlatformPath(pattern, goruntime.GOOS, goruntime.GOARCH)
	linux := expandPlatformPath(pattern, "linux", goruntime.GOARCH)
	if err := os.WriteFile(host, []byte("host"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linux, []byte("linux"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_GATE_MCP_BINARY", pattern)
	configRoot := filepath.Join(dir, "config")
	if err := os.MkdirAll(configRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := materializeGateMCP(dir, configRoot, ".agentflow/config/reviewer/gate-mcp", "result.json", "docker"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(configRoot, "gate-mcp"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "linux" {
		t.Fatalf("docker gate helper = %q, want linux artifact", raw)
	}
}

// Only Go sources outside dependency and hidden trees can make the cached gate
// MCP binary stale.
func TestGateMCPFreshnessIgnoresDependencyAndHiddenTrees(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "gate-mcp")
	old := time.Now().Add(-time.Hour)
	write := func(rel string, at time.Time) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", old)
	write("cmd/agentflow-gate-mcp/main.go", old)
	if err := os.WriteFile(cache, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	write("chatbot/node_modules/pkg/x.go", now.Add(time.Minute))
	write(".local/scratch/x.go", now.Add(time.Minute))
	if !buildArtifactFresh(cache, root) {
		t.Fatal("dependency or hidden trees made the binary stale")
	}
	write("internal/x/x.go", now.Add(time.Minute))
	if buildArtifactFresh(cache, root) {
		t.Fatal("a newer Go source did not make the binary stale")
	}
}
