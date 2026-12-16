package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	flowruntime "agentflow/internal/runtime"
)

func TestExecuteHostCommandReclaimsHungAgentAfterSubmitGateResult(t *testing.T) {
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "150ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
	gateRel := ".agentflow/gate-results/review/attempt-1.json"
	executor := domain.ExecutorDefinition{Kind: flowruntime.AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
	task := domain.RunnerTask{
		ID: "host-gate-reclaim",
		Invocation: &domain.RunnerInvocation{
			Executor:       executor,
			GateResultPath: gateRel,
		},
	}
	command := flowruntime.CommandSpec{
		Argv: []string{"sh", "-c", `
set -eu
mkdir -p "$(dirname "` + gateRel + `")"
cat > "` + gateRel + `" <<'EOF'
{"decision":"pass","reason":"submitted on runner"}
EOF
printf '%s\n' '{"type":"text","sessionID":"ses_runner","part":{"text":"runner review done"}}'
exec sleep 60
`},
	}
	result := d.executeHostCommand(ctx, task, command)
	if ctx.Err() != nil {
		t.Fatalf("runner host command hung until outer deadline: %+v", result)
	}
	if result.status != domain.RunnerTaskSuccess {
		t.Fatalf("expected RunnerTaskSuccess after gate reclamation, got %+v", result)
	}
	if !strings.Contains(result.result, "runner review done") {
		t.Fatalf("expected visible output to be preserved, got %+v", result)
	}
}

func TestExecuteHostCommandTimesOutWhenAgentHangs(t *testing.T) {
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "200ms")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
	executor := domain.ExecutorDefinition{Kind: flowruntime.AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"}
	task := domain.RunnerTask{
		ID: "host-agent-timeout",
		Invocation: &domain.RunnerInvocation{
			Executor:       executor,
			GateResultPath: ".agentflow/gate-results/review/attempt-1.json",
		},
	}
	command := flowruntime.CommandSpec{
		Argv: []string{"sh", "-c", `trap 'exit 0' TERM; printf '%s\n' '{"type":"text","sessionID":"ses_runner_to","part":{"text":"hanging"}}'; while :; do sleep 0.1; done`},
	}
	result := d.executeHostCommand(ctx, task, command)
	if ctx.Err() != nil {
		t.Fatalf("runner host command hung until outer deadline: %+v", result)
	}
	if result.status != domain.RunnerTaskFailed {
		t.Fatalf("expected RunnerTaskFailed on agent timeout, got %+v", result)
	}
	if !strings.Contains(result.errMsg, flowruntime.AgentTimeoutEnv) || !flowruntime.IsAgentTimeout(runnerErrText(result.errMsg)) {
		t.Fatalf("expected timeout error referencing %s, got %+v", flowruntime.AgentTimeoutEnv, result)
	}
}

func TestExecuteSandboxProcessReclaimsHungAgentAndTimesOut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	t.Run("reclaims after submit_gate_result", func(t *testing.T) {
		t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "120ms")
		t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "30s")

		workspace := t.TempDir()
		gateRel := ".agentflow/gate-results/review/attempt-1.json"
		sb := &gateWritingBlockingSandbox{workspace: workspace, gateRel: gateRel}
		d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
		task := domain.RunnerTask{
			ID: "sandbox-gate-reclaim",
			Invocation: &domain.RunnerInvocation{
				Executor:       domain.ExecutorDefinition{Kind: flowruntime.AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"},
				GateResultPath: gateRel,
			},
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		result := d.executeSandboxProcess(ctx, task, sb, flowruntime.CommandSpec{Argv: []string{"opencode"}})
		if result.status != domain.RunnerTaskSuccess {
			t.Fatalf("expected RunnerTaskSuccess after gate reclamation, got %+v", result)
		}
	})

	t.Run("times out without submit_gate_result", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "150ms")

		workspace := t.TempDir()
		sb := &cvRBlockingRunnerSandbox{workspace: workspace, started: make(chan struct{})}
		d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
		task := domain.RunnerTask{
			ID: "sandbox-agent-timeout",
			Invocation: &domain.RunnerInvocation{
				Executor:       domain.ExecutorDefinition{Kind: flowruntime.AgentCLIOpenCode, Binary: "opencode", Protocol: "stream-json"},
				GateResultPath: ".agentflow/gate-results/review/attempt-1.json",
			},
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		result := d.executeSandboxProcess(ctx, task, sb, flowruntime.CommandSpec{Argv: []string{"opencode"}})
		if result.status != domain.RunnerTaskFailed || !flowruntime.IsAgentTimeout(runnerErrText(result.errMsg)) {
			t.Fatalf("expected RunnerTaskFailed with agent timeout, got %+v", result)
		}
	})
}

type gateWritingBlockingSandbox struct {
	workspace string
	gateRel   string
}

func (s *gateWritingBlockingSandbox) ID() string                  { return "gate-blocking" }
func (s *gateWritingBlockingSandbox) Workspace() string           { return s.workspace }
func (s *gateWritingBlockingSandbox) Close(context.Context) error { return nil }
func (s *gateWritingBlockingSandbox) Exec(ctx context.Context, _ flowruntime.CommandSpec, sink flowruntime.EventSink) (string, error) {
	target := filepath.Join(s.workspace, filepath.FromSlash(s.gateRel))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(target, []byte(`{"decision":"pass","reason":"sandbox gate ok"}`), 0o600); err != nil {
		return "", err
	}
	sink(domain.TelemetryEvent{Name: "process.stdout", Message: `{"type":"text","sessionID":"ses_sb","part":{"text":"sandbox ok"}}`})
	<-ctx.Done()
	return "", ctx.Err()
}

type runnerErrText string

func (e runnerErrText) Error() string { return string(e) }
