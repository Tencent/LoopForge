package runner

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/runtime"
)

func policyNames(t *testing.T, argv []string) []string {
	t.Helper()
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] != "-c" || !strings.HasPrefix(argv[i+1], "shell_environment_policy.include_only=") {
			continue
		}
		raw := strings.TrimPrefix(argv[i+1], "shell_environment_policy.include_only=")
		var names []string
		if err := json.Unmarshal([]byte(raw), &names); err != nil {
			t.Fatalf("include_only=%q: %v", raw, err)
		}
		return names
	}
	t.Fatal("Codex policy did not include include_only")
	return nil
}

func TestDaemonCodexGitPolicyMixedBinding(t *testing.T) {
	command := runtime.WithCommandEnvironment(runtime.CommandSpec{
		Provider:           "codex",
		Argv:               []string{"codex", "exec", "-c", `shell_environment_policy.inherit="core"`, "prompt"},
		CredentialBindings: []runtime.CredentialBinding{runtime.BindGit},
	}, map[string]string{
		runtime.SessionGatewayEnv: "http://127.0.0.1/internal/agent-tools/session/mcp",
		runtime.GitHostsEnv:       "github.com=github",
		"GIT_ALLOW_PROTOCOL":      "https:ssh",
		"GIT_SSH_COMMAND":         "ssh -oBatchMode=yes",
		"GIT_SSH_VARIANT":         "ssh",
		"GIT_CONFIG_COUNT":        "2",
		"GIT_CONFIG_KEY_0":        "credential.helper",
		"GIT_CONFIG_VALUE_0":      "",
		"GIT_CONFIG_KEY_1":        "credential.helper",
		"GIT_CONFIG_VALUE_1":      "!agentflow-helper git-credential",
	})
	command = applyCodexGitGitShellPolicy(command)
	names := policyNames(t, command.Argv)
	for _, want := range []string{runtime.GitHostsEnv, runtime.SessionGatewayEnv, "GIT_ALLOW_PROTOCOL", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_1"} {
		if !slices.Contains(names, want) {
			t.Fatalf("mixed policy lacks %s: %v", want, names)
		}
	}
	if slices.Contains(command.Argv, `shell_environment_policy.inherit="core"`) {
		t.Fatalf("daemon path kept core policy: %v", command.Argv)
	}
}

func TestDaemonCodexGitPolicySSHOnlyDoesNotSkip(t *testing.T) {
	command := runtime.WithCommandEnvironment(runtime.CommandSpec{
		Provider:           "codex",
		Argv:               []string{"codex", "exec", "-c", `shell_environment_policy.inherit="core"`, "prompt"},
		CredentialBindings: []runtime.CredentialBinding{runtime.BindGit},
	}, map[string]string{
		"GIT_ALLOW_PROTOCOL": "ssh",
		"GIT_SSH_COMMAND":    "ssh -oBatchMode=yes",
		"GIT_SSH_VARIANT":    "ssh",
	})
	command = applyCodexGitGitShellPolicy(command)
	names := policyNames(t, command.Argv)
	for _, want := range []string{"GIT_ALLOW_PROTOCOL", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT"} {
		if !slices.Contains(names, want) {
			t.Fatalf("SSH-only policy lacks %s: %v", want, names)
		}
	}
	if slices.Contains(names, runtime.SessionGatewayEnv) || slices.Contains(names, runtime.GitHostsEnv) {
		t.Fatalf("SSH-only policy exposed HTTP-only names: %v", names)
	}
}
