package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestExecutorRunnerReclaimsHungProcessAfterSubmitGateResult(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "150ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	childPIDFile := filepath.Join(workspace, "child.pid")
	cli := filepath.Join(t.TempDir(), "fake-opencode")
	script := `#!/bin/sh
set -eu
mkdir -p "$(dirname "` + gateRel + `")"
cat > "` + gateRel + `" <<'EOF'
{"decision":"pass","reason":"all checks passed","summary":"done","findings":[]}
EOF
printf '%s\n' '{"type":"text","sessionID":"ses_hung","part":{"text":"Review finished"}}'
printf '%s\n' '{"type":"step_finish","sessionID":"ses_hung","part":{"reason":"tool-calls","tokens":{"input":10,"output":5}}}'
sleep 60 &
echo $! > "` + childPIDFile + `"
exec sleep 60
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	var events []domain.TelemetryEvent
	output, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-gate-hung",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		func(ev domain.TelemetryEvent) { events = append(events, ev) },
	)
	if ctx.Err() != nil {
		t.Fatalf("runner hung until outer context deadline: output=%q err=%v", output, err)
	}
	if err != nil {
		t.Fatalf("controlled reclamation after submit_gate_result must succeed, got err=%v output=%q", err, output)
	}
	if !strings.Contains(output, "Review finished") {
		t.Fatalf("expected assistant output to be preserved, got %q", output)
	}
	waitProcessExited(t, childPIDFile)
	hasSubmitted := false
	hasReclaimed := false
	for _, ev := range events {
		if ev.Name == AgentGateSubmittedEvent {
			hasSubmitted = true
		}
		if ev.Name == AgentGateReclaimedEvent {
			hasReclaimed = true
		}
	}
	if !hasSubmitted || !hasReclaimed {
		t.Fatalf("expected gate watchdog telemetry events, got submitted=%v reclaimed=%v", hasSubmitted, hasReclaimed)
	}
}

func TestExecutorRunnerReclaimsHungProcessWithEmptyOutputAfterSubmitGateResult(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "120ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	cli := filepath.Join(t.TempDir(), "fake-opencode-silent")
	script := `#!/bin/sh
set -eu
mkdir -p "$(dirname "` + gateRel + `")"
cat > "` + gateRel + `" <<'EOF'
{"decision":"pass","reason":"submitted without final text"}
EOF
exec sleep 60
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	_, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-gate-silent",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		nil,
	)
	if ctx.Err() != nil {
		t.Fatalf("runner hung until outer context deadline: err=%v", err)
	}
	if err != nil {
		t.Fatalf("expected nil error on controlled gate reclamation with empty output, got %v", err)
	}
}

func TestExecutorRunnerEscalatesSIGTERMToSIGKILLWhenProcessIgnoresTerm(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "100ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")
	prevStopGrace := processGroupStopGrace
	processGroupStopGrace = 150 * time.Millisecond
	t.Cleanup(func() { processGroupStopGrace = prevStopGrace })

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	childPIDFile := filepath.Join(workspace, "child.pid")
	termMarker := filepath.Join(workspace, "got-term")
	cli := filepath.Join(t.TempDir(), "fake-opencode-ignore-term")
	script := `#!/bin/sh
set -eu
trap 'touch "` + termMarker + `"' TERM
mkdir -p "$(dirname "` + gateRel + `")"
cat > "` + gateRel + `" <<'EOF'
{"decision":"pass","reason":"submitted and ignored SIGTERM"}
EOF
(trap '' TERM; exec sleep 60) &
echo $! > "` + childPIDFile + `"
while :; do sleep 1; done
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	_, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-sigkill",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		nil,
	)
	if ctx.Err() != nil {
		t.Fatalf("runner hung on SIGTERM-ignoring process: err=%v", err)
	}
	if err != nil {
		t.Fatalf("expected nil error after graceful->SIGKILL gate reclamation, got %v", err)
	}
	if _, statErr := os.Stat(termMarker); statErr != nil {
		t.Fatalf("expected SIGTERM to be delivered before SIGKILL escalation: %v", statErr)
	}
	waitProcessExited(t, childPIDFile)
}

func TestExecutorRunnerTimesOutWhenAgentNeverSubmitsGate(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "2500ms")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	childPIDFile := filepath.Join(workspace, "child.pid")
	cli := filepath.Join(t.TempDir(), "fake-opencode-hang")
	script := `#!/bin/sh
