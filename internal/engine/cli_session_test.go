package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestLostDSHSession(t *testing.T) {
	const missing = `dsh: session "session-123" does not exist; omit --session-id to start a new Session`
	exit := errors.New("exit status 1")
	timeout := fmt.Errorf("%w after 30s (%s)", runtime.ErrAgentTimeout, runtime.AgentTimeoutEnv)
	for _, tc := range []struct {
		name, output string
		err          error
		want         bool
	}{
		{"stderr after banner", "startup\n" + missing + "\n", exit, true},
		{"runner error", "", errors.New("runner: " + missing), true},
		{"successful explanation", missing, nil, false},
		{"unrelated lines", "opened session \"session-123\"\nfile does not exist", exit, false},
		{"help text", "omit --session-id to start a new Session", exit, false},
		{"cancelled", missing, context.Canceled, false},
		{"deadline", missing, context.DeadlineExceeded, false},
		{"unconfirmed exit", missing, runtime.ErrAgentExitUnconfirmed, false},
		{"local hard timeout", "No conversation found", fmt.Errorf("executor: %w", runtime.ErrAgentTimeout), false},
		{"runner hard timeout", missing, runnerNodeError(nil, timeout.Error()+" (exit 1)"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lostCLISession(tc.output, tc.err); got != tc.want {
				t.Fatalf("lostCLISession = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestRunnerDSHSessionDiagnostic(t *testing.T) {
	const missing = `dsh: session "session-123" does not exist; omit --session-id to start a new Session`
	for _, tc := range []struct {
		name, kind, id, event string
		want                  bool
	}{
		{"resumed dsh", "dsh", "session-123", "process.stderr", true},
		{"different session", "dsh", "session-456", "process.stderr", false},
		{"fresh attempt", "dsh", "", "process.stderr", false},
		{"model text", "dsh", "session-123", "agent.output", false},
		{"another executor", "custom", "session-123", "process.stderr", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := domain.RunnerTask{Provider: tc.kind, Invocation: &domain.RunnerInvocation{
				Executor: domain.ExecutorDefinition{Kind: tc.kind, Protocol: "stream-json"}, ResumeSessionID: tc.id,
			}}
			data, _ := json.Marshal(domain.TelemetryEvent{Name: tc.event, Message: missing})
			events := []domain.RunnerTaskEvent{{Seq: 1, Type: "observation", Data: string(data)}}
			var diagnostic string
			var forwarded int
			sink := runnerResumeSink(task.Invocation, func(domain.TelemetryEvent) { forwarded++ }, &diagnostic)
			bridgeRunnerEventsToSink(task, events, 0, sink)
			if forwarded != 1 || lostCLISession(diagnostic, runnerNodeError(nil, "exit status 1")) != tc.want {
				t.Fatalf("forwarded %d events, diagnostic %q", forwarded, diagnostic)
			}
		})
	}
}
