package runtime

import (
	"agentflow/internal/domain"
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

// Serialized ACP requests cannot launch the generic process path. Only the
// Runner entry point may install a locally bound workspace launcher.
func TestConversationGrokWorkspaceRequiresLocalLauncher(t *testing.T) {
	ctx := t.Context()
	pool := &ConversationProcessPool{}
	root := t.TempDir()
	workspace := t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello"}
	if _, err := pool.Handle(ctx, root, workspace, nil, ConversationProcessRequest{Operation: "start", GrokWorkspace: &turn}, nil); err == nil {
		t.Fatal("untrusted typed ACP request bypassed Runner")
	}
	start, err := pool.StartGrokWorkspace(ctx, root, workspace, "", turn, func(_ context.Context, scoped GrokWorkspaceTurn, sink EventSink) error {
		if scoped.SessionID == turn.SessionID {
			t.Error("ACP native ID not scoped to authorized chat")
		}
		sink(domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: "fixture ACP output"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(conversationPoll(t, pool, ctx, root, start.ID), "fixture ACP output") {
		t.Fatal("ACP output did not reach pool")
	}
}

func TestConversationGrokWorkspaceDoesNotPublishUncertainResult(t *testing.T) {
	pool := &ConversationProcessPool{}
	root, workspace := t.TempDir(), t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello"}
	start, err := pool.StartGrokWorkspace(t.Context(), root, workspace, "", turn, func(ctx context.Context, turn GrokWorkspaceTurn, sink EventSink) error {
		stream := &ClaudeStream{}
		for _, line := range stream.Result("unverified success", false) {
			sink(domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: line})
		}
		return ErrACPTerminalCleanup
	})
	if err != nil {
		t.Fatal(err)
	}
	for {
		result, err := pool.Handle(t.Context(), root, workspace, nil, ConversationProcessRequest{Operation: "poll", ID: start.ID}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range result.Events {
			if conversationStdoutTerminal(ev.Message) {
				t.Fatal("uncertain result escaped before lease cleanup")
			}
		}
		if result.Done {
			if result.Error == "" {
				t.Fatal("missing fatal cleanup error")
			}
			return
		}
	}
}

func TestConversationGrokWorkspaceMissingSessionIsTyped(t *testing.T) {
	pool := &ConversationProcessPool{}
	root, workspace := t.TempDir(), t.TempDir()
	turn := GrokWorkspaceTurn{Model: "grok-4.7", SessionID: grokTestSession, Prompt: "hello", Resume: true}
	start, err := pool.StartGrokWorkspace(t.Context(), root, workspace, "", turn, func(context.Context, GrokWorkspaceTurn, EventSink) error { return ErrGrokACPSessionMissing })
	if err != nil {
		t.Fatal(err)
	}
	for {
		result, err := pool.Handle(t.Context(), root, workspace, nil, ConversationProcessRequest{Operation: "poll", ID: start.ID}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result.Done {
			if result.ErrorCode != domain.WorkspaceErrorGrokACPSessionMissing {
				t.Fatalf("error code=%q", result.ErrorCode)
			}
			return
		}
	}
}
