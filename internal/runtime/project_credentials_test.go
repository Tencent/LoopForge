package runtime

import (
	"context"
	"encoding/json"
	"os"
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
	if _, err := projectCommandEnvironment(ctx, command, nil); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("empty command binding did not reserve its name: %v", err)
	}
	profile := map[string]string{"fixture_setting": ""}
	if _, err := projectCommandEnvironment(ctx, CommandSpec{}, profile); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("case variant of a sandbox setting did not reserve its name: %v", err)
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
