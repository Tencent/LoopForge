package runtime

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

type inactivitySandbox struct {
	capturingSandbox
	run func(context.Context, CommandSpec, EventSink) error
}

func (s *inactivitySandbox) Exec(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	return "", s.run(ctx, command, sink)
}

func TestSOPPartialOutputAndProcessBoundaries(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "1s")
	synctest.Test(t, func(t *testing.T) {
		sb := &inactivitySandbox{capturingSandbox: capturingSandbox{workspace: t.TempDir()}}
		sb.run = func(ctx context.Context, cmd CommandSpec, sink EventSink) error {
			// A sandbox slot can take longer to acquire than the process limit.
			time.Sleep(2 * time.Second)
			sink(domain.TelemetryEvent{Name: "process.started"})
			for _, stream := range []string{"process.stdout", "process.stderr"} {
				for range 5 {
					time.Sleep(400 * time.Millisecond)
					cmd.observeOutput(stream, []byte("."))
				}
			}
			sink(domain.TelemetryEvent{Name: "process.finished"})
			time.Sleep(2 * time.Second)
			return ctx.Err()
		}
		n := 0
		cmd := CommandSpec{observeOutput: func(_ string, _ []byte) { n++ }}
		if _, err := ExecSOPCommand(t.Context(), sb, cmd, nil); err != nil || n != 10 {
			t.Fatalf("lost raw progress: %v, writes=%d", err, n)
		}
	})
}

func TestSOPInactivityKeepsDockerExitConfirmation(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "1s")
	synctest.Test(t, func(t *testing.T) {
		for _, exit := range []string{"", domain.RunnerDockerExitUnconfirmed, domain.RunnerDockerExitConfirmed} {
			sb := &inactivitySandbox{capturingSandbox: capturingSandbox{driver: domain.SandboxDriverDocker}}
			sb.run = func(ctx context.Context, cmd CommandSpec, sink EventSink) error {
				sink(domain.TelemetryEvent{Name: "process.started"})
				<-ctx.Done()
				*cmd.runnerDockerExit = exit
				return ctx.Err()
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			_, err := ExecSOPCommand(ctx, sb, CommandSpec{OwnProcessGroup: true}, nil)
			if ctx.Err() != nil {
				t.Fatal("silence timeout did not fire")
			}
			cancel()
			if exit != domain.RunnerDockerExitConfirmed {
				if !errors.Is(err, ErrAgentExitUnconfirmed) {
					t.Fatalf("unconfirmed Docker exit: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "stall timeout") {
				t.Fatalf("confirmed Docker exit: %v", err)
			}
		}
	})
}

func TestSOPDisabledStallKeepsDockerExitConfirmation(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "0")
	// A minimal image without a supervisor leaves the exit marker empty.
	for _, exit := range []string{"", domain.RunnerDockerExitUnconfirmed, domain.RunnerDockerExitConfirmed} {
		ctx, cancel := context.WithCancel(t.Context())
		sb := &inactivitySandbox{capturingSandbox: capturingSandbox{driver: domain.SandboxDriverDocker}}
		sb.run = func(execCtx context.Context, cmd CommandSpec, sink EventSink) error {
			if !cmd.OwnProcessGroup || cmd.runnerDockerExit == nil {
				t.Fatal("missing Docker process supervision with stall timeout disabled")
			}
			*cmd.runnerDockerExit = exit
			cancel()
			return execCtx.Err()
		}
		_, err := ExecSOPCommand(ctx, sb, CommandSpec{OwnProcessGroup: true}, nil)
		cancel()
		want := ErrAgentExitUnconfirmed
		if exit == domain.RunnerDockerExitConfirmed {
			want = context.Canceled
		}
		if !errors.Is(err, want) {
			t.Fatalf("Docker exit %q: got %v, want %v", exit, err, want)
		}
	}
}
