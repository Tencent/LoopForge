package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

type cvRManagedInner struct {
	workspace string
	recreated int
	bound     int
}

func (s *cvRManagedInner) ID() string                  { return "inner" }
func (s *cvRManagedInner) Workspace() string           { return s.workspace }
func (s *cvRManagedInner) Close(context.Context) error { return nil }
func (s *cvRManagedInner) Exec(context.Context, CommandSpec, EventSink) (string, error) {
	return "ok", nil
}
func (s *cvRManagedInner) Recreate(context.Context) error      { s.recreated++; return nil }
func (s *cvRManagedInner) BindWorkspace(context.Context) error { s.bound++; return nil }
func (s *cvRManagedInner) IsolationEnv() map[string]string     { return map[string]string{"INNER": "1"} }

func TestProcessSandboxExecAndClose(t *testing.T) {
	workspace := t.TempDir()
	bin := filepath.Join(t.TempDir(), "seatbelt")
	script := "#!/bin/sh\nshift 2\nexec \"$@\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sb := &processSandbox{id: "p", workspace: workspace, driver: "seatbelt", binary: bin, profile: domain.SandboxProfile{Environment: map[string]string{"CVR": "yes"}}}
	out, err := sb.Exec(context.Background(), CommandSpec{Argv: []string{"sh", "-c", "printf \"$CVR\""}}, nil)
	if err != nil || strings.TrimSpace(out) != "yes" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if err := sb.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestProcessSandboxFencesAmbientHostGit(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "run")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	// The host can set a ceiling outside the run; native commands must keep
	// their own ceiling at the sandbox workspace parent for both gate scopes.
	sb := &processSandbox{id: "gate", workspace: workspace, driver: "bwrap", binary: "bwrap"}
	command, err := sb.command(context.Background(), CommandSpec{
		Argv: []string{"sh", "-lc", "git rev-parse --is-inside-work-tree"},
	}, []string{"PATH=/usr/bin:/bin", "GIT_CEILING_DIRECTORIES=/tmp/too-broad"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lookupEnvSlice(command.Env, "GIT_CEILING_DIRECTORIES"), filepath.Dir(workspace); got != want {
		t.Fatalf("native command may discover an ambient host Git checkout: ceiling=%q, want=%q", got, want)
	}
}

// Git repository selectors cannot leak from the host, profile or command into
// a native Run sandbox: they bypass ancestor discovery and its Git ceiling.
func TestProcessSandboxRejectsInjectedGitRepositorySelectors(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "run")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	selectorKeys := []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_NAMESPACE", "GIT_PREFIX",
	}
	injected := map[string]string{}
	for _, key := range selectorKeys {
		injected[key] = "/outside/run/git"
	}
	injected["GIT_CEILING_DIRECTORIES"] = "/too-broad"
	base := []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/safe/gitconfig"}
	for key, value := range injected {
		base = append(base, key+"="+value)
	}
	tests := []struct {
		name       string
		base       []string
		profile    map[string]string
		commandEnv map[string]string
		credential map[string]string
	}{
		{name: "host inheritance", base: base},
		{name: "sandbox profile", base: []string{"PATH=/usr/bin:/bin"}, profile: injected},
		{name: "command environment", base: []string{"PATH=/usr/bin:/bin"}, commandEnv: injected},
		{name: "credential overlay", base: []string{"PATH=/usr/bin:/bin"}, credential: injected},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sb := &processSandbox{
				id: "gate", workspace: workspace, driver: "bwrap", binary: "bwrap",
				profile: domain.SandboxProfile{Environment: tc.profile},
			}
			command, err := sb.command(context.Background(), CommandSpec{
				Argv:        []string{"sh", "-c", "git rev-parse --is-inside-work-tree"},
				environment: tc.commandEnv, projectCredentialEnv: tc.credential,
			}, tc.base)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := lookupEnvSlice(command.Env, "GIT_CEILING_DIRECTORIES"), filepath.Dir(workspace); got != want {
				t.Fatalf("ceiling=%q want=%q", got, want)
			}
			for _, entry := range command.Env {
				key, _, _ := strings.Cut(entry, "=")
				for _, banned := range selectorKeys {
					if key == banned {
						t.Fatalf("unsafe repository selector survived %s: %s", tc.name, key)
					}
				}
			}
			if tc.name == "host inheritance" && lookupEnvSlice(command.Env, "GIT_CONFIG_GLOBAL") != "/safe/gitconfig" {
				t.Fatal("non-repository Git configuration was unexpectedly removed")
			}
		})
	}
}