set -eu
trap 'exit 0' TERM
sleep 60 &
echo $! > "` + childPIDFile + `"
printf '%s\n' '{"type":"text","sessionID":"ses_timeout","part":{"text":"still working"}}'
while :; do sleep 0.1; done
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	var events []domain.TelemetryEvent
	_, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-timeout",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		func(ev domain.TelemetryEvent) { events = append(events, ev) },
	)
	if ctx.Err() != nil {
		t.Fatalf("runner hung until outer context deadline instead of timing out via AGENTFLOW_AGENT_TIMEOUT: err=%v", err)
	}
	if !errors.Is(err, ErrAgentTimeout) || !IsAgentTimeout(err) {
		t.Fatalf("expected ErrAgentTimeout even when CLI traps SIGTERM with exit 0, got %v", err)
	}
	if IsSandboxInterrupt(err) {
		t.Fatalf("agent timeout must not be classified as sandbox interrupt: %v", err)
	}
	if !strings.Contains(err.Error(), AgentTimeoutEnv) {
		t.Fatalf("expected timeout error to reference %s, got %v", AgentTimeoutEnv, err)
	}
	waitProcessExited(t, childPIDFile)
	hasTimeoutEvent := false
	for _, ev := range events {
		if ev.Name == AgentTimeoutEvent && ev.Level == "error" {
			hasTimeoutEvent = true
		}
	}
	if !hasTimeoutEvent {
		t.Fatalf("expected %s telemetry event", AgentTimeoutEvent)
	}
}

