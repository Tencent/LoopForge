package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestGrokAccountProbeDoesNotUseHostCredentials(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XAI_API_KEY", "fixture-not-to-be-forwarded")
	t.Setenv("GROK_HOME", filepath.Join(home, "unrelated-profile"))
	profile := filepath.Join(home, ".loopforge-grok-account")
	if err := os.MkdirAll(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	script := `#!/bin/sh
set -eu
test -z "${XAI_API_KEY:-}"
test "$GROK_HOME" = "$HOME/.grok"
test "$HOME" != "$PWD"
case "$1" in
  whoami)
    echo '{"isAuthenticated":true,"status":"authenticated","message":"fixture-private-account-information"}'
    ;;
  models)
    printf "%s\n" "You are logged in with cursor.com." "" "Default model: grok-4.7" "" "Available models:" "  * grok-4.7 (default)"
    ;;
  *)
    test "$1" = "--permission-mode"
    test "$2" = "dontAsk"
    case "$*" in *"--disallowed-tools"*"--deny *"*"--max-turns 1"*"--model grok-4.7"*) ;; *) exit 2;; esac
    sid=; prompt=
    while [ "$#" -gt 0 ]; do
      case "$1" in --session-id) shift; sid="$1";; --prompt-file) shift; prompt="$1";; esac
      shift
    done
    test "$(cat "$prompt")" = "Respond with exactly LOOPFORGE_OK. Do not use tools."
    printf '{"type":"system","subtype":"init","apiKeySource":"oauth","session_id":"%s","model":"grok-4.7","permissionMode":"dontAsk","tools":[],"mcp_servers":[]}\n' "$sid"
    printf '{"type":"result","subtype":"success","session_id":"%s","is_error":false,"result":"LOOPFORGE_OK"}\n' "$sid"
    ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{runtimes: []domain.RunnerRuntime{{Provider: "grok", BinaryPath: bin, Status: domain.RuntimeStatusDisabled, Capabilities: []string{"detected_only", "grok_account_probe", "grok_model_catalog"}}}}
	for _, action := range []string{"status", "test", "models"} {
		res := d.readRunnerWorkspace(t.Context(), domain.RunnerWorkspaceRequest{Operation: "grok_account_probe", Query: action})
		if res.Status != 200 {
			t.Fatalf("%s returned %d: %s", action, res.Status, res.Error)
		}
		var got struct{ Authenticated, ModelVerified bool }
		if err := json.Unmarshal(res.Payload, &got); err != nil {
			t.Fatal(err)
		}
		if !got.Authenticated || got.ModelVerified != (action == "test") {
			t.Fatalf("%s returned %+v", action, got)
		}
		if action == "models" {
			if string(res.Payload) != `{"authenticated":true,"modelVerified":false,"models":["grok-4.7"],"defaultModel":"grok-4.7"}` {
				t.Fatalf("unexpected model response: %s", res.Payload)
			}
		} else if string(res.Payload) != (`{"authenticated":true,"modelVerified":` + map[bool]string{true: "true", false: "false"}[action == "test"] + `}`) {
			t.Fatalf("unexpected response shape: %s", res.Payload)
		}
	}
}

func TestGrokAccountProbeRejectsUnapprovedOperation(t *testing.T) {
	d := &Daemon{}
	res := d.readRunnerWorkspace(t.Context(), domain.RunnerWorkspaceRequest{Operation: "grok_account_probe", Query: "shell"})
	if res.Status != 400 {
		t.Fatalf("unexpected status %d", res.Status)
	}
}

func TestGrokAccountModelListRejectsMalformedOrUnrelatedOutput(t *testing.T) {
	for _, output := range []string{
		"Default model: grok-4.7\nAvailable models:\n* grok-4.7\n* grok-4.7",
		"Default model: grok-4.7\nAvailable models:\n* other (default)",
		"Default model: grok-4.7\nAvailable models:\n* grok-4.7\nprivate account details",
		"Default model: grok-4.7\n* grok-4.7",
		"Default model: grok-4.7\nAvailable models:\n* <script>",
	} {
		if models, def := parseGrokAccountModels([]byte(output)); len(models) != 0 || def != "" {
			t.Fatal("invalid model list accepted")
		}
	}
}
