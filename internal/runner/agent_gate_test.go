package runner

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
			stop := func() bool { return false } // The process has also exited.
			switch first {
			case "timeout":
				reason := <-gate
				c.requestStop(b, &reason, false, stop)
			case "drain":
				c.requestStop(b, nil, false, stop)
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
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	stop := func() bool { return cancelSandboxProcess(done, cancel) }
	c = taskCompletion{gate: gate}
	c.requestStop(b, nil, true, stop)
	if ctx.Err() != nil || c.reclaimed || c.gate != nil {
		t.Fatal("drain reclaimed an interrupted task")
	}
	c = taskCompletion{gate: gate}
	c.requestStop(b, nil, false, stop)
	if ctx.Err() != context.Canceled || !c.reclaimed || c.processError(b, ctx.Err(), false) != nil {
		t.Fatal("normal protocol drain was reported as failure")
	}
}

func TestTaskCompletionKeepsPublishedFailure(t *testing.T) {
	for _, driver := range []string{"host", "sandbox"} {
		for _, first := range []string{"gate", "drain", "drain-with-gate", "exit"} {
			t.Run(driver+"/"+first, func(t *testing.T) {
				b := newEventBatcher(domain.RunnerTask{}, nil)
				gate := make(chan flowruntime.AgentStop, 1)
				if first != "drain" {
					gate <- flowruntime.AgentStop{}
				}
				done := make(chan struct{})
				close(done)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				stop := func() bool { return cancelSandboxProcess(done, cancel) }
				if driver == "host" {
					stop = func() bool { return terminateProcessGroup(&exec.Cmd{}, done) }
				}
				c := taskCompletion{gate: gate}
				switch first {
				case "gate":
					reason := <-gate
					c.requestStop(b, &reason, false, stop)
				case "drain", "drain-with-gate":
					c.requestStop(b, nil, false, stop)
				}
				failure := errors.New("unexpected process exit")
				if err := c.processError(b, failure, false); !errors.Is(err, failure) || c.reclaimed || ctx.Err() != nil {
					t.Fatalf("published failure lost: err=%v reclaimed=%v context=%v", err, c.reclaimed, ctx.Err())
				}
			})
		}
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
