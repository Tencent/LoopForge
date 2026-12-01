package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorBindingRejectsKnownGrokAlias(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".grok", "agent-host")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "cursor-agent")
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	command := CommandSpec{Provider: AgentCLICursor, Argv: []string{alias}}
	if _, err := bindCommand(context.Background(), nil, dir, command, RunCredentials{}); err == nil || !strings.Contains(err.Error(), "Grok") {
		t.Fatalf("wrong provider accepted: %v", err)
	}
	if _, _, err := BindAgentCLICommand(nil, dir, command, ProviderCredential{}, command.Argv); err == nil || !strings.Contains(err.Error(), "Grok") {
		t.Fatalf("wrong provider accepted by Runner: %v", err)
	}
}
