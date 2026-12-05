package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestEngineSettlesHungAgentAfterSubmitGateResult(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "150ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	dir := t.TempDir()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(binDir, "opencode")
	script := `#!/bin/sh
set -eu
mkdir -p .agentflow/gate-results/review
cat > .agentflow/gate-results/review/attempt-1.json <<'EOF'
{"decision":"pass","reason":"review completed and submitted via gate MCP","summary":"all good","findings":[]}
EOF
printf '%s\n' '{"type":"text","sessionID":"ses_engine_hung","part":{"text":"Review report ready."}}'
printf '%s\n' '{"type":"step_finish","sessionID":"ses_engine_hung","part":{"reason":"tool-calls","tokens":{"input":20,"output":10}}}'
exec sleep 60
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := s.PutUser(domain.User{
		ID:        71,
		LoginName: "opencode-owner",
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			runtime.AgentCLIOpenCode: {APIKey: "fixture-key", BaseURL: "https://example.invalid"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID:         "hung-opencode-reviewer",
		Name:       "Reviewer",
		ExecutorID: runtime.AgentCLIOpenCode,
		Model:      "test-model",
		Prompt:     "review code and submit gate result",
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID:               "wf-hung-after-gate",
		Name:             "Hung After Gate",
		SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{
			ID:          "review",
			Name:        "Review",
			Type:        "agent",
			AgentID:     "hung-opencode-reviewer",
			ExecutorID:  runtime.AgentCLIOpenCode,
			MaxAttempts: 1,
		}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}

	e := New(s, runtime.NewManager(filepath.Join(dir, "workspaces")))
	run, err := e.StartWithExecutionContext(wf.ID, "check repo", domain.RepositoryContext{}, domain.TelemetryContext{ResponsibleUserID: 71})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "succeeded")
	current, ok := s.Run(run.ID)
	if !ok {
		t.Fatal("run not found")
	}
	nr := current.Nodes["review"]
	if nr == nil || nr.Status != "succeeded" {
		t.Fatalf("node=%+v, want succeeded", nr)
	}
	if nr.GateResult == nil || nr.GateResult.Decision != "pass" {
		t.Fatalf("gateResult=%+v, want pass", nr.GateResult)
	}
	if !strings.Contains(nr.Output, "Review report ready.") {
		t.Fatalf("node output=%q, want preserved assistant output", nr.Output)
	}
}

func TestEngineFailsTimedOutAgentWithoutAutoRetry(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "1s")

	dir := t.TempDir()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(binDir, "opencode")
	script := `#!/bin/sh
set -eu
printf '%s\n' '{"type":"text","sessionID":"ses_engine_timeout","part":{"text":"stuck without submitting"}}'
exec sleep 60
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := s.PutUser(domain.User{
		ID:        72,
		LoginName: "opencode-timeout-owner",
		AgentCLICredentials: map[string]domain.AgentCLICredential{
			runtime.AgentCLIOpenCode: {APIKey: "fixture-key", BaseURL: "https://example.invalid"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID:         "timeout-opencode-reviewer",
		Name:       "Reviewer",
		ExecutorID: runtime.AgentCLIOpenCode,
		Model:      "test-model",
		Prompt:     "review code",
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{
		ID:               "wf-agent-timeout",
		Name:             "Agent Timeout",
		SandboxProfileID: "test-native",
		Nodes: []domain.WorkflowNode{{
			ID:          "review",
			Name:        "Review",
			Type:        "agent",
			AgentID:     "timeout-opencode-reviewer",
			ExecutorID:  runtime.AgentCLIOpenCode,
			MaxAttempts: 3,
		}},
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}

	e := New(s, runtime.NewManager(filepath.Join(dir, "workspaces")))
	run, err := e.StartWithExecutionContext(wf.ID, "check repo", domain.RepositoryContext{}, domain.TelemetryContext{ResponsibleUserID: 72})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, run.ID, "failed")
	current, ok := s.Run(run.ID)
	if !ok {
		t.Fatal("run not found")
	}
	nr := current.Nodes["review"]
	if nr == nil || nr.Status != "failed" {
		t.Fatalf("node=%+v, want failed", nr)
	}
	if nr.Attempt != 1 {
		t.Fatalf("attempt=%d, want 1 (timeout must skip automatic retries)", nr.Attempt)
	}
	if !strings.Contains(nr.Error, runtime.AgentTimeoutEnv) || !runtime.IsAgentTimeout(errFromString(nr.Error)) {
		t.Fatalf("error=%q, want agent timeout message referencing %s", nr.Error, runtime.AgentTimeoutEnv)
	}
}

type plainErr string

func (e plainErr) Error() string { return string(e) }

func errFromString(s string) error { return plainErr(s) }
