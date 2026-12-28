package runner

import (
	"context"
	"errors"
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

func TestRunnerGateStopHostAndDocker(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}, client: NewClient(server.URL)}
	const gate = "gate.json"
	t.Setenv("AGENTFLOW_GATE_SUBMIT_GRACE", "100ms")
	t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "0")
	task := domain.RunnerTask{ID: "submitted", Invocation: &domain.RunnerInvocation{GateResultPath: gate, Executor: domain.ExecutorDefinition{Kind: flowruntime.AgentCLIOpenCode, Protocol: "stream-json"}}}
	t.Run("host", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		result := d.executeHostCommand(ctx, task, flowruntime.CommandSpec{Argv: []string{"sh", "-c", `
printf '%s\n' '{"type":"text","sessionID":"one","part":{"text":"review finished"}}'
printf '%s' '{"decision":"pass","reason":"verified"}' > gate.json
exec sleep 30
`}})
		if ctx.Err() != nil || result.status != domain.RunnerTaskSuccess || !strings.Contains(result.result, "review finished") {
			t.Fatalf("hung CLI: %+v", result)
		}
	})
	t.Run("unconfirmed Docker exit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		docker := task
		docker.ID = "submitted-docker"
		docker.Sandbox = domain.RunnerSandbox(domain.SandboxProfile{Driver: domain.SandboxDriverDocker})
		sb := &cvRBlockingRunnerSandbox{workspace: t.TempDir(), started: make(chan struct{})}
		wrote := make(chan error, 1)
		go func() {
			select {
			case <-sb.started:
				wrote <- os.WriteFile(filepath.Join(sb.workspace, gate), []byte(`{"decision":"pass","reason":"verified"}`), 0600)
			case <-ctx.Done():
				wrote <- ctx.Err()
			}
		}()
		result := d.executeSandboxProcess(ctx, docker, sb, flowruntime.CommandSpec{Argv: []string{"test"}})
		if err := <-wrote; err != nil {
			t.Fatal(err)
		}
		if ctx.Err() != nil || result.status != domain.RunnerTaskFailed || result.dockerExit != domain.RunnerDockerExitUnconfirmed {
			t.Fatalf("an unverified stop must not settle as success: %+v", result)
		}
	})
	t.Run("explicit timeout", func(t *testing.T) {
		t.Setenv("AGENTFLOW_AGENT_TIMEOUT", "200ms")
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		timed := task
		timed.ID = "timeout"
		result := d.executeHostCommand(ctx, timed, flowruntime.CommandSpec{Argv: []string{"sh", "-c", "trap 'exit 0' TERM; while true; do sleep 1; done"}})
		if ctx.Err() != nil || result.status != domain.RunnerTaskFailed || !flowruntime.IsAgentTimeout(errors.New(result.errMsg)) {
			t.Fatalf("timeout was lost: %+v", result)
		}
	})
}
