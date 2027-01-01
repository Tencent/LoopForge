package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

func sopDockerSandbox(t *testing.T, script string) *dockerSandbox {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return &dockerSandbox{started: true, name: "box", workspace: t.TempDir(), builtImage: "test-image",
		dockerfile: domain.DockerfileDefinition{Content: IsolatedDockerfile}}
}

func TestSOPDockerIsolatedGateStallRequiresRemoval(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "100ms")
	sb := sopDockerSandbox(t, `
case "$1" in
  image) exit 0 ;;
  run) exec /bin/sleep 30 ;;
  rm)
    [ "$2 $3" = "-f -v" ] || exit 2
    case "$4" in *gate-*) ;; *) exit 2 ;; esac
    [ -z "$RM_ERROR" ] && exit 0
    echo "$RM_ERROR" >&2
    exit 1 ;;
  *) exit 2 ;;
esac`)
	for _, tc := range []struct {
		name, removeError string
		unconfirmed       bool
	}{
		{"removed", "", false},
		{"auto-removed", "Error response from daemon: No such container: gate", false},
		{"daemon unreachable", "Cannot connect to the Docker daemon", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RM_ERROR", tc.removeError)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := CommandSpec{Argv: []string{"true"}, Provider: "verification", NetworkIsolated: true, OwnProcessGroup: true}
			_, err := ExecSOPCommand(ctx, sb, cmd, nil)
			if ctx.Err() != nil || err == nil || IsSandboxInterrupt(err) || errors.Is(err, ErrAgentExitUnconfirmed) != tc.unconfirmed ||
				!tc.unconfirmed && !strings.Contains(err.Error(), "stall timeout") {
				t.Fatalf("isolated gate: %v, parent: %v", err, ctx.Err())
			}
		})
	}
}

func TestSOPDockerSupervisorContainerTeardown(t *testing.T) {
	t.Setenv("AGENTFLOW_SOP_NODE_STALL_TIMEOUT", "0")
	sb := sopDockerSandbox(t, `
case "$*" in
  *"native CLI supervisor did not stop"*) echo "$STOP_ERROR" >&2; exit 1 ;;
  *"prctl(36,"*) echo "$EXEC_OUTPUT" >&2; exit "$EXEC_STATUS" ;;
  *) exit 2 ;;
esac`)
	const gone = "Error response from daemon: No such container: box"
	const stopped = "Error response from daemon: Container box is not running"
	const missing = "Error response from daemon: container not found"
	for _, tc := range []struct {
		name, provider, output, status, stopError string
		interrupt, unconfirmed                    bool
	}{
		{"script removed", "script", gone, "1", gone, true, false},
		{"gate stopped", "verification", stopped, "1", stopped, true, false},
		{"gate missing", "verification", missing, "1", missing, true, false},
		{"completed before teardown", "script", "", "0", gone, false, false},
		{"prior log", "verification", "prior RPC: context canceled", "1", stopped, false, false},
		{"missing exec only", "script", gone, "1", "Error response from daemon: No such exec instance: abc", false, true},
		{"supervisor failed", "verification", stopped, "1", "native CLI supervisor did not stop", false, true},
		{"daemon unavailable", "script", gone, "1", "Cannot connect to the Docker daemon", false, true},
		{"daemon stopped", "script", gone, "1", "Error response from daemon: Docker daemon is not running", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb.started = true
			t.Setenv("EXEC_OUTPUT", tc.output)
			t.Setenv("EXEC_STATUS", tc.status)
			t.Setenv("STOP_ERROR", tc.stopError)
			cmd := CommandSpec{Argv: []string{"true"}, Provider: tc.provider, OwnProcessGroup: true}
			_, err := ExecSOPCommand(t.Context(), sb, cmd, nil)
			if (err == nil) != (tc.status == "0") || IsSandboxInterrupt(err) != tc.interrupt ||
				errors.Is(err, ErrAgentExitUnconfirmed) != tc.unconfirmed {
				t.Fatalf("execution after container teardown: %v", err)
			}
			if !tc.unconfirmed && sb.started {
				t.Fatal("removed container still cached as running")
			}
		})
	}
}