func TestProcessSandboxBwrapGitSelectorCannotPassRunGate(t *testing.T) {
	if !NativeSandboxAvailable("bwrap") {
		t.Skip("native bwrap unavailable")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	// The test binary runs inside the checkout, but the Run workspace is
	// a nested, intentionally non-repository directory. Its ceiling is below
	// that checkout: without explicit repository selectors Git must fail.
	hostGitDirBytes, err := exec.Command(git, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		t.Skip("test source is not a Git checkout")
	}
	hostRootBytes, err := exec.Command(git, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	hostGitDir, hostRoot := strings.TrimSpace(string(hostGitDirBytes)), strings.TrimSpace(string(hostRootBytes))
	workspace, err := os.MkdirTemp(".", ".native-run-git-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(workspace) })
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		t.Fatal(err)
	}
	injected := map[string]string{"GIT_DIR": hostGitDir, "GIT_WORK_TREE": hostRoot}
	for _, tc := range []struct {
		name    string
		base    []string
		profile map[string]string
	}{
		{name: "inherited", base: []string{"PATH=" + os.Getenv("PATH"), "GIT_DIR=" + hostGitDir, "GIT_WORK_TREE=" + hostRoot}},
		{name: "profile", base: []string{"PATH=" + os.Getenv("PATH")}, profile: injected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb := &processSandbox{
				id: "gate", workspace: workspace, driver: "bwrap", binary: "bwrap",
				profile: domain.SandboxProfile{Environment: tc.profile},
			}
			command, err := sb.command(context.Background(), CommandSpec{
				Argv: []string{git, "rev-parse", "--is-inside-work-tree"},
			}, tc.base)
			if err != nil {
				t.Fatal(err)
			}
			out, err := command.CombinedOutput()
			if err == nil {
				t.Fatalf("run-scope gate falsely passed on host checkout: %q", strings.TrimSpace(string(out)))
			}
		})
	}
	// The same hardening must leave a repository explicitly created under
	// the declared run workspace discoverable without Git selector env vars.
	checkout := filepath.Join(workspace, "repositories", "declared")
	if err := os.MkdirAll(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(git, "init", "--quiet", checkout).CombinedOutput(); err != nil {
		t.Fatalf("create declared checkout: %v: %s", err, out)
	}
	sb := &processSandbox{
		id: "repo", workspace: workspace, driver: "bwrap", binary: "bwrap",
		profile: domain.SandboxProfile{Environment: injected},
	}
	cmd, err := sb.command(context.Background(), CommandSpec{
		Argv:       []string{git, "rev-parse", "--is-inside-work-tree"},
		WorkingDir: checkout,
	}, []string{"PATH=" + os.Getenv("PATH")})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "true" {
		t.Fatalf("declared repository discovery broken: %q: %v", out, err)
	}
}

func TestManagedSandboxForwardersAndDetach(t *testing.T) {
	inner := &cvRManagedInner{workspace: t.TempDir()}
	lock, err := os.CreateTemp(t.TempDir(), "lock")
	if err != nil {
		t.Fatal(err)
	}
	sb := &managedSandbox{Sandbox: inner, slots: make(chan struct{}, 1), lock: lock, workspace: inner.workspace}
	if sb.Driver() != "" || sb.IsolationEnv()["INNER"] != "1" {
		t.Fatal("forwarded metadata")
	}
	if err := sb.Recreate(context.Background()); err != nil || inner.recreated != 1 {
		t.Fatal("recreate")
	}
	if err := sb.BindWorkspace(context.Background()); err != nil || inner.bound != 1 {
		t.Fatal("bind")
	}
	if err := sb.Detach(); err != nil {
		t.Fatal(err)
	}
	if err := sb.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	plain := &managedSandbox{Sandbox: &localSandbox{id: "l", workspace: t.TempDir()}, slots: make(chan struct{}, 1)}
	if err := plain.Recreate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := plain.BindWorkspace(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAgentStateMountsAndDockerManagerReclaim(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	state := filepath.Join(home, ".cvR")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := dockerAgentStateMountRequirements(SandboxRequirements{CLIStates: []CLIStateRequirement{{Directory: ".cvR", Files: []string{"auth.json", "missing"}}}})
	if err != nil || len(args) != 4 {
		t.Fatalf("args=%v err=%v", args, err)
	}
	if err := os.WriteFile(filepath.Join(home, "not-dir"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := dockerAgentStateMountRequirements(SandboxRequirements{CLIStates: []CLIStateRequirement{{Directory: "not-dir"}}}); err == nil {
		t.Fatal("state file accepted as directory")
	}

	workspace := filepath.Join(t.TempDir(), "run-one")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	cvRInstallFakeDocker(t, workspace)
	dockerIdentity, err := ReadSandboxEnvironmentIdentity(context.Background(), &dockerSandbox{name: "box", workspace: workspace})
	if err != nil || !strings.HasPrefix(dockerIdentity, "docker:") {
		t.Fatalf("docker identity=%q err=%v", dockerIdentity, err)
	}
	m := NewManager(filepath.Dir(workspace))
	idle, err := m.RunsWithIdleDockerSandbox(context.Background(), []string{filepath.Base(workspace), "absent"})
	if err != nil || len(idle) != 1 {
		t.Fatalf("idle=%v err=%v", idle, err)
	}
	removed, err := m.ReclaimDockerSandboxes(context.Background(), nil)
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	m.DiscardRunContainer(context.Background(), filepath.Base(workspace))
}

func TestSandboxTerminalCommandsAcrossDrivers(t *testing.T) {
	workspace := t.TempDir()
	local := &localSandbox{id: "local", workspace: workspace, environment: map[string]string{"A": "1"}}
	cmd, home, err := sandboxTerminalCommand(context.Background(), local)
	if err != nil || cmd.Dir != workspace || home == "" {
		t.Fatalf("local cmd=%+v home=%q err=%v", cmd, home, err)
	}
	_ = removeTerminalHome(home)
	if _, _, err := sandboxTerminalCommand(context.Background(), nil); err == nil {
		t.Fatal("nil sandbox accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := sandboxTerminalCommand(ctx, local); err == nil {
		t.Fatal("canceled terminal accepted")
	}
	bin := filepath.Join(t.TempDir(), "bwrap")
	_ = os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	process := &processSandbox{id: "process", workspace: workspace, driver: "bwrap", binary: bin}
	if cmd, home, err = sandboxTerminalCommand(context.Background(), process); err != nil || cmd == nil || home == "" {
		t.Fatalf("process cmd=%+v home=%q err=%v", cmd, home, err)
	}
	_ = removeTerminalHome(home)
	cvRInstallFakeDocker(t, workspace)
	docker := &dockerSandbox{id: "docker", name: "box", workspace: workspace, started: true}
	if cmd, home, err = sandboxTerminalCommand(context.Background(), docker); err != nil || cmd == nil || home == "" {
		t.Fatalf("docker cmd=%+v home=%q err=%v", cmd, home, err)
	}
	sandboxTerminalCleanup(docker, home)
	_ = removeTerminalHome(home)
	managed := &managedSandbox{Sandbox: local, workspace: workspace, credentials: RunCredentials{GitHTTPCredentials: testHTTPSCredentials("token")}, slots: make(chan struct{}, 1)}
	if cmd, home, err = sandboxTerminalCommand(context.Background(), managed); err != nil || cmd == nil || home == "" {
		t.Fatalf("managed cmd=%+v home=%q err=%v", cmd, home, err)
	}
	_ = removeTerminalHome(home)
}

func TestWorkspacePreparationReusableSimple(t *testing.T) {
	workflow := domain.WorkflowDefinition{}
	state := WorkspacePreparationStatus{Status: "ready", Environment: "epoch"}
	if !WorkspacePreparationReusable(state, workflow, nil, "epoch") {
		t.Fatal("empty ready preparation not reusable")
	}
	state.Status = "failed"
	if WorkspacePreparationReusable(state, workflow, nil, "epoch") {
		t.Fatal("failed preparation reusable")
	}
	state.Status = "ready"
	if WorkspacePreparationReusable(state, workflow, nil, "other") {
		t.Fatal("wrong environment reusable")
	}
}
