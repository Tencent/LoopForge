package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func installLegacyDocker(t *testing.T, failure string) func() string {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
set -eu
cd "$LEGACY_DOCKER_DIR"
printf '%s\n' "$*" >> calls
fail() { echo "$1" >&2; exit 1; }
case "$1" in
  create)
    case "$LEGACY_FAILURE:$*" in
      create:*" --init "*) fail 'docker-init not found' ;;
      denied:*) fail 'permission denied' ;;
      repeated:*) fail 'unknown flag: --init' ;;
      *"host.docker.internal:host-gateway"*) fail 'Error response from daemon: invalid IP address in add-host: "host-gateway"' ;;
    esac
    [ ! -f created ] || fail 'container name already in use'
    echo "$*" > created ;;
  network)
    [ "$*" = 'network inspect --format {{json .IPAM.Config}} bridge' ] || fail 'wrong network'
    echo "$LEGACY_BRIDGE" ;;
  inspect)
    [ -f created ] || fail 'Error: No such container'
    printf '{"mounts":[{"Destination":"/workspace","Source":"%s"}],"init":null,"limitsLabel":"0/0/32","limits":{"PidsLimit":32}}\n' "${LEGACY_WORKSPACE:-}" ;;
  start)
    if grep -q ' --init ' created; then
      case "$LEGACY_FAILURE" in
        start|cleanup) fail 'exec: "docker-init": executable file not found in $PATH' ;;
        mount) fail 'mount failed' ;;
      esac
    fi ;;
  rm)
    [ "$LEGACY_FAILURE" != cleanup ] || fail 'cleanup failed'
    rm -f created ;;
  exec) echo /workspace ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LEGACY_DOCKER_DIR", bin)
	t.Setenv("LEGACY_FAILURE", failure)
	t.Setenv("LEGACY_BRIDGE", `[{"Gateway":"fd00::1"},{"Gateway":"172.31.9.1"}]`)
	t.Setenv("AGENTFLOW_CONVERSATION_RELAY_HOST", "host.docker.internal")
	t.Setenv("AGENTFLOW_CONVERSATION_DOCKER_NETWORK", "chat-net")
	return func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(bin, "calls"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestDockerLegacyWorkspace(t *testing.T) {
	calls := installLegacyDocker(t, "start")
	s := &dockerSandbox{
		name: "box", workspace: t.TempDir(), requirements: SandboxRequirements{ConversationRoot: t.TempDir()},
		profile:    domain.SandboxProfile{Driver: "docker", ReadOnlyRootFS: true},
		dockerfile: domain.DockerfileDefinition{Content: "FROM scratch"},
		limits:     dockerSandboxLimits{pids: 32},
	}
	t.Setenv("LEGACY_WORKSPACE", s.workspace)
	if err := s.BindWorkspace(t.Context()); err != nil {
		t.Fatal(err)
	}
	log := calls()
	var creates []string
	for line := range strings.Lines(log) {
		if strings.HasPrefix(line, "create ") {
			creates = append(creates, line)
		}
	}
	if len(creates) != 3 || !strings.Contains(creates[0], "--add-host host.docker.internal:host-gateway") ||
		strings.Replace(creates[0], "host-gateway", "172.31.9.1", 1) != creates[1] ||
		strings.Replace(creates[1], " --init ", " ", 1) != creates[2] {
		t.Fatalf("unexpected compatibility retries:\n%s", log)
	}
	for _, option := range []string{"--network chat-net", "--read-only", "--cap-drop=ALL", "no-new-privileges", "--pids-limit 32"} {
		if !strings.Contains(creates[2], option) {
			t.Fatalf("lost %s in %s", option, creates[2])
		}
	}
	if !s.started || strings.Count(log, "network inspect ") != 1 || strings.Count(log, "inspect --type container ") != 3 ||
		!strings.Contains(log, "start box\nrm -f -v box\ncreate ") || strings.Count(log, "start box\n") != 2 {
		t.Fatalf("expected cleanup and a fresh resource check before restarting:\n%s", log)
	}
	gate := s.networkIsolatedRunArgs("gate", s.workspace, "image", false, "", CommandSpec{Argv: []string{"true"}})
	if slices.Contains(gate, "--init") || !strings.Contains(strings.Join(gate, " "), "--network none") || slices.Contains(s.dockerRunArgs("-d"), "--init") {
		t.Fatalf("auxiliary containers ignored workspace settings: %v", gate)
	}
	// A replacement worker must recover the policy from Docker inspection.
	reused := &dockerSandbox{name: s.name, workspace: s.workspace, limits: s.limits, requirements: s.requirements, profile: s.profile}
	if err := reused.BindWorkspace(t.Context()); err != nil || !reused.withoutInit || strings.Count(calls(), "create ") != 3 {
		t.Fatalf("reuse lost the init setting: err=%v calls:\n%s", err, calls())
	}
}

func TestDockerLegacyCreatePreservesCacheAndExplicitRelay(t *testing.T) {
	calls := installLegacyDocker(t, "create")
	s := &dockerSandbox{name: "box"}
	mounted, err := s.createAndStartWorkspace(t.Context(), []string{"--network", "chat-net", "image"}, "relay.example", "/cache", false)
	if err != nil || !mounted {
		t.Fatalf("mounted=%t err=%v", mounted, err)
	}
	log := calls()
	if strings.Count(log, "create ") != 3 || strings.Count(log, "src=/cache,") != 3 ||
		strings.Count(log, " --init ") != 1 || strings.Count(log, " --add-host ") != 2 ||
		strings.Contains(log, "network inspect") || strings.Contains(log, "rm -f") || strings.Count(log, "start box") != 1 {
		t.Fatalf("unexpected create fallback:\n%s", log)
	}
}

func TestDockerLegacyWorkspaceFailures(t *testing.T) {
	for _, tc := range []struct {
		failure, want string
		creates       int
	}{
		{"cleanup", "cleanup failed", 1},
		{"mount", "mount failed", 1},
		{"denied", "permission denied", 1},
		{"repeated", "unknown flag: --init", 2},
	} {
		t.Run(tc.failure, func(t *testing.T) {
			calls := installLegacyDocker(t, tc.failure)
			s := &dockerSandbox{name: "box"}
			_, err := s.createAndStartWorkspace(t.Context(), []string{"image"}, "", "", false)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Count(calls(), "create ") != tc.creates {
				t.Fatalf("err=%v calls:\n%s", err, calls())
			}
		})
	}
}

func TestDockerLegacyMissingGateway(t *testing.T) {
	calls := installLegacyDocker(t, "")
	t.Setenv("LEGACY_BRIDGE", `[{"Gateway":"bad"},{"Gateway":"127.0.0.1"},{"Gateway":"::1"}]`)
	s := &dockerSandbox{
		name: "box", workspace: t.TempDir(), requirements: SandboxRequirements{RunnerLoginRelay: true},
		dockerfile: domain.DockerfileDefinition{Content: "FROM scratch"},
	}
	err := s.BindWorkspace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "invalid IP address in add-host") ||
		!strings.Contains(err.Error(), "AGENTFLOW_CONVERSATION_RELAY_HOST") || s.started ||
		strings.Count(calls(), "create ") != 1 || strings.Contains(calls(), "start box") {
		t.Fatalf("err=%v calls:\n%s", err, calls())
	}
}

func TestDockerInitUnavailable(t *testing.T) {
	for _, msg := range []string{"docker-init not found", "unknown flag: --init", "flag provided but not defined: -init",
		`exec: "docker-init": executable file not found in $PATH`, "stat /usr/libexec/docker/docker-init: no such file or directory"} {
		if !DockerInitUnavailable(msg) {
			t.Errorf("missed %q", msg)
		}
	}
	for _, msg := range []string{"docker-init: permission denied", "unknown flag: --init-path", "network docker-init not found", "network docker-init-net not found",
		"manifest for foo/docker-init:latest not found", "docker-init failed: mount not found"} {
		if DockerInitUnavailable(msg) {
			t.Errorf("unexpected init fallback for %q", msg)
		}
	}
}
