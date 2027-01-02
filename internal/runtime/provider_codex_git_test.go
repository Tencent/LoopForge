package runtime

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// codexPolicyValues returns every value of one Codex -c key in argv order.
func codexPolicyValues(argv []string, key string) []string {
	values := []string{}
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == "-c" || argv[i] == "--config" {
			if name, value, ok := strings.Cut(argv[i+1], "="); ok && name == key {
				values = append(values, value)
			}
		}
	}
	return values
}

// codexPolicyNames decodes shell_environment_policy.include_only from argv.
func codexPolicyNames(t *testing.T, argv []string) []string {
	t.Helper()
	values := codexPolicyValues(argv, "shell_environment_policy.include_only")
	if len(values) != 1 {
		t.Fatalf("include_only args = %v, want exactly one", values)
	}
	var names []string
	if err := json.Unmarshal([]byte(values[0]), &names); err != nil {
		t.Fatalf("include_only %q: %v", values[0], err)
	}
	return names
}

// A live Git binding reaches Codex tool shells by name: the credential helper
// entries, the turn relay and the workspace boundaries, and nothing else.
func TestWithCodexGitShellEnvBindsTheGitBinding(t *testing.T) {
	argv := []string{
		"codex", "exec", "-c", `shell_environment_policy.inherit="core"`,
		"-c", `model="fixture"`, "prompt",
	}
	environment := map[string]string{
		SessionGatewayEnv:       "http://127.0.0.1:9/internal/agent-tools/session-token-value/mcp",
		GitHostsEnv:             "git.example.org=gitlab",
		"GIT_CONFIG_COUNT":      "2",
		"GIT_CONFIG_KEY_0":      "credential.helper",
		"GIT_CONFIG_VALUE_0":    "",
		"GIT_CONFIG_KEY_1":      "credential.helper",
		"GIT_CONFIG_VALUE_1":    "!'/opt/agentflow-helper' git-credential",
		"GIT_TERMINAL_PROMPT":   "0",
		"GIT_EXEC_PATH":         "/opt/git/exec",
		"GH_CONFIG_DIR":         "/workspace/.agentflow/runtime/gh-config",
		"AGENTFLOW_GIT_TOKEN":   "git-token-must-not-leak",
		"OPENAI_API_KEY":        "api-key-must-not-leak",
		"GIT_CONFIG_PARAMETERS": "'credential.helper=!leak-parameters'",
	}
	got := withCodexGitShellEnv(argv, environment)

	inherit := codexPolicyValues(got, "shell_environment_policy.inherit")
	if !reflect.DeepEqual(inherit, []string{`"all"`}) {
		t.Fatalf("inherit = %v, want exactly one all: %v", inherit, got)
	}
	if slices.Contains(got, `shell_environment_policy.inherit="core"`) {
		t.Fatalf("the core default survived: %v", got)
	}
	// GIT_CONFIG_KEY_* matches Codex's built-in *KEY* exclusion.
	if ignore := codexPolicyValues(got, "shell_environment_policy.ignore_default_excludes"); !reflect.DeepEqual(ignore, []string{"true"}) {
		t.Fatalf("ignore_default_excludes = %v, want true", ignore)
	}
	names := codexPolicyNames(t, got)
	for _, want := range []string{
		// Codex's own core set, now explicit.
		"PATH", "HOME", "USER", "SHELL", "TMPDIR", "LANG",
		// The binding a tool shell needs to answer Git.
		SessionGatewayEnv, GitHostsEnv, "GIT_TERMINAL_PROMPT",
		"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0",
		"GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_1",
		"GIT_EXEC_PATH", "GH_CONFIG_DIR",
	} {
		if !slices.Contains(names, want) {
			t.Fatalf("include_only lacks %s: %v", want, names)
		}
	}
	for _, unwanted := range []string{
		"AGENTFLOW_GIT_TOKEN", "OPENAI_API_KEY", "GIT_CONFIG_PARAMETERS",
		"GIT_ASKPASS", "SSH_ASKPASS",
	} {
		if slices.Contains(names, unwanted) {
			t.Fatalf("include_only exposes %s: %v", unwanted, names)
		}
	}
	joined := strings.Join(got, "\x00")
	for _, secret := range []string{"must-not-leak", "session-token-value", "leak-parameters"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("a value reached argv (%s): %v", secret, got)
		}
	}
	if got[len(got)-1] != "prompt" || !slices.Contains(got, `model="fixture"`) {
		t.Fatalf("argv was reordered: %v", got)
	}
}

// Without a live binding an ordinary Codex invocation keeps Codex's default.
func TestWithCodexGitShellEnvLeavesUnboundCodexAlone(t *testing.T) {
	argv := []string{"codex", "exec", "-c", `shell_environment_policy.inherit="core"`, "prompt"}
	for _, environment := range []map[string]string{
		nil,
		{GitHostsEnv: "git.example.org=gitlab"},
		{SessionGatewayEnv: "http://127.0.0.1:9/internal/agent-tools/token/mcp"},
		{"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "credential.helper"},
	} {
		if got := withCodexGitShellEnv(argv, environment); !reflect.DeepEqual(got, argv) {
			t.Fatalf("environment %v changed argv: %v", environment, got)
		}
	}
	if got := withCodexGitShellEnv([]string{"codex"}, map[string]string{SessionGatewayEnv: "x", GitHostsEnv: "y"}); !reflect.DeepEqual(got, []string{"codex"}) {
		t.Fatalf("short argv changed: %v", got)
	}
}

// Per-entry names follow GIT_CONFIG_COUNT; a malformed or oversized count
// leaves them out instead of exposing arbitrary variables.
func TestWithCodexGitShellEnvBoundsTheConfigEntries(t *testing.T) {
	argv := []string{"codex", "exec", "-c", `shell_environment_policy.inherit="core"`, "prompt"}
	environment := map[string]string{
		SessionGatewayEnv:   "http://127.0.0.1:9/internal/agent-tools/token/mcp",
		GitHostsEnv:         "git.example.org=gitlab",
		"GIT_CONFIG_COUNT":  "99",
		"GIT_CONFIG_KEY_98": "credential.helper",
		"GIT_CONFIG_KEY_0":  "credential.helper",
	}
	got := withCodexGitShellEnv(argv, environment)
	names := codexPolicyNames(t, got)
	if !slices.Contains(names, SessionGatewayEnv) {
		t.Fatalf("binding names are missing: %v", names)
	}
	for _, unwanted := range []string{"GIT_CONFIG_KEY_0", "GIT_CONFIG_KEY_98"} {
		if slices.Contains(names, unwanted) {
			t.Fatalf("an out-of-range count exposed %s: %v", unwanted, names)
		}
	}
	if inherited := codexPolicyValues(got, "shell_environment_policy.inherit"); !reflect.DeepEqual(inherited, []string{`"all"`}) {
		t.Fatalf("inherit = %v", inherited)
	}
	environment["GIT_CONFIG_COUNT"] = "not-a-number"
	if names := codexPolicyNames(t, withCodexGitShellEnv(argv, environment)); slices.Contains(names, "GIT_CONFIG_KEY_0") {
		t.Fatalf("a malformed count exposed entries: %v", names)
	}
}
