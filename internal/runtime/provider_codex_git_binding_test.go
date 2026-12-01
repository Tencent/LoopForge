package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// The Docker CLI stub keeps one container. It exists only after docker create,
// as with a dockerSandbox whose creation waits for its first Exec.
const codexGitFakeDocker = `#!/bin/sh
state="$CODEX_GIT_DOCKER_STATE"
printf '%s\n' "$*" >> "$state/calls"
case "$1 $2" in
  "inspect --type")
    [ -f "$state/created" ] || { echo "Error: No such object: $6" >&2; exit 1; }
    printf '{"mounts":[{"Destination":"/workspace","Source":"%s"}],"user":"","privileged":false,"cgroupnsMode":"private","limitsLabel":"","limits":{"NanoCpus":0,"Memory":0,"PidsLimit":null,"StorageOpt":null}}\n' "$CODEX_GIT_DOCKER_WORKSPACE"
    exit 0 ;;
  "inspect --format")
    [ -f "$state/created" ] || { echo "Error: No such object: $4" >&2; exit 1; }
    printf 'PATH\nHOME\ngit_config_count\n\n'
    exit 0 ;;
  "create --name") : > "$state/created"; exit 0 ;;
  "exec "*) echo /workspace; exit 0 ;;
esac
exit 0
`

