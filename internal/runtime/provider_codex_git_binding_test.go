package runtime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
func TestCodexGitBindingRespectsEarlierInheritance(t *testing.T) {
	workspace := t.TempDir()
	installCodexGitFakeDocker(t, workspace, true)
	sandbox, err := createDocker(t.Context(), "codex-git-policy", workspace, domain.SandboxProfile{Driver: "docker"}, SandboxRequirements{},
		domain.DockerfileDefinition{Content: "FROM alpine:3.20\n"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, inherit                             string
		ignoreDefaults, home, variant, projectKey bool
	}{
		{name: "core", inherit: "core", home: true},
		{name: "none", inherit: "none"},
		{name: "all with default filtering", inherit: "all", home: true, variant: true},
		{name: "explicit project credential policy", inherit: "all", ignoreDefaults: true, home: true, variant: true, projectKey: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := CommandSpec{Provider: "codex", Argv: []string{"codex", "exec", "--ignore-user-config",
				"-c", "shell_environment_policy.inherit=" + strconv.Quote(tc.inherit),
				"-c", "shell_environment_policy.ignore_default_excludes=" + strconv.FormatBool(tc.ignoreDefaults),
				"-c", `shell_environment_policy.include_only=["HOME","BUILD_VARIANT","PROJECT_KEY","BLOCKED","ZDOTDIR"]`,
				"-c", `shell_environment_policy.exclude=["BLOCKED"]`,
				"-c", `shell_environment_policy.set.ZDOTDIR="/private/zdot"`, "prompt"},
				environment: map[string]string{SessionGatewayEnv: "fixture-relay", GitHostsEnv: "git.example.com=other", "GIT_CONFIG_COUNT": "2"},
			}
			if err := bindCodexRunGit(t.Context(), sandbox, workspace, &cmd); err != nil {
				t.Fatal(err)
			}
			policy := codexRunShellPolicy(sandbox, workspace, cmd)
			allowed, _ := codexShellPatterns(policy)
			for name, want := range map[string]bool{"HOME": tc.home, "BUILD_VARIANT": tc.variant, "PROJECT_KEY": tc.projectKey, "BLOCKED": false, "ZDOTDIR": true, "PATH": true, SessionGatewayEnv: true, "GIT_CONFIG_COUNT": true} {
				if got := slices.Contains(allowed, name); got != want {
					t.Errorf("effective permission for %s = %t, want %t", name, got, want)
				}
			}
		})
	}
}

// A Git binding writes include_only before Exec; the project credential
// binding must add its names to that filter rather than be dropped. Both
// stages share one context in every real path (ExecuteLocalCommand, the
// runner daemon and the engine all bind with the same ctx Exec applies).
func TestCodexGitBindingKeepsProjectCredentialNames(t *testing.T) {
	workspace := t.TempDir()
	sandbox := &localSandbox{workspace: workspace}
	const token = "fixture-review-token"
	credentials := RunCredentials{GitHTTPCredentials: testHTTPSCredentials(token), GitSSHKeys: terminalSSHTestKeys(t)}
	command := CommandSpec{
		Provider: "codex", Argv: []string{"codex", "exec", "-c", codexCoreShellEnvironment, "prompt"},
		CredentialBindings: []CredentialBinding{BindGit},
	}
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PROJECT_TEST_TOKEN": "secret-value"})
	prepared, closeRelay, err := prepareRunGitBinding(ctx, sandbox, command, credentials)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRelay()
	credentials.GitHTTPHosts = runGitHosts(credentials)
	bound, err := bindCommand(ctx, sandbox, workspace, prepared, credentials)
	if err != nil {
		t.Fatal(err)
	}
	stop, err := bindCommandGitTransport(ctx, sandbox, workspace, &bound, credentials)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	final, err := projectCommandEnvironment(ctx, bound, nil)
	if err != nil {
		t.Fatal(err)
	}
	var allowlist []string
	for i := 1; i < len(final.Argv); i++ {
		value, ok := strings.CutPrefix(final.Argv[i], "shell_environment_policy.include_only=")
		if ok && (final.Argv[i-1] == "-c" || final.Argv[i-1] == "--config") {
			if err := json.Unmarshal([]byte(value), &allowlist); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !slices.Contains(allowlist, "PROJECT_TEST_TOKEN") {
		t.Fatalf("project credential dropped from Codex tool shell allowlist: %v", allowlist)
	}
	if !slices.Contains(allowlist, SessionGatewayEnv) || !slices.Contains(allowlist, "GIT_TERMINAL_PROMPT") {
		t.Fatalf("Git binding names lost from allowlist: %v", allowlist)
	}
	if strings.Contains(strings.Join(final.Argv, " "), "secret-value") {
		t.Fatal("credential value leaked into argv")
	}
}
