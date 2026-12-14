package runner

import (
	"context"
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

type poolBlockingSandbox struct {
	runtime.Sandbox
	started, finish chan struct{}
}

func (s *poolBlockingSandbox) Close(context.Context) error {
	close(s.started)
	<-s.finish
	return nil
}

func TestPoolRunnerSandboxWaitsForRetirement(t *testing.T) {
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: t.TempDir()}}
	task := domain.RunnerTask{ID: "a", RunID: "child", Workspace: "runs/parent/workspace", Provider: "terminal", Sandbox: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: "p", Driver: "local"}}}
	requirements, resources := taskSandboxSpec(task)
	key, _, _ := runSandboxKey(task, d.taskWorkspace(task), requirements, resources)
	old := &poolBlockingSandbox{started: make(chan struct{}), finish: make(chan struct{})}
	d.runSandboxes = map[string]*runSandbox{key: {runID: task.RunID, sandbox: old, lastUsed: time.Now().Add(-time.Hour)}}
	done := make(chan struct{})
	go func() { d.reapIdleRunSandboxes(context.Background(), time.Minute); close(done) }()
	defer d.closeAllRunSandboxes(context.Background())
	select {
	case <-old.started:
	case <-time.After(time.Second):
		close(old.finish)
		t.Fatal("retirement did not start")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := d.acquireTaskSandbox(ctx, task)
	close(old.finish)
	<-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("request did not wait for old container: %v", err)
	}
	first, release, err := d.acquireTaskSandbox(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	release()
	task.Workspace = "runs/other/workspace"
	second, release, err := d.acquireTaskSandbox(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if second == first {
		t.Fatal("unrelated checkout reused a container")
	}
	task.RunID = "run/id"
	_, a, _ := runSandboxKey(task, d.taskWorkspace(task), requirements, resources)
	task.RunID = "run-id"
	_, b, _ := runSandboxKey(task, d.taskWorkspace(task), requirements, resources)
	_, c, _ := runSandboxKey(task, "/new/root/"+task.Workspace, requirements, resources)
	if a == b || b == c {
		t.Fatalf("container name collision %q %q %q", a, b, c)
	}
}

func TestPoolRunnerSandboxIdleTimeout(t *testing.T) {
	for raw, want := range map[string]time.Duration{"": 30 * time.Minute, "invalid": 30 * time.Minute, "0": 30 * time.Minute, "2s": 30 * time.Minute, "15m": 15 * time.Minute} {
		t.Setenv("AGENTFLOW_RUNNER_SANDBOX_IDLE_TIMEOUT", raw)
		if got := runnerSandboxIdleTimeout(); got != want {
			t.Fatalf("%q got %v want %v", raw, got, want)
		}
	}
}
