package runtime

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

func TestProjectCredentialsReserveRuntimeSettings(t *testing.T) {
	reserved := slices.Concat(workspaceGitSecretEnvironment, agentCLIHostEnv, []string{
		"ANTHROPIC_BASE_URL", "CODEBUDDY_BASE_URL", "OPENAI_BASE_URL", "HTTPS_PROXY", "GIT_SSH_COMMAND", "PATH",
	})
	for _, name := range reserved {
		for _, spelling := range []string{name, strings.ToLower(name)} {
			if err := domain.ValidateProjectCredentialVariable(spelling); err == nil {
				t.Errorf("platform setting %s can be saved as a project credential", spelling)
			}
		}
	}
	for _, name := range []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "SERVICE_API_KEY", "PROJECT_GITHUB_TOKEN"} {
		if err := domain.ValidateProjectCredentialVariable(name); err != nil {
			t.Errorf("project variable %s is rejected: %v", name, err)
		}
	}
}

func TestProjectCredentialEnvironmentRejectsOccupiedNames(t *testing.T) {
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"FIXTURE_SETTING": "fixture-value"})
	command := CommandSpec{environment: map[string]string{"FIXTURE_SETTING": ""}}
	if _, err := sandboxCommandEnvironment(ctx, command, nil); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("empty command binding did not reserve its name: %v", err)
	}
	profile := map[string]string{"fixture_setting": ""}
	if _, err := sandboxCommandEnvironment(ctx, CommandSpec{}, profile); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("case variant of a sandbox setting did not reserve its name: %v", err)
	}
}

