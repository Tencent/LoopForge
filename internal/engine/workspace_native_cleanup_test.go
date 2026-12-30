package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestNativeWorkspaceCleanupPreservesLegacyDockerTeardown(t *testing.T) {
	// The runtime caches Docker availability on first use. Isolate the fake
	// CLI so this test neither depends on nor changes that process-wide probe.
	if os.Getenv("LOOPFORGE_TEST_NATIVE_CLEANUP") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), "LOOPFORGE_TEST_NATIVE_CLEANUP=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cleanup subprocess: %v\n%s", err, out)
		}
		return
	}

	bin := t.TempDir()
	log := filepath.Join(bin, "commands")
	for _, name := range []string{"docker", "bwrap", "sandbox-exec"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \"$*\" >> \"$CLEANUP_LOG\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("CLEANUP_LOG", log)
	e, s := newRecoveryEngine(t)
	t.Run("native conversation", func(t *testing.T) {
		r, err := e.StartConversationWorkspace("test", domain.TelemetryContext{ResponsibleUserID: 1, ExecutionPinned: true}, repo.TestNativeSandboxID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.acquireConversationEnvironment(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(log, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := e.reclaimLocalRunWorkspace(r.ID, true); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(log); err != nil || len(got) != 0 {
			t.Fatalf("native conversation invoked Docker: %q, %v", got, err)
		}
	})
	for _, tc := range []struct {
		name, frozen, actual                              string
		generation                                        int
		previousDocker, detached, retainCache, skipDocker bool
	}{
		{name: "fresh", frozen: "native", actual: "native", generation: 1, skipDocker: true},
		{name: "recycle", frozen: "native", actual: "native", generation: 1, retainCache: true, skipDocker: true},
		{name: "switched", frozen: "native", actual: "native", generation: 1, previousDocker: true},
		{name: "takeover", frozen: "native", actual: "native", generation: 2},
		{name: "legacy", actual: "native", generation: 1},
		{name: "legacy-resolved", frozen: "bwrap", actual: "native", generation: 1},
		{name: "changed", frozen: "docker", actual: "native", generation: 1},
		{name: "staging", frozen: "native", actual: "local", generation: 1},
		{name: "detached", frozen: "native", actual: "native", generation: 1, detached: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := domain.Run{
				ID: "run-" + tc.name, WorkflowID: "loop", Status: "running",
				OwnerInstanceID: e.instanceID, Generation: tc.generation, LeaseUntil: time.Now().Add(time.Minute),
			}
			if tc.previousDocker {
				// A historical owner detached without removing the named container.
				old := domain.SandboxProfile{ID: "old", Driver: "docker", Dockerfile: &domain.SandboxDockerfile{Content: "FROM scratch"}}
				r.WorkflowSnapshot.SandboxSnapshot = domain.RunnerSandbox(old)
				if err := s.PutRun(r); err != nil {
					t.Fatal(err)
				}
				if _, _, err := e.acquireRunEnvironment(t.Context(), r, old, runtime.SandboxRequirements{}); err != nil {
					t.Fatal(err)
				}
				e.detachRunEnvironment(r.ID)
				r, _ = s.RunState(r.ID)
			}
			if tc.frozen != "" {
				r.WorkflowSnapshot.SandboxSnapshot = domain.RunnerSandbox(domain.SandboxProfile{ID: "test", Driver: tc.frozen})
			}
			if err := s.PutRun(r); err != nil {
				t.Fatal(err)
			}
			profile := domain.SandboxProfile{ID: "test", Driver: tc.actual}
			if _, _, err := e.acquireRunEnvironment(t.Context(), r, profile, runtime.SandboxRequirements{}); err != nil {
				t.Fatal(err)
			}
			if tc.detached {
				e.detachRunEnvironment(r.ID)
			}
			if err := os.WriteFile(log, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := e.reclaimLocalRunWorkspace(r.ID, tc.retainCache); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			if !tc.skipDocker {
				base := "agentflow-" + r.ID
				want = "rm -f -v " + base + "-scripts\nrm -f " + base + "-browser\nrm -f -v " + base + "\nrmi -f agentflow-tmp-" + r.ID + "\n"
			}
			if string(got) != want {
				t.Fatalf("cleanup commands = %q, want %q", got, want)
			}
		})
	}
}
