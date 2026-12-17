package engine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	stdruntime "runtime"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// Docker availability is cached on first use by runtime. Isolate these tests
// from earlier tests that may have already probed a host without Docker.
func sandboxControlSubprocess(t *testing.T) bool {
	t.Helper()
	if os.Getenv("LOOPFORGE_SANDBOX_CONTROL_TEST") == t.Name() {
		return false
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^"+regexp.QuoteMeta(t.Name())+"$", "-test.v")
	cmd.Env = append(os.Environ(), "LOOPFORGE_SANDBOX_CONTROL_TEST="+t.Name())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sandbox control subprocess: %v\n%s", err, output)
	}
	return true
}

// Exercise Manager's real discard path against a Docker CLI test double. A
// container marker must exist first and docker rm must actually remove it.
// No daemon query can silently turn an unavailable Docker into a passing test.
func sandboxControlDocker(t *testing.T) (container, calls string) {
	t.Helper()
	if stdruntime.GOOS == "windows" {
		t.Skip("fake Docker CLI requires a POSIX shell")
	}
	bin := t.TempDir()
	t.Setenv("SANDBOX_CONTROL_DOCKER", bin)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `#!/bin/sh
case "$1" in
  rm)
    printf 'remove\n' >> "$SANDBOX_CONTROL_DOCKER/calls"
    rm -f -- "$SANDBOX_CONTROL_DOCKER/$3"
    ;;
  rmi) ;;
  *) echo "unexpected Docker command: $*" >&2; exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	container = filepath.Join(bin, "agentflow-control")
	calls = filepath.Join(bin, "calls")
	if err := os.WriteFile(container, []byte("installed packages and caches"), 0o600); err != nil {
		t.Fatal(err)
	}
	return container, calls
}

func recordSandboxControl(t *testing.T, calls, event string) {
	t.Helper()
	f, err := os.OpenFile(calls, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString(event + "\n")
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("record %s: write=%v close=%v", event, writeErr, closeErr)
	}
}

type controlSandbox struct {
	runtime.Sandbox
	workspace string
	close     func()
}

func (s *controlSandbox) ID() string        { return "control" }
func (s *controlSandbox) Workspace() string { return s.workspace }
func (s *controlSandbox) Close(context.Context) error {
	s.close()
	return nil
}

func putSandboxControlRun(t *testing.T, e *Engine, expired bool) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	run := domain.Run{
		ID: "control", WorkflowID: "wf", Status: "running",
		OwnerInstanceID: e.instanceID, Generation: 1, LeaseUntil: now.Add(time.Minute),
		CreatedAt: now, UpdatedAt: now,
		WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf", Nodes: []domain.WorkflowNode{{ID: "work", Type: "command", Command: "true"}}},
		Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: "running"}},
	}
	if expired {
		run.OwnerInstanceID, run.LeaseUntil = "dead-worker", now.Add(-time.Minute)
	}
	if err := e.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	return run
}

func holdSandboxControlExecution(t *testing.T, e *Engine, runID, calls string) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e.running[runID] = func() { recordSandboxControl(t, calls, "interrupt"); cancel() }
	t.Cleanup(func() { cancel(); e.clearRunning(runID) })
	return ctx
}

func requireSandboxContainer(t *testing.T, path string, present bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if present {
		if err != nil || string(data) != "installed packages and caches" {
			t.Fatalf("container writable layer was lost: data=%q err=%v", data, err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatalf("stale container survived: err=%v", err)
	}
}

func TestCancelDiscardsOldSandbox(t *testing.T) {
	if sandboxControlSubprocess(t) {
		return
	}
	container, calls := sandboxControlDocker(t)
	e, _ := newRecoveryEngine(t)
	run := putSandboxControlRun(t, e, false)
	ctx := holdSandboxControlExecution(t, e, run.ID, calls)
	e.runEnvs[run.ID] = &runEnvironment{sandbox: &controlSandbox{workspace: e.sandboxes.RunWorkspace(run.ID), close: func() {
		if ctx.Err() == nil {
			t.Error("sandbox closed before Interrupt cancelled the execution")
		}
		recordSandboxControl(t, calls, "close")
	}}}
	if err := e.Cancel(run.ID); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("execution was not interrupted")
	}
	if _, held := e.runEnvs[run.ID]; held {
		t.Error("stale sandbox handle survived cancellation")
	}
	requireSandboxContainer(t, container, false)
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	events := strings.Fields(string(data))
	if len(events) < 3 || !reflect.DeepEqual(events[:3], []string{"interrupt", "close", "remove"}) {
		t.Fatalf("want interrupt -> close -> remove, got %v", events)
	}
}

func TestPauseKeepsSandboxForContinue(t *testing.T) {
	if sandboxControlSubprocess(t) {
		return
	}
	container, calls := sandboxControlDocker(t)
	e, _ := newRecoveryEngine(t)
	run := putSandboxControlRun(t, e, false)
	ctx := holdSandboxControlExecution(t, e, run.ID, calls)
	env := &runEnvironment{sandbox: &controlSandbox{workspace: e.sandboxes.RunWorkspace(run.ID), close: func() { t.Error("pause closed the reusable sandbox") }}}
	e.runEnvs[run.ID] = env
	if err := e.Pause(run.ID); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("pause did not interrupt the execution")
	}
	requireSandboxContainer(t, container, true)
	// Acknowledge pause as the worker would, then enter the same acquisition
	// path used by Continue. It must reuse the still-live sandbox handle.
	e.pauseAt(run.ID, run.Generation, "paused")
	current, _ := e.repo.RunState(run.ID)
	continued, _, err := e.acquireRunEnvironment(context.Background(), current, domain.SandboxProfile{Driver: domain.SandboxDriverLocal}, runtime.SandboxRequirements{})
	if err != nil {
		t.Fatal(err)
	}
	if continued != env {
		t.Fatal("continue replaced the paused sandbox handle")
	}
	requireSandboxContainer(t, container, true)
}

func TestAPIControlDoesNotDiscardWorkerSandbox(t *testing.T) {
	if sandboxControlSubprocess(t) {
		return
	}
	for _, mode := range []string{"api", "draining"} {
		t.Run(mode, func(t *testing.T) {
			for _, action := range []string{"cancel", "pause"} {
				t.Run(action, func(t *testing.T) {
					container, calls := sandboxControlDocker(t)
					e, _ := newRecoveryEngine(t)
					run := putSandboxControlRun(t, e, false)
					// Keep a local scheduler entry so Cancel reaches its cleanup branch:
					// without it, deleting the executes guard would go undetected.
					holdSandboxControlExecution(t, e, run.ID, calls)
					if mode == "api" {
						e.ConfigureExecution("api", "api-host", time.Minute, false)
					} else {
						e.draining = true
					}
					env := &runEnvironment{sandbox: &controlSandbox{workspace: e.sandboxes.RunWorkspace(run.ID), close: func() { t.Error("API process closed a worker's sandbox") }}}
					e.runEnvs[run.ID] = env
					var err error
					if action == "cancel" {
						err = e.Cancel(run.ID)
					} else {
						err = e.Pause(run.ID)
					}
					if err != nil {
						t.Fatal(err)
					}
					requireSandboxContainer(t, container, true)
					if e.runEnvs[run.ID] != env {
						t.Fatal("API process released the worker handle")
					}
				})
			}
		})
	}
}

func TestLeaseTakeoverDiscardsOldSandbox(t *testing.T) {
	if sandboxControlSubprocess(t) {
		return
	}
	container, calls := sandboxControlDocker(t)
	e, _ := newRecoveryEngine(t)
	run := putSandboxControlRun(t, e, true)
	closed := false
	e.runEnvs[run.ID] = &runEnvironment{sandbox: &controlSandbox{workspace: e.sandboxes.RunWorkspace(run.ID), close: func() { closed = true; recordSandboxControl(t, calls, "close") }}}
	unlock := e.lockNodeExec(run.ID, "work")
	defer unlock()
	if resumed := e.ResumeInterruptedRuns(); !reflect.DeepEqual(resumed, []string{run.ID}) {
		t.Fatalf("resumed = %v", resumed)
	}
	if !closed || e.runEnvs[run.ID] != nil {
		t.Error("takeover retained the old started sandbox handle")
	}
	requireSandboxContainer(t, container, false)
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if events := strings.Fields(string(data)); len(events) < 2 || events[0] != "close" || events[1] != "remove" {
		t.Fatalf("want close before discard, got %v", events)
	}
}
