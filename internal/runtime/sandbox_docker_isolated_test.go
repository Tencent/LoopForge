package runtime

import (
	"context"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestDockerNetworkIsolatedRunArgs(t *testing.T) {
	args := dockerNetworkIsolatedRunArgs(
		"agentflow-gate-t1",
		"/tmp/ws",
		"loopforge:local",
		domain.SandboxProfile{Driver: domain.SandboxDriverDocker, ReadOnlyRootFS: true},
		dockerSandboxLimits{},
		"1000:1000",
		CommandSpec{
			Argv:            []string{"sh", "-lc", "cat triage.json"},
			NetworkIsolated: true,
			environment:     map[string]string{"AGENTFLOW_WORKSPACE": "/workspace"},
		},
	)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"run --rm --init",
		"--name agentflow-gate-t1",
		"--label agentflow.managed=true",
		"--network none",
		"--cap-drop=ALL",
		"--security-opt no-new-privileges",
		"-v /tmp/ws:/workspace",
		"--user 1000:1000",
		"--read-only",
		"--entrypoint sh loopforge:local",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("dockerNetworkIsolatedRunArgs missing %q in %q", want, joined)
		}
	}
	if !slices.Contains(args, "AGENTFLOW_WORKSPACE=/workspace") {
		t.Fatalf("expected workspace env in args: %v", args)
	}
}

func TestNonDockerSandboxesRejectNetworkIsolatedExec(t *testing.T) {
	local := &localSandbox{id: "l1", workspace: t.TempDir()}
	if _, err := local.Exec(context.Background(), CommandSpec{Argv: []string{"true"}, NetworkIsolated: true}, nil); err == nil || !strings.Contains(err.Error(), "非特权 Docker") {
		t.Fatalf("expected localSandbox to reject NetworkIsolated exec, got %v", err)
	}
	proc := &processSandbox{id: "p1", workspace: t.TempDir(), driver: "bwrap", profile: domain.SandboxProfile{Driver: "bwrap"}}
	if _, err := proc.Exec(context.Background(), CommandSpec{Argv: []string{"true"}, NetworkIsolated: true}, nil); err == nil || !strings.Contains(err.Error(), "非特权 Docker") {
		t.Fatalf("expected processSandbox to reject NetworkIsolated exec, got %v", err)
	}
	priv := &dockerSandbox{id: "d1", workspace: t.TempDir(), profile: domain.SandboxProfile{Driver: domain.SandboxDriverDocker, Privileged: true}}
	if _, err := priv.Exec(context.Background(), CommandSpec{Argv: []string{"true"}, NetworkIsolated: true}, nil); err == nil || !strings.Contains(err.Error(), "特权 Docker") {
		t.Fatalf("expected privileged dockerSandbox to reject NetworkIsolated exec, got %v", err)
	}
}

func TestDockerNetworkIsolatedRunArgsKeepsLimits(t *testing.T) {
	limits := dockerSandboxLimits{cpuMillicores: 1250, memoryBytes: 64 << 20, pids: 64, storageBytes: 2 << 30}
	args := dockerNetworkIsolatedRunArgs("gate", "/tmp/ws", "loopforge:local", domain.SandboxProfile{}, limits, "1000:1000", CommandSpec{Argv: []string{"true"}})
	joined := strings.Join(args, " ")
	for _, want := range []string{"--network none", "--cap-drop=ALL", "--security-opt no-new-privileges", "--cpus 1.250", "--memory 67108864", "--pids-limit 64", "--storage-opt size=2147483648"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("isolated gate missing %q in %q", want, joined)
		}
	}
}
