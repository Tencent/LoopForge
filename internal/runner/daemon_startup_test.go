package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Runtime probing can take several seconds for a CLI installed on the host.
// Register the machine promptly, then publish discovered CLIs on heartbeat.
func TestDaemonRegistersBeforeSlowCLIProbeAndPublishesRuntimes(t *testing.T) {
	bin := t.TempDir()
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nsleep 3\nprintf '"+name+" 1.2.3\\n'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nprintf 'agy 1.2.3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("HOME", t.TempDir())

	server, store, _ := newDaemonTestServer(t)
	daemon, err := New(Config{
		ServerURL: server.URL, BootstrapToken: "boot-secret",
		StatePath: filepath.Join(t.TempDir(), "state.json"),
		Name:      "slow-runtime-probe", HeartbeatInterval: time.Second,
		LongPollTimeout:      200 * time.Millisecond,
		DefaultWorkspaceRoot: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	exited := make(chan struct{})
	var runErr error
	go func() {
		runErr = daemon.Run(ctx)
		close(exited)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-exited:
			if runErr != nil && runErr != context.Canceled {
				t.Errorf("daemon stopped: %v", runErr)
			}
		case <-time.After(10 * time.Second):
			t.Error("daemon did not stop")
		}
	})

	waitFor(t, 5*time.Second, "runner registration before a slow CLI probe", func() bool {
		select {
		case <-exited:
			t.Fatalf("daemon exited before registration: %v", runErr)
		default:
		}
		for _, r := range store.Runners() {
			if r.Name == "slow-runtime-probe" && r.Status == domain.RunnerStatusOnline {
				return true
			}
		}
		return false
	})
	for _, runner := range store.Runners() {
		if runner.Name != "slow-runtime-probe" {
			continue
		}
		fastDetected := false
		for _, runtime := range runner.Runtimes {
			fastDetected = fastDetected || runtime.Provider == "agy" && runtime.Version == "agy 1.2.3"
		}
		if !fastDetected {
			t.Fatal("quick CLI must be in the initial registration even when another CLI version probe stalls")
		}
	}
	waitFor(t, 15*time.Second, "CLI discovery published after registration", func() bool {
		for _, runner := range store.Runners() {
			if runner.Name != "slow-runtime-probe" {
				continue
			}
			seen := map[string]bool{}
			for _, runtime := range runner.Runtimes {
				if runtime.Version != "" {
					seen[runtime.Provider] = true
				}
			}
			return seen["claude-code"] && seen["codex"]
		}
		return false
	})
}

// A shell wrapper can leave grandchildren holding the version probe's pipes
// open even after cancellation killed the parent. Startup must not wait for
// those inherited descriptors to close.
func TestProbeVersionCancellationDoesNotWaitForCLIGrandchildren(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slow-version")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nsleep 3\nprintf 'late\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if version := probeVersion(ctx, path, nil); version != "" {
		t.Fatalf("unexpected version from canceled probe: %q", version)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("version probe waited %v after context cancellation", elapsed)
	}
}