func installCodexGitFakeDocker(t *testing.T, workspace string, created bool) string {
	t.Helper()
	state := t.TempDir()
	if created {
		if err := os.WriteFile(filepath.Join(state, "created"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	useFakeCommands(t, map[string]string{"docker": codexGitFakeDocker})
	t.Setenv("CODEX_GIT_DOCKER_STATE", state)
	t.Setenv("CODEX_GIT_DOCKER_WORKSPACE", workspace)
	return state
}

func TestCodexGitBindingInspectsDockerSandboxBeforeFirstExec(t *testing.T) {
	for _, tc := range []struct {
		name    string
		created bool
	}{
		{"container created on first Exec", false},
		{"container already running", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			state := installCodexGitFakeDocker(t, workspace, tc.created)
			sandbox, err := createDocker(t.Context(), "codex-git", workspace, domain.SandboxProfile{Driver: "docker"}, SandboxRequirements{},
				domain.DockerfileDefinition{Content: "FROM alpine:3.20\n"})
			if err != nil {
				t.Fatal(err)
			}
			cmd := CommandSpec{Provider: "codex", Argv: []string{"codex", "exec", "prompt"}, environment: map[string]string{
				SessionGatewayEnv: "fixture-relay", GitHostsEnv: "git.example.com=other", "GIT_CONFIG_COUNT": "2",
			}}
			// No Git identity: nothing has run in the container before the
			// Codex binding reads the container's environment names.
			if err := bindCodexRunGit(t.Context(), sandbox, workspace, &cmd); err != nil {
				t.Fatalf("bind Codex Git before first Exec: %v", err)
			}
			if value, ok := cmd.environment["git_config_count"]; !ok || value != "" {
				t.Fatalf("container alias was not cleared: %q %v", value, ok)
			}
			calls, err := os.ReadFile(filepath.Join(state, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			if created := strings.Count(string(calls), "create --name "); created != map[bool]int{false: 1, true: 0}[tc.created] {
				t.Fatalf("docker create ran %d times:\n%s", created, calls)
			}
			if !containsArgPair(cmd.Argv, "-c", `shell_environment_policy.inherit="all"`) {
				t.Fatalf("missing Codex shell policy: %v", cmd.Argv)
			}
		})
	}
}

func TestWorkspaceGitEnvironmentRebindHonorsCommandSystemConfig(t *testing.T) {
	host := filepath.Join(t.TempDir(), "host.gitconfig")
	command := filepath.Join(t.TempDir(), "command.gitconfig")
	for file, value := range map[string]string{host: "host", command: "command"} {
		if err := os.WriteFile(file, []byte("[fixture]\n  origin = "+value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_SYSTEM", host)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "0")
	creds := RunCredentials{GitHTTPHosts: map[string]string{"git.example.com": domain.GitPlatformOther}, GitUserName: "SOP User", GitUserEmail: "sop@example.com"}
	for _, tc := range []struct{ name, system, disabled, want string }{{"command file", command, "0", "command"}, {"disabled", command, "1", ""}} {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			env := map[string]string{SessionGatewayEnv: "http://127.0.0.1:1/relay", "GIT_CONFIG_SYSTEM": tc.system, "GIT_CONFIG_NOSYSTEM": tc.disabled}
			for i := 1; i <= 3; i++ {
				if err := bindWorkspaceGitEnvironment(t.Context(), nil, work, env, creds); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("git", "-C", work, "config", "--default", "", "--get", "fixture.origin")
				cmd.Env = append(os.Environ(), "GIT_CONFIG_SYSTEM="+env["GIT_CONFIG_SYSTEM"], "GIT_CONFIG_NOSYSTEM="+env["GIT_CONFIG_NOSYSTEM"])
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatal(err, string(out))
				}
				if got := strings.TrimSpace(string(out)); got != tc.want {
					t.Fatalf("bind %d: origin %q, want %q", i, got, tc.want)
				}
			}
		})
	}
}

func TestWorkspaceGitEnvironmentRebindKeepsSystemConfig(t *testing.T) {
	system := filepath.Join(t.TempDir(), "system")
	if err := os.WriteFile(system, []byte("[http]\n\tsslCAInfo = /fixture/company.pem\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "global"))
	t.Setenv("GIT_CONFIG_SYSTEM", system)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "0")
	workspace := t.TempDir()
	creds := RunCredentials{
		GitHTTPHosts: map[string]string{"git.example.com": domain.GitPlatformOther},
		GitUserName:  "SOP User", GitUserEmail: "sop@example.com",
	}
	// The same environment bound again, as a retry of one CommandSpec would.
	env := map[string]string{SessionGatewayEnv: "http://127.0.0.1:1/relay"}
	for bind := 1; bind <= 3; bind++ {
		if err := bindWorkspaceGitEnvironment(t.Context(), nil, workspace, env, creds); err != nil {
			t.Fatalf("bind %d: %v", bind, err)
		}
		managed := env["GIT_CONFIG_SYSTEM"]
		if data, err := os.ReadFile(managed); err != nil || strings.Contains(string(data), strconv.Quote(filepath.ToSlash(managed))) {
			t.Fatalf("bind %d: managed system config includes itself: %q %v", bind, data, err)
		}
		git := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", append([]string{"-C", workspace}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_SYSTEM="+managed, "GIT_CONFIG_NOSYSTEM="+env["GIT_CONFIG_NOSYSTEM"])
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("bind %d: git %v: %v: %s", bind, args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		if got := git("config", "--get", "http.sslCAInfo"); got != "/fixture/company.pem" {
			t.Fatalf("bind %d: system CA = %q", bind, got)
		}
		if got := git("config", "--get", "user.name"); got != "SOP User" {
			t.Fatalf("bind %d: identity = %q", bind, got)
		}
	}
	// A target whose own system file is the managed one gets no include.
	t.Setenv("GIT_CONFIG_SYSTEM", env["GIT_CONFIG_SYSTEM"])
	if err := bindWorkspaceGitEnvironment(t.Context(), nil, workspace, map[string]string{SessionGatewayEnv: "http://127.0.0.1:1/relay"}, creds); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(env["GIT_CONFIG_SYSTEM"]); err != nil || strings.Contains(string(data), "[include]") {
		t.Fatalf("managed system config includes itself: %q %v", data, err)
	}
}

// An earlier invocation layer may already restrict tool shells through
// include_only (a project credential binding adds the selected variable
// names). The Git binding replaces the filter, so those literal names must
// survive it or the selected credentials stop reaching tool shells.
func TestCodexGitBindingKeepsEarlierIncludeOnlyNames(t *testing.T) {
	workspace := t.TempDir()
	installCodexGitFakeDocker(t, workspace, true)
	sandbox, err := createDocker(t.Context(), "codex-git-policy", workspace, domain.SandboxProfile{Driver: "docker"}, SandboxRequirements{},
		domain.DockerfileDefinition{Content: "FROM alpine:3.20\n"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := CommandSpec{Provider: "codex", Argv: []string{
		"codex", "exec",
		"-c", `shell_environment_policy.inherit="core"`,
		"-c", `shell_environment_policy.include_only=["HOME","LANG","LC_ALL","LC_CTYPE","LOGNAME","PATH","PORTAL_PASSWORD","PORTAL_USER","SHELL","TEMP","TMP","TMPDIR","USER","ZDOTDIR"]`,
		"-c", `shell_environment_policy.set.ZDOTDIR="/private/zdot"`,
		"prompt",
	}, environment: map[string]string{
		SessionGatewayEnv: "fixture-relay", GitHostsEnv: "git.example.com=other", "GIT_CONFIG_COUNT": "2",
	}}
	if err := bindCodexRunGit(t.Context(), sandbox, workspace, &cmd); err != nil {
		t.Fatalf("bind Codex Git: %v", err)
	}
	// Codex applies later -c values over earlier ones, so the binding's
	// include_only (appended last) is the effective filter.
	lastInclude := ""
	for i := len(cmd.Argv) - 2; i >= 0; i-- {
		if cmd.Argv[i] == "-c" && strings.HasPrefix(cmd.Argv[i+1], "shell_environment_policy.include_only=") {
			lastInclude = cmd.Argv[i+1]
			break
		}
	}
	if lastInclude == "" {
		t.Fatalf("missing include_only policy: %v", cmd.Argv)
	}
	for _, name := range []string{"PORTAL_PASSWORD", "PORTAL_USER", "ZDOTDIR", SessionGatewayEnv, "GIT_CONFIG_COUNT", "PATH"} {
		if !strings.Contains(lastInclude, `"`+name+`"`) {
			t.Fatalf("effective include_only dropped %s: %s\nargv: %v", name, lastInclude, cmd.Argv)
		}
	}
	if !containsArgPair(cmd.Argv, "-c", `shell_environment_policy.inherit="all"`) {
		t.Fatalf("missing inherit=all policy: %v", cmd.Argv)
	}
}