func TestCodexProjectCredentialShellEnvironment(t *testing.T) {
	const secret = "fixture-project-credential"
	argv := []string{"codex", "exec", "-c", codexCoreShellEnvironment,
		"-c", `shell_environment_policy.set.ZDOTDIR="/isolation"`, "resume", "session", "prompt"}
	command := CommandSpec{Provider: "codex", Argv: argv, environment: map[string]string{"CODEX_API_KEY": "fixture-model-credential"}}
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PROJECT_TEST_TOKEN": secret, "PROJECT_TEST_SETTING": "fixture-setting"})
	bound, err := sandboxCommandEnvironment(ctx, command, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !containsArgPair(bound.Argv, "-c", `shell_environment_policy.inherit="all"`) || slices.Contains(bound.Argv, codexCoreShellEnvironment) {
		t.Fatalf("Codex shell inheritance = %q", bound.Argv)
	}
	expected := `shell_environment_policy.include_only=["HOME","LANG","LC_ALL","LC_CTYPE","LOGNAME","PATH","PROJECT_TEST_SETTING","PROJECT_TEST_TOKEN","SHELL","TEMP","TMP","TMPDIR","USER","ZDOTDIR"]`
	if !containsArgPair(bound.Argv, "-c", expected) || !slices.Equal(bound.Argv[len(bound.Argv)-3:], argv[len(argv)-3:]) {
		t.Fatalf("Codex allowlist or resume arguments changed: %q", bound.Argv)
	}
	if strings.Contains(strings.Join(bound.Argv, " "), secret) || !slices.Contains(argv, codexCoreShellEnvironment) {
		t.Fatal("credential value was copied into argv or original argv was modified")
	}

	unbound, err := sandboxCommandEnvironment(t.Context(), command, nil)
	if err != nil || !slices.Equal(unbound.Argv, argv) {
		t.Fatalf("command without project bindings changed: %q, %v", unbound.Argv, err)
	}
	for _, policyArgs := range [][]string{
		{"-c", `shell_environment_policy.filters={PATH = "include"}`},
		{`--config=shell_environment_policy.include_only=["PATH"]`},
		{"-c", `shell_environment_policy.include_only=["PATH"]`},
	} {
		withPolicy := append([]string{"codex", "exec"}, policyArgs...)
		withPolicy = append(withPolicy, "-c", codexCoreShellEnvironment, "prompt")
		command.Argv = withPolicy
		got, err := sandboxCommandEnvironment(ctx, command, nil)
		if err != nil || !slices.Equal(got.Argv, withPolicy) {
			t.Fatalf("executor's explicit shell policy was replaced: %q, %v", got.Argv, err)
		}
		// Exec must keep the same promise when it applies the whole command.
		withExecutorPolicy := CommandSpec{Provider: "codex", Argv: withPolicy}
		applied, err := sandboxCommandEnvironment(ctx, withExecutorPolicy, nil)
		if err != nil || !slices.Equal(applied.Argv, withPolicy) {
			t.Fatalf("executor's explicit shell policy was replaced by Exec: %q, %v", applied.Argv, err)
		}
	}

	chat := CommandSpec{Provider: "codex", Argv: []string{"codex", "app-server", "--stdio"}}
	bound, err = sandboxCommandEnvironment(ctx, chat, nil)
	if err != nil || !slices.Equal(bound.Argv, chat.Argv) || bound.projectCredentialEnv["PROJECT_TEST_TOKEN"] != secret {
		t.Fatalf("workspace conversation did not keep its shell policy: %q, %v", bound.Argv, err)
	}
}

func TestCodexGitShellEnvironment(t *testing.T) {
	const gateway = "http://127.0.0.1/internal/agent-tools/fixture-session/mcp"
	const helper = "!agentflow-helper git-credential"
	command := CommandSpec{
		Provider:           "codex",
		Argv:               []string{"codex", "exec", "-c", codexCoreShellEnvironment, "prompt"},
		CredentialBindings: []CredentialBinding{BindGit},
		environment: map[string]string{
			SessionGatewayEnv:            gateway,
			GitHostsEnv:                  "http://git.example.invalid=other",
			workspaceGitBinsEnv:          dockerGitToolsMount + "/" + workspaceGitHTTPBin + ":" + dockerGitToolsMount + "/bin",
			workspaceGitHTTPSystemGitEnv: "",
			"GIT_TERMINAL_PROMPT":        "0",
			"GIT_CONFIG_KEY_9":           "unbound-config",
			"CODEX_API_KEY":              "fixture-model-credential",
			"AGENTFLOW_GIT_TOKEN":        "fixture-raw-git-token",
		},
	}
	setGitCredentialHelper(command.environment, helper)
	const gitNames = `"AGENTFLOW_GIT_HOSTS","AGENTFLOW_GIT_HTTP_SYSTEM_GIT","AGENTFLOW_SESSION_GATEWAY","AGENTFLOW_WORKSPACE_GIT_BINS","GIT_CONFIG_COUNT","GIT_CONFIG_KEY_0","GIT_CONFIG_KEY_1","GIT_CONFIG_PARAMETERS","GIT_CONFIG_VALUE_0","GIT_CONFIG_VALUE_1","GIT_EXEC_PATH","GIT_TERMINAL_PROMPT"`
	const coreBeforePath = `"HOME","LANG","LC_ALL","LC_CTYPE","LOGNAME","PATH"`
	const coreAfterPath = `"SHELL","TEMP","TMP","TMPDIR","USER"`
	for _, tc := range []struct {
		name        string
		projectEnv  map[string]string
		projectList string
	}{
		{name: "Git only"},
		{name: "Git and project", projectEnv: map[string]string{"PROJECT_TEST_TOKEN": "fixture-project-value"}, projectList: `,"PROJECT_TEST_TOKEN"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithProjectCredentialEnv(t.Context(), tc.projectEnv)
			got, err := sandboxCommandEnvironment(ctx, command, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := `shell_environment_policy.include_only=[` + gitNames + "," + coreBeforePath + tc.projectList + "," + coreAfterPath + "]"
			if !containsArgPair(got.Argv, "-c", want) || !containsArgPair(got.Argv, "-c", `shell_environment_policy.inherit="all"`) {
				t.Fatalf("Codex Git binding was not included in the Shell policy: %q", got.Argv)
			}
			for _, value := range []string{gateway, helper, "fixture-project-value", "fixture-model-credential", "fixture-raw-git-token"} {
				if strings.Contains(strings.Join(got.Argv, " "), value) {
					t.Fatal("credential value was copied to Codex arguments")
				}
			}
		})
	}
}

func TestCodexGitShellEnvironmentPreservesCommandScope(t *testing.T) {
	argv := []string{"codex", "exec", "-c", codexCoreShellEnvironment, "prompt"}
	env := map[string]string{
		"GIT_ALLOW_PROTOCOL": "https:ssh", "GIT_SSH_COMMAND": "ssh -F /tmp/fixture-config", "GIT_SSH_VARIANT": "ssh",
	}
	command := CommandSpec{Provider: "codex", Argv: argv, environment: env, CredentialBindings: []CredentialBinding{BindGit}}
	ssh := WithCodexShellCredentials(command)
	want := `shell_environment_policy.include_only=["GIT_ALLOW_PROTOCOL","GIT_SSH_COMMAND","GIT_SSH_VARIANT","HOME","LANG","LC_ALL","LC_CTYPE","LOGNAME","PATH","SHELL","TEMP","TMP","TMPDIR","USER"]`
	if !containsArgPair(ssh.Argv, "-c", want) {
		t.Fatalf("Codex SSH-only Git policy = %q", ssh.Argv)
	}
	for _, tc := range []struct {
		name    string
		command CommandSpec
	}{
		{name: "no Git binding", command: CommandSpec{Provider: "codex", Argv: argv, environment: env}},
		{name: "no Git credentials", command: CommandSpec{Provider: "codex", Argv: argv, CredentialBindings: []CredentialBinding{BindGit}}},
		{name: "isolated", command: CommandSpec{Provider: "codex", Argv: argv, environment: env, CredentialBindings: []CredentialBinding{BindGit}, NetworkIsolated: true}},
		{name: "explicit policy", command: CommandSpec{
			Provider: "codex", environment: env, CredentialBindings: []CredentialBinding{BindGit},
			Argv: []string{"codex", "exec", "-c", codexCoreShellEnvironment, "-c", `shell_environment_policy.include_only=["PATH"]`, "prompt"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := WithCodexShellCredentials(tc.command); !slices.Equal(got.Argv, tc.command.Argv) {
				t.Fatalf("Codex shell policy changed: %q", got.Argv)
			}
		})
	}
}

func TestCodexProjectCredentialShellWithCustomEndpoint(t *testing.T) {
	const baseURL = "https://gateway.example/v1"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"table replaces earlier name", []string{
			`-c=shell_environment_policy.set={INLINE_FIXTURE = 'enabled'}`,
			`-c=shell_environment_policy.set.DOTTED_FIXTURE="enabled"`,
		}},
		{"nonstring entry corrected by dotted override", []string{
			`--config=shell_environment_policy.set={INLINE_FIXTURE = 'enabled', DOTTED_FIXTURE = 1}`,
			"-c", `shell_environment_policy.set.DOTTED_FIXTURE="enabled"`,
		}},
		{"malformed table superseded", []string{
			"-c", `shell_environment_policy.set={INLINE_FIXTURE = 'old', INLINE_FIXTURE = 'duplicate'}`,
			`--config=shell_environment_policy.set={INLINE_FIXTURE = 'enabled'}`,
			`-c=shell_environment_policy.set.DOTTED_FIXTURE="enabled"`,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			argv := []string{"codex", "exec", "-c", `shell_environment_policy.set.REPLACED_FIXTURE="old"`}
			argv = append(argv, tc.args...)
			argv, err := CodexUserProviderArgv(append(argv, "-c", codexCoreShellEnvironment, "prompt"), baseURL)
			if err != nil {
				t.Fatal(err)
			}
			command := CommandSpec{Provider: "codex", Argv: argv, environment: map[string]string{"CODEX_API_KEY": "fixture-model-key"}}
			ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PROJECT_TEST_TOKEN": "fixture-project-token"})
			bound, err := sandboxCommandEnvironment(ctx, command, nil)
			if err != nil {
				t.Fatal(err)
			}
			want := `shell_environment_policy.include_only=["DOTTED_FIXTURE","HOME","INLINE_FIXTURE","LANG","LC_ALL","LC_CTYPE","LOGNAME","PATH","PROJECT_TEST_TOKEN","SHELL","TEMP","TMP","TMPDIR","USER"]`
			if !containsArgPair(bound.Argv, "-c", want) {
				t.Fatalf("Codex shell policy lost effective set variables: %q", bound.Argv)
			}
			if !containsArgPair(bound.Argv, "-c", `model_providers.agentflow_user.base_url="`+baseURL+`"`) {
				t.Fatalf("custom Codex endpoint was changed: %q", bound.Argv)
			}
		})
	}
}

func TestDeepSeekProjectCredentialShellKeys(t *testing.T) {
	command := CommandSpec{Provider: AgentCLIDeepSeek, environment: map[string]string{dshProjectCredentialKeysEnv: "INHERITED_TOKEN"}}
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PROJECT_TEST_TOKEN": "fixture-token", "PROJECT_TEST_SETTING": "fixture-setting"})
	bound, err := sandboxCommandEnvironment(ctx, command, nil)
	if err != nil || bound.environment[dshProjectCredentialKeysEnv] != "PROJECT_TEST_SETTING,PROJECT_TEST_TOKEN" {
		t.Fatalf("DeepSeek shell did not receive scoped variable names: %v", err)
	}
	unbound, err := sandboxCommandEnvironment(t.Context(), command, nil)
	if err != nil || unbound.environment[dshProjectCredentialKeysEnv] != "" {
		t.Fatalf("DeepSeek shell kept its inherited forwarding list: %v", err)
	}
}

func TestDeepSeekProjectCredentialShellModule(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required to load the headless plugin")
	}
	script := `
		import assert from 'node:assert/strict';
		const { apply } = await import(process.argv[1]);
		const shell = { execute(spec) { assert.equal(this, shell); return spec; } };
		const execute = shell.execute;
		let dispose;
		apply({ shell, on(name, fn) { assert.equal(name, 'dispose'); dispose = fn; } });
		const spec = { command: 'true', env: { TERM: 'dumb' } };
		assert.deepEqual(shell.execute(spec), {
			command: 'true', env: { PROJECT_TEST_TOKEN: 'fixture-value', TERM: 'dumb' },
		});
		assert.deepEqual(spec.env, { TERM: 'dumb' });
		dispose();
		assert.equal(shell.execute, execute);
	`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", script, dshProjectCredentialModuleURL)
	cmd.Env = []string{dshProjectCredentialKeysEnv + "=PROJECT_TEST_TOKEN", "PROJECT_TEST_TOKEN=fixture-value", "UNBOUND_TEST_TOKEN=unbound"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("DeepSeek shell plugin: %s (%v)", out, err)
	}
}

func TestLocalProjectCredentialEnvironment(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", "platform-test-key")
	sandbox := &localSandbox{id: "project-credentials", workspace: t.TempDir()}
	assertProjectCredentialProcess(t, t.Context(), sandbox)
}

func TestSandboxGitPreparationExcludesProjectCredentialEnvironment(t *testing.T) {
	workspace := t.TempDir()
	git := []byte("#!/bin/sh\n" + `test -z "${PROJECT_TEST_TOKEN+x}" && test "$GIT_TERMINAL_PROMPT" = 0 || exit 1
printf git-probe
printf diagnostic >&2
`)
	if err := os.WriteFile(filepath.Join(workspace, "git"), git, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", workspace+string(os.PathListSeparator)+os.Getenv("PATH"))
	sandbox := &localSandbox{id: "project-credentials", workspace: workspace}
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PROJECT_TEST_TOKEN": "fixture-value"})
	ctx = WithSandboxGit(ctx, sandbox, RunCredentials{})
	out, err := gitwork.RunWorkspaceCommand(ctx, workspace, gitwork.WorkspaceCommand{Args: []string{"--version"}, StdoutOnly: true})
	if err != nil || out != "git-probe" {
		t.Fatalf("Git preparation = %q, %v", out, err)
	}
}

func TestDockerProjectCredentialEnvironment(t *testing.T) {
	ctx, sandbox := dockerScriptTestSandbox(t)
	assertProjectCredentialProcess(t, ctx, sandbox)
}

func TestConversationProcessUsesProjectCredentials(t *testing.T) {
	if !NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	workspace := t.TempDir()
	binary := filepath.Join(workspace, "codebuddy")
	content := "#!/bin/sh\n" + `test -n "$CHAT_TEST_TOKEN" || exit 1
printf '{"type":"result","subtype":"success","is_error":false,"result":"%s"}\n' "$CHAT_TEST_TOKEN"
`
	if err := os.WriteFile(binary, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", binary)
	spec := &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{Driver: domain.SandboxDriverNative}}
	pool := &ConversationProcessPool{}
	const secret = "fixture-chat-value"
	started, err := pool.Handle(ctx, root, workspace, spec, ConversationProcessRequest{
		Operation: "start", Command: &ConversationCommand{
			Argv: []string{binary}, Provider: "codebuddy", ProjectCredentialEnv: map[string]string{"CHAT_TEST_TOKEN": secret},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	var after int64
	for {
		result, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "poll", ID: started.ID, After: after}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range result.Events {
			output.WriteString(event.Message)
		}
		after = result.Sequence
		if result.Done {
			if result.Error != "" {
				t.Fatalf("conversation process: %s, output %q", result.Error, output.String())
			}
			break
		}
	}
	if !strings.Contains(output.String(), `"result":"[redacted]"`) || strings.Contains(output.String(), secret) {
		t.Fatal("conversation process did not read and redact the credential")
	}
}

func TestProjectCredentialRedactorPreservesJSON(t *testing.T) {
	mask := projectCredentialRedactor(map[string]string{"CREDENTIAL": `"`, "PIN": "839265"})
	got := mask(`{"type":"result","result":"\"","pin":839265}`)
	var event map[string]string
	if err := json.Unmarshal([]byte(got), &event); err != nil || event["type"] != "result" || event["result"] != "[redacted]" || event["pin"] != "[redacted]" {
		t.Fatalf("redacted event remains valid JSON: %v", err)
	}
}

func assertProjectCredentialProcess(t *testing.T, ctx context.Context, sandbox Sandbox) {
	t.Helper()
	const secret = "fixture-private-value"
	scoped := WithProjectCredentialEnv(ctx, map[string]string{"PROJECT_TEST_TOKEN": secret})
	command := CommandSpec{Provider: "script", Argv: []string{"sh", "-c", `test -n "$PROJECT_TEST_TOKEN" && test -z "$AGENTFLOW_PROJECT_CREDENTIAL_KEY" && printf '%s\n' "$PROJECT_TEST_TOKEN"`}}
	var logs []string
	got, err := sandbox.Exec(scoped, command, func(event domain.TelemetryEvent) { logs = append(logs, event.Message) })
	if err != nil || strings.TrimSpace(got) != "[redacted]" || strings.Contains(strings.Join(logs, "\n"), secret) {
		t.Fatalf("scoped execution did not read and redact the credential: %v", err)
	}
	plain := CommandSpec{Provider: "script", Argv: []string{"sh", "-c", `test -z "${PROJECT_TEST_TOKEN+x}" && printf clean`}}
	if got, err := sandbox.Exec(ctx, plain, nil); err != nil || strings.TrimSpace(got) != "clean" {
		t.Fatalf("an unbound command inherited project credentials: %v", err)
	}
}

func TestCodexLOOPProjectCredentialShellPolicy(t *testing.T) {
	agent := domain.AgentDefinition{ID: "probe", Name: "Probe"}
	executor := domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec"}}
	const fixtureValue = "project-credential-fixture-value"
	ctx := WithProjectCredentialEnv(t.Context(), map[string]string{"PORTAL_PASSWORD": fixtureValue, "PORTAL_USER": "fixture-user"})
	sandbox := &capturingSandbox{workspace: t.TempDir(), driver: "docker", environment: map[string]string{
		"ZDOTDIR": "/private/zdot", "CODEBUDDY_API_KEY": "unused-key", "*": "invalid-filter",
	}}
	options := InvocationOptions{ResumeSessionID: "existing-session", DisableBrowser: true}
	runner := NewExecutorRunner()
	if _, err := runner.Run(ctx, sandbox, "local-probe", executor, agent, domain.AgentAssetBundle{}, "inspect", options, nil); err != nil {
		t.Fatal(err)
	}
	options.ProjectCredentialNames = []string{"PORTAL_PASSWORD", "PORTAL_USER"}
	remote, err := runner.PrepareRemote(t.TempDir(), RemoteInvocation{
		InvocationID: "remote-probe", Executor: executor, Agent: agent, Prompt: "inspect", Driver: "docker", Options: options,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		args      []string
		isolation bool
	}{{"controller", sandbox.argv, true}, {"runner", remote.Command.Argv, false}} {
		t.Run(tc.name, func(t *testing.T) {
			resume := slices.Index(tc.args, "resume")
			if resume < 0 || !slices.Equal(tc.args[resume:], []string{"resume", "existing-session", "inspect"}) {
				t.Fatal("unexpected resume command")
			}
			before := tc.args[:resume]
			if !containsArgPair(before, "-c", `shell_environment_policy.inherit="all"`) ||
				!containsArgPair(before, "-c", "shell_environment_policy.ignore_default_excludes=true") {
				t.Fatal("missing project shell policy before resume")
			}
			allowed := []string{"HOME", "LANG", "LC_ALL", "LC_CTYPE", "LOGNAME", "PATH", "PORTAL_PASSWORD", "PORTAL_USER", "SHELL", "TEMP", "TMP", "TMPDIR", "USER"}
			if tc.isolation {
				allowed = append(allowed, "ZDOTDIR")
			}
			names, _ := json.Marshal(allowed)
			if !containsArgPair(before, "-c", "shell_environment_policy.include_only="+string(names)) {
				t.Fatalf("expected only core, selected project variables and isolation settings")
			}
			for _, secret := range []string{fixtureValue, "fixture-user", "unused-key"} {
				if strings.Contains(strings.Join(tc.args, " "), secret) {
					t.Fatal("credential value found in Codex arguments")
				}
			}
		})
	}
	got := remote.Command.codexParentEnvironment([]string{"PORTAL_USER=selected", "portal_user=ambient", "CODEX_API_KEY=provider"})
	if !slices.Equal(got, []string{"PORTAL_USER=selected", "CODEX_API_KEY=provider"}) {
		t.Fatal("Codex process must retain its provider credential and only the selected spelling of a project variable")
	}

	for _, invalid := range []string{"*", "CODEX_API_KEY"} {
		if _, _, err := codexShellEnvironmentArgs(nil, []string{invalid}); err == nil {
			t.Fatalf("accepted invalid project credential name %q", invalid)
		}
	}
}