func TestExecutorRunnerIgnoresInvalidGateFileAndRespectsTimeoutOff(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "80ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "0")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	doneMarker := filepath.Join(workspace, "finished-cleanly")
	cli := filepath.Join(t.TempDir(), "fake-opencode-invalid-gate")
	script := `#!/bin/sh
set -eu
mkdir -p "$(dirname "` + gateRel + `")"
printf '%s' '{"decision":"invalid"' > "` + gateRel + `"
sleep 0.25
touch "` + doneMarker + `"
printf '%s\n' '{"type":"text","sessionID":"ses_ok","part":{"text":"finished"}}'
printf '%s\n' '{"type":"step_finish","sessionID":"ses_ok","part":{"reason":"stop","tokens":{"input":1,"output":1}}}'
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	output, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-invalid-gate",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		nil,
	)
	if err != nil {
		t.Fatalf("expected clean completion when gate file is invalid and timeout=0, got err=%v", err)
	}
	if _, statErr := os.Stat(doneMarker); statErr != nil {
		t.Fatalf("CLI was prematurely killed on invalid gate JSON: %v", statErr)
	}
	if output != "finished" {
		t.Fatalf("output=%q, want finished", output)
	}
}

func TestExecutorRunnerDoesNotFalseTimeoutAfterValidGateSubmitted(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "500ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "300ms")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	sb := &blockingGateSandbox{workspace: workspace, gateRel: gateRel}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
	_, err := NewExecutorRunner().Run(
		ctx,
		sb,
		"inv-gate-before-timeout",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		nil,
	)
	if err != nil {
		t.Fatalf("agent submitted valid gate before timeout and must not fail as timeout, got %v", err)
	}
}

func TestExecutorRunnerReclaimsNonCodeBuddyAfterProtocolResultDrain(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	workspace := t.TempDir()
	sb := &blockingTerminalResultSandbox{
		workspace: workspace,
		line:      `{"type":"step_finish","sessionID":"ses_drain","part":{"reason":"stop","tokens":{"input":5,"output":2}}}`,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
	_, err := NewExecutorRunner().Run(
		ctx,
		sb,
		"inv-drain-non-codebuddy",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{},
		nil,
	)
	if err != nil {
		t.Fatalf("controlled terminal drain must succeed even when output is empty for non-CodeBuddy providers, got %v", err)
	}
}

func TestExecutorRunnerReclaimsHungGateMCPStdioChild(t *testing.T) {
	t.Setenv("AGENTFLOW_BROWSER", "off")
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "150ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	workspace := t.TempDir()
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	mcpPIDFile := filepath.Join(workspace, "gate-mcp.pid")
	cli := filepath.Join(t.TempDir(), "fake-opencode-gatemcp")
	// Simulate an Agent CLI that calls the real materialized gate-mcp over
	// stdio, keeps the MCP stdio pipe open without closing it, and hangs.
	script := `#!/bin/sh
set -eu
fifo="$PWD/mcp.in"
mkfifo "$fifo"
AGENTFLOW_GATE_RESULT_PATH="` + gateRel + `" .agentflow/config/reviewer/gate-mcp < "$fifo" > "$PWD/mcp.out" &
echo $! > "` + mcpPIDFile + `"
exec 3>"$fifo"
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}' >&3
printf '%s\n' '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"submit_gate_result","arguments":{"decision":"pass","reason":"submitted via real gate-mcp"}}}' >&3
exec sleep 60
`
	if err := os.WriteFile(cli, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENCODE_BIN", cli)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ex := domain.ExecutorDefinition{Kind: AgentCLIOpenCode, Binary: cli, Protocol: "stream-json"}
	_, err := NewExecutorRunner().Run(
		ctx,
		&localSandbox{id: "test-local", workspace: workspace},
		"inv-real-gatemcp",
		ex,
		domain.AgentDefinition{ID: "reviewer", Name: "Reviewer"},
		domain.AgentAssetBundle{},
		"review changes",
		InvocationOptions{GateResultPath: gateRel},
		nil,
	)
	if ctx.Err() != nil {
		t.Fatalf("runner hung with open gate-mcp stdio child: err=%v", err)
	}
	if err != nil {
		t.Fatalf("expected controlled reclamation with real gate-mcp child, got %v", err)
	}
	res, ok := HasValidGateResult(workspace, gateRel)
	if !ok || res.Decision != "pass" {
		t.Fatalf("expected valid gate result written by gate-mcp, ok=%v res=%+v", ok, res)
	}
	waitProcessExited(t, mcpPIDFile)
}

func TestParseGateResultRouteValidation(t *testing.T) {
	if _, err := domain.ParseGateResult([]byte(`{"decision":"pass","reason":"ok","route":"fast"}`)); err != nil {
		t.Fatalf("expected route on pass decision to be valid, got %v", err)
	}
	if _, err := domain.ParseGateResult([]byte(`{"decision":"fail","reason":"bad","route":"fast"}`)); err == nil {
		t.Fatal("expected route on fail decision to be rejected")
	}
}

type blockingGateSandbox struct {
	workspace string
	gateRel   string
}

func (s *blockingGateSandbox) ID() string                  { return "blocking-gate" }
func (s *blockingGateSandbox) Workspace() string           { return s.workspace }
func (s *blockingGateSandbox) Driver() string              { return "local" }
func (s *blockingGateSandbox) Close(context.Context) error { return nil }
func (s *blockingGateSandbox) Exec(ctx context.Context, _ CommandSpec, _ EventSink) (string, error) {
	target := filepath.Join(s.workspace, filepath.FromSlash(s.gateRel))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, []byte(`{"decision":"pass","reason":"submitted before overall timeout"}`), 0o600); err != nil {
		return "", err
	}
	<-ctx.Done()
	return "", ctx.Err()
}

type blockingTerminalResultSandbox struct {
	workspace string
	line      string
}

func (s *blockingTerminalResultSandbox) ID() string                  { return "blocking-terminal" }
func (s *blockingTerminalResultSandbox) Workspace() string           { return s.workspace }
func (s *blockingTerminalResultSandbox) Driver() string              { return "local" }
func (s *blockingTerminalResultSandbox) Close(context.Context) error { return nil }
func (s *blockingTerminalResultSandbox) Exec(ctx context.Context, _ CommandSpec, sink EventSink) (string, error) {
	sink(domain.TelemetryEvent{Name: "process.stdout", Message: s.line})
	<-ctx.Done()
	return "", ctx.Err()
}

func waitProcessExited(t *testing.T, pidFile string) {
	t.Helper()
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read child pid: %v", err)
	}
	var pid int
	for _, ch := range strings.TrimSpace(string(raw)) {
		if ch >= '0' && ch <= '9' {
			pid = pid*10 + int(ch-'0')
		}
	}
	if pid <= 0 {
		t.Fatalf("invalid child pid %q", string(raw))
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("child process %d survived process group termination", pid)
}
