package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

const grokTestSession = "12345678-1234-4abc-8def-123456789abc"

func TestGrokTextProtocolRequiresExactOAuthModelAndNoTools(t *testing.T) {
	turn := GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello"}
	init := `{"type":"system","subtype":"init","apiKeySource":"oauth","model":"grok-4.7","session_id":"` + grokTestSession + `","permissionMode":"dontAsk","tools":[],"mcp_servers":[],"private":"not-forwarded"}`
	result := `{"type":"result","subtype":"success","session_id":"` + grokTestSession + `","is_error":false,"result":"hello"}`
	for _, tc := range []struct {
		name, stream string
		ok           bool
	}{
		{"valid", init + "\n" + `{"type":"assistant","session_id":"` + grokTestSession + `","message":{"content":[{"type":"thinking","thinking":"not-forwarded"},{"type":"text","text":"hello"}]}}` + "\n" + result, true},
		{"tools exposed", strings.Replace(init, `"tools":[]`, `"tools":["run_terminal_command"]`, 1) + "\n" + result, false},
		{"MCP exposed", strings.Replace(init, `"mcp_servers":[]`, `"mcp_servers":[{"name":"x"}]`, 1) + "\n" + result, false},
		{"missing tools metadata", strings.Replace(init, `"tools":[],`, "", 1) + "\n" + result, false},
		{"API fallback", strings.Replace(init, `"oauth"`, `"user"`, 1) + "\n" + result, false},
		{"model fallback", strings.Replace(init, "grok-4.7", "other", 1) + "\n" + result, false},
		{"permission mismatch", strings.Replace(init, "dontAsk", "bypassPermissions", 1) + "\n" + result, false},
		{"wrong session", strings.Replace(init, grokTestSession, "other", 1) + "\n" + result, false},
		{"tool call", init + "\n" + `{"type":"assistant","session_id":"` + grokTestSession + `","message":{"content":[{"type":"tool_use","name":"read_file"}]}}` + "\n" + result, false},
		{"missing terminal", init, false},
		{"duplicate terminal", init + "\n" + result + "\n" + result, false},
		{"error result", init + "\n" + strings.Replace(result, `"is_error":false`, `"is_error":true`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lines []string
			p := newGrokTextProtocol(turn, func(e domain.TelemetryEvent) { lines = append(lines, e.Message) })
			err := p.read(strings.NewReader(tc.stream))
			if err == nil {
				err = p.finish()
			}
			if (err == nil) != tc.ok {
				t.Fatalf("expected ok=%v, got %v", tc.ok, err)
			}
			if strings.Contains(strings.Join(lines, "\n"), "not-forwarded") {
				t.Fatal("private raw CLI fields forwarded")
			}
			if !tc.ok && strings.Contains(strings.Join(lines, "\n"), `"type":"result"`) {
				t.Fatal("invalid transcript emitted terminal success")
			}
		})
	}
}

func TestRunGrokTextTurnUsesPrivateProfileFixedFlagsAndPromptFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XAI_API_KEY", "fixture-not-forwarded")
	profile := filepath.Join(home, ".loopforge-grok-account")
	if err := os.MkdirAll(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	script := `#!/bin/sh
set -eu
test -z "${XAI_API_KEY:-}"
test "$HOME" = "` + profile + `"
test "$GROK_HOME" = "$HOME/.grok"
test "$PWD" != "$HOME"
case "$*" in *"--sandbox strict"*"--disallowed-tools"*"--deny *"*"--model grok-4.7"*) ;; *) exit 4;; esac
prompt=
while [ "$#" -gt 0 ]; do
 if [ "$1" = "--prompt-file" ]; then shift; prompt="$1"; fi
 shift
done
test "$(cat "$prompt")" = "hello --always-approve"
printf '%s\n' '{"type":"system","subtype":"init","apiKeySource":"oauth","model":"grok-4.7","session_id":"` + grokTestSession + `","permissionMode":"dontAsk","tools":[],"mcp_servers":[]}' '{"type":"result","subtype":"success","session_id":"` + grokTestSession + `","is_error":false,"result":"hello"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	var lines []string
	err := RunGrokTextTurn(t.Context(), bin, GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, SystemPrompt: "You are LoopForge.", Prompt: "hello --always-approve"}, func(e domain.TelemetryEvent) { lines = append(lines, e.Message) })
	if err != nil || !strings.Contains(strings.Join(lines, "\n"), `"result":"hello"`) {
		t.Fatalf("run failed: %v %v", err, lines)
	}
}

func TestRunGrokTextTurnCancelsProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".loopforge-grok-account", ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 60\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := RunGrokTextTurn(ctx, bin, GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello"}, nil)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Fatalf("cancel failed: %v", err)
	}
}

// The native journal is bound to cwd, not just the session UUID.
func TestRunGrokTextTurnKeepsWorkingDirectoryAcrossResume(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".loopforge-grok-account", ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	script := `#!/bin/sh
set -eu
case "$*" in
  *"--session-id"*) printf '%s' "$PWD" > "$HOME/test-cwd";;
  *"--resume"*) test "$PWD" = "$(cat "$HOME/test-cwd")";;
  *) exit 3;;
esac
printf '%s\n' '{"type":"system","subtype":"init","apiKeySource":"oauth","model":"grok-4.7","session_id":"` + grokTestSession + `","permissionMode":"dontAsk","tools":[],"mcp_servers":[]}' '{"type":"result","subtype":"success","session_id":"` + grokTestSession + `","is_error":false,"result":"hello"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, resume := range []bool{false, true} {
		if err := RunGrokTextTurn(t.Context(), bin, GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello", Resume: resume}, nil); err != nil {
			t.Fatalf("resume=%v: %v", resume, err)
		}
	}
}

func TestGrokTextResumeRejectsMissingOrForeignSessionDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	profile := filepath.Join(home, ".loopforge-grok-account")
	if err := os.MkdirAll(filepath.Join(profile, ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	marker := filepath.Join(home, "started")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntouch '"+marker+"'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	turn := GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello", Resume: true}
	if err := RunGrokTextTurn(t.Context(), bin, turn, nil); err == nil {
		t.Fatal("missing native session accepted")
	}
	sessionDir := filepath.Join(profile, "loopforge-text-sessions", grokTestSession)
	if err := os.Symlink(t.TempDir(), sessionDir); err != nil {
		t.Fatal(err)
	}
	if err := RunGrokTextTurn(t.Context(), bin, turn, nil); err == nil {
		t.Fatal("symlink session accepted")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("invalid session reached executable")
	}
}

func TestGrokTextTransportVersionGate(t *testing.T) {
	for _, version := range []string{"grok 2.0.6 (build)", "grok 2.1.0", "grok 3.0.0"} {
		if !GrokTextTransportSupported(version) {
			t.Errorf("supported version %q rejected", version)
		}
	}
	for _, version := range []string{"", "grok 2.0.5", "grok 1.9.99", "grok unknown", "grok 2.0.6-beta"} {
		if GrokTextTransportSupported(version) {
			t.Errorf("unverified version %q accepted", version)
		}
	}
}
