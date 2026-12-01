package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDetectRuntimesRejectsGrokCursorAlias(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	grok := filepath.Join(home, ".grok", "bin")
	for _, dir := range []string{bin, grok} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(grok, "agent-host")
	if err := os.WriteFile(target, []byte("#!/bin/sh\nprintf 'grok 2.0.6\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(bin, "cursor-agent")
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	for _, rt := range DetectRuntimes(context.Background(), nil) {
		if rt.Provider == "cursor" {
			t.Fatalf("Grok alias advertised as Cursor: %+v", rt)
		}
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alias, []byte("#!/bin/sh\nprintf '2026.11.13-eacade1\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, rt := range DetectRuntimes(context.Background(), nil) {
		if rt.Provider == "cursor" && rt.BinaryPath == alias {
			return
		}
	}
	t.Fatal("genuine Cursor version fixture not detected")
}
