package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConversationGrokTextUsesPoolAndRejectsRawProvider(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".loopforge-grok-account", ".grok"), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "grok")
	script := `#!/bin/sh
set -eu
sid=
while [ "$#" -gt 0 ]; do
 case "$1" in --session-id|--resume) shift; sid="$1";; esac
 shift
done
printf '{"type":"system","subtype":"init","session_id":"%s","model":"grok-4.7","apiKeySource":"oauth","permissionMode":"dontAsk","tools":[],"mcp_servers":[]}\n' "$sid"
printf '{"type":"result","subtype":"success","session_id":"%s","is_error":false,"result":"hello"}\n' "$sid"
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool := &ConversationProcessPool{}
	root := t.TempDir()
	if _, err := pool.Handle(ctx, root, "", nil, ConversationProcessRequest{Operation: "start", Command: &ConversationCommand{Provider: "grok", Argv: []string{bin}}}, nil); err == nil {
		t.Fatal("raw Grok command must not bypass the typed adapter")
	}
	turn := GrokTextTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello"}
	start, err := pool.StartGrokText(ctx, root, "", bin, turn)
	if err != nil {
		t.Fatal(err)
	}
	output := conversationPoll(t, pool, ctx, root, start.ID)
	if !strings.Contains(output, `"result":"hello"`) {
		t.Fatalf("missing text result: %s", output)
	}
	if strings.Contains(output, grokTestSession) {
		t.Fatal("native ID was not scoped to the conversation root")
	}
	turn.Resume = true
	start, err = pool.StartGrokText(ctx, root, "", bin, turn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(conversationPoll(t, pool, ctx, root, start.ID), `"result":"hello"`) {
		t.Fatal("resume lost its session")
	}
	other := t.TempDir()
	start, err = pool.StartGrokText(ctx, other, "", bin, turn)
	if err != nil {
		t.Fatal(err)
	}
	for {
		result, err := pool.Handle(ctx, other, "", nil, ConversationProcessRequest{Operation: "poll", ID: start.ID}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.Done {
			if result.Error == "" {
				t.Fatal("another conversation resumed a foreign native session")
			}
			break
		}
	}
}
