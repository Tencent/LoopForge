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

func TestTaskCompletionHonorsPendingTimeout(t *testing.T) {
	for _, first := range []string{"timeout", "drain", "exit"} {
		t.Run(first, func(t *testing.T) {
			gate := make(chan flowruntime.AgentStop, 1)
			gate <- flowruntime.AgentStop{Err: flowruntime.ErrAgentTimeout}
			b := newEventBatcher(domain.RunnerTask{}, nil)
			c := taskCompletion{gate: gate, drain: make(chan struct{})}
			switch first {
			case "timeout":
				reason := <-gate
				c.requestStop(b, &reason, false)
			case "drain":
				c.requestStop(b, nil, false)
			}
			if err := c.processError(b, nil, false); !errors.Is(err, flowruntime.ErrAgentTimeout) {
				t.Fatalf("lost timeout when %s was selected first: %v", first, err)
			}
			if c.reclaimed || c.gate != nil || c.drain != nil || len(b.buf) != 1 || !strings.Contains(b.buf[0].Data, flowruntime.AgentTimeoutEvent) {
				t.Fatalf("expected a single timeout report, got %+v", b.buf)
			}
		})
	}
}

func TestTaskCompletionKeepsNaturalFailureAndCancellation(t *testing.T) {
	b := newEventBatcher(domain.RunnerTask{}, nil)
	gate := make(chan flowruntime.AgentStop, 1)
	gate <- flowruntime.AgentStop{}
	c := taskCompletion{gate: gate}
	failure := errors.New("unexpected process exit")
	if err := c.processError(b, failure, false); !errors.Is(err, failure) {
		t.Fatalf("natural failure masked by a concurrent gate: %v", err)
	}
	c = taskCompletion{gate: gate}
	if c.requestStop(b, nil, true) || c.reclaimed || c.gate != nil {
		t.Fatal("drain reclaimed an interrupted task")
	}
	c = taskCompletion{gate: gate}
	if !c.requestStop(b, nil, false) || !c.reclaimed || c.processError(b, context.Canceled, false) != nil {
		t.Fatal("normal protocol drain was reported as failure")
	}
}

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
