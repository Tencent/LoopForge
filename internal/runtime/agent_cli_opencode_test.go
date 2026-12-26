package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestOpenCodeVariantFollowsExecutingBinary(t *testing.T) {
	for _, tc := range []struct {
		name, version, effort, model string
		variant                      bool
	}{
		{"v1", "1.19.6", "high", "agentflow/fixture-model", true},
		{"v2", "opencode v2.4.4", "high", "agentflow/fixture-model#high", false},
		{"unknown", "no version", "high", "agentflow/fixture-model", true},
		{"no effort", "opencode v2.4.4", "", "agentflow/fixture-model", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			versionMarker := filepath.Join(workspace, "version-probe")
			binary := filepath.Join(workspace, "opencode")
			script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = --version ]; then
  test -z "$AGENTFLOW_CLI_API_KEY" && test "$HOME" = "$TMPDIR" && test . -ef "$HOME" || exit 8
  touch %q
  printf '%%s\n' %q
  exit 0
fi
test "$AGENTFLOW_CLI_API_KEY" = fixture-key || exit 9
printf '%%s\n' "$@"
`, versionMarker, tc.version)
			if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}

			command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{
				Binary: binary, Model: "fixture-model", Effort: tc.effort, Resume: "ses_fixture",
				Prompt: "--variant", ImagePaths: []string{"file.png"},
			}).WithPrivateHomeDir(filepath.Join(workspace, "home"))
			command.CredentialBindings = []CredentialBinding{BindAgentCLI}
			credentials := RunCredentials{AgentCLI: map[string]ProviderCredential{
				AgentCLIOpenCode: {APIKey: "fixture-key", BaseURL: "https://example.test"},
			}}
			output, err := ExecuteLocalCommand(t.Context(), workspace, command, credentials, nil)
			if err != nil {
				t.Fatalf("execute: %v: %s", err, output)
			}
			want := []string{"run", "--format", "json", "--thinking", "-m", tc.model, "-s", "ses_fixture"}
			if tc.variant {
				want = append(want, "--variant", tc.effort)
			}
			want = append(want, "--file", "file.png", "--", "--variant")
			if got := strings.Split(strings.TrimSpace(output), "\n"); !slices.Equal(got, want) {
				t.Fatalf("argv = %q, want %q", got, want)
			}
			// Every run resolves the version: the V2 document conversion needs
			// it even when no effort is requested.
			_, err = os.Stat(versionMarker)
			if err != nil {
				t.Fatalf("version not probed for effort %q: %v", tc.effort, err)
			}
		})
	}
}

func TestDockerOpenCodeVariantProbesCommandPath(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "docker-args")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OPENCODE_TEST_DOCKER_ARGS", log)
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(`#!/bin/sh
printf '%s\n' "$@" > "$OPENCODE_TEST_DOCKER_ARGS"
printf 'opencode v2.4.4\n'
`), 0700); err != nil {
		t.Fatal(err)
	}
	sandbox := &dockerSandbox{name: "loopforge-opencode-test", profile: domain.SandboxProfile{
		Environment: map[string]string{"PATH": "/image/bin", "SECRET_FIXTURE": "profile-secret"},
	}}
	command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{Binary: "/mounted/opencode", Model: "fixture", Effort: "high"})
	command.WorkingDir = "/conversation/ws"
	command.environment = map[string]string{"PATH": "/selected/bin", agentCLIKeyEnv: "fixture-key"}
	var err error
	command, err = prepareOpenCodeCommand(command, "", func() string { return sandbox.openCodeVersion(t.Context(), command, "/fallback/bin") })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(command.Argv, "agentflow/fixture#high") || slices.Contains(command.Argv, "--variant") {
		t.Fatalf("argv = %q", command.Argv)
	}
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{"PATH=/selected/bin", "AGENTFLOW_RUNTIME_CLI_PATH=/fallback/bin", "loopforge-opencode-test", "/conversation/ws", "/mounted/opencode"} {
		if !strings.Contains(string(args), wanted+"\n") {
			t.Errorf("probe missing %q\n%s", wanted, args)
		}
	}
	if strings.Contains(string(args), "fixture-key") || strings.Contains(string(args), "profile-secret") {
		t.Fatalf("probe joined credentials into Docker arguments:\n%s", args)
	}
}

func TestOpenCodeV2ConversationKeepsApprovalEvenWithoutVariant(t *testing.T) {
	for _, version := range []string{"1.19.6", "2.4.4"} {
		t.Run(version, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "home"), 0700); err != nil {
				t.Fatal(err)
			}
			command := AgentCLICommand(AgentCLIOpenCode, AgentCLICommandOptions{Model: "fixture", Prompt: "reply", Chat: true})
			original, err := InstallConversationApproval(root, AgentCLIOpenCode, command)
			if err != nil {
				t.Fatal(err)
			}
			command, err = prepareOpenCodeCommand(original, "", func() string { return version })
			if err != nil {
				t.Fatal(err)
			}
			if version == "2.4.4" {
				if !slices.Contains(command.Argv, "--standalone") || command.environment[openCodeApprovalVersionEnv] != "2" {
					t.Fatalf("V2 must start with fresh server and V2 approval hook: %q %q", command.Argv, command.environment)
				}
			} else if !slices.Equal(command.Argv, original.Argv) || command.environment[openCodeApprovalVersionEnv] != "1" {
				t.Fatalf("V1 turn changed: %q %q", command.Argv, command.environment)
			}
			if !slices.Contains(command.Argv, "agentflow/fixture") || slices.Contains(command.Argv, "--variant") {
				t.Fatalf("unexpected variant: %q", command.Argv)
			}
		})
	}
}
