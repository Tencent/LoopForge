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

func TestDetectLegacyCursorAlongsideGrok(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	target := filepath.Join(home, ".grok", "bin", "agent-host")
	legacy := filepath.Join(home, ".local", "share", "cursor-agent", "versions", "2026.11.30-6facbbb", "cursor-agent")
	for _, path := range []string{filepath.Join(bin, "x"), target, legacy} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{target: "#!/bin/sh\necho 'grok 2.0.6'\n", legacy: "#!/bin/sh\necho '2026.11.30-6facbbb'\n"} {
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"cursor-agent", "agent", "grok"} {
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	d := &Daemon{runtimes: DetectRuntimes(t.Context(), nil)}
	found := map[string]string{}
	for _, rt := range d.runtimes {
		found[rt.Provider] = rt.BinaryPath
	}
	if found["cursor"] != legacy {
		t.Fatalf("legacy Cursor missing: %v", found)
	}
	if found["grok"] == "" {
		t.Fatal("Grok identity missing")
	}
	for _, p := range d.availableProviders() {
		if p == "grok" {
			t.Fatal("unverified Grok was made dispatchable")
		}
	}
}
