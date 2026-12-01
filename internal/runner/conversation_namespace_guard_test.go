package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestConversationRunnerRejectsLinkedTransientPrepare(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	parent := filepath.Join(base, ".conversations")
	if err := os.Mkdir(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(parent, ".transient")); err != nil {
		t.Fatal(err)
	}
	key := strings.Repeat("a", 64)
	d := &Daemon{cfg: Config{DefaultWorkspaceRoot: base}}
	d.conversationForward = func(context.Context, string, json.RawMessage) (json.RawMessage, error) { return nil, nil }
	response := d.conversationProcess(t.Context(), domain.RunnerWorkspaceRequest{Conversation: conversationRequest(t, runtime.ConversationProcessRequest{Operation: "prepare", SessionKey: key, Transient: true})})
	if response.Status == 200 || response.Error == "" {
		t.Fatalf("Runner prepared a redirected transient root: %+v", response)
	}
	if _, err := os.Stat(filepath.Join(outside, key)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Runner touched the linked target: %v", err)
	}
}
