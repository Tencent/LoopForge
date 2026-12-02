package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A Codex invocation that carries a live Git binding hands the binding to its
// tool shells by name, and the helper still answers a credential request while
// no token travels in the command line.
func TestBindGitKeepsTheCodexToolShellBinding(t *testing.T) {
	probe := exec.Command("git", "config", "--get", "fixture.probe")
	probe.Env = append(os.Environ(), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=fixture.probe", "GIT_CONFIG_VALUE_0=1")
	if out, err := probe.Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("Git >= 2.31 with GIT_CONFIG_COUNT is required; old runner setup cannot exercise credential fill")
	}
	workspace := t.TempDir()
	fakeCodex := filepath.Join(t.TempDir(), "codex")
	script := strings.Join([]string{
		"#!/bin/sh",
		`printf 'argv:%s\n' "$*"`,
		`printf 'helper:%s\n' "$GIT_CONFIG_VALUE_1"`,
		`printf 'gateway:%s\n' "$AGENTFLOW_SESSION_GATEWAY"`,
		`printf 'protocol=https\nhost=github.com\n\n' | GIT_TERMINAL_PROMPT=0 git credential fill`,
		"",
	}, "\n")
	if err := os.WriteFile(fakeCodex, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	command := CommandSpec{
		Provider: "codex",
		Argv: []string{
			fakeCodex, "exec",
			"-c", `shell_environment_policy.inherit="core"`,
			"prompt",
		},
		CredentialBindings: []CredentialBinding{BindGit},
	}
	out, err := ExecuteLocalCommand(context.Background(), workspace, command,
		RunCredentials{GitHTTPCredentials: testHTTPSCredentials("codex-shell-token")}, nil)
	if err != nil {
		t.Fatalf("command: %v (%s)", err, out)
	}
	for _, want := range []string{
		// The tool shell can read GIT_CONFIG_* and the turn relay.
		`include_only=["AGENTFLOW_GIT_HOSTS","AGENTFLOW_SESSION_GATEWAY"`,
		`"GIT_CONFIG_COUNT"`,
		`"GIT_CONFIG_VALUE_1"`,
		"helper:",
		// The output is redacted with the same snapshot the helper answered from.
		"password=[redacted]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, `inherit="core"`) {
		t.Fatalf("the tool shell kept the core default: %s", out)
	}
	if strings.Contains(out, "codex-shell-token") {
		t.Fatalf("the token reached the tool shell:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "argv:") && strings.Contains(line, "codex-shell-token") {
			t.Fatalf("the token reached the command line: %s", line)
		}
		if strings.HasPrefix(line, "gateway:") && !strings.Contains(line, "/internal/agent-tools/") {
			t.Fatalf("no session relay was bound: %s", line)
		}
		if strings.HasPrefix(line, "helper:") && !strings.Contains(line, "agentflow-helper") {
			t.Fatalf("the helper is not the workspace one: %s", line)
		}
	}
}
