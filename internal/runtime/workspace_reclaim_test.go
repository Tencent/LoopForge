package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReclaimExceptRemovesDetachedFilesAndKeepsRestoredCheckout(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	restored := manager.RunWorkspace("run-restored")
	detached := filepath.Join(root, reclaimedWorkspacePrefix+"earlier-failure")
	for _, directory := range []string{restored, detached} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "notes.txt"), []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := manager.ReclaimExcept([]string{"run-restored"})
	if err != nil || removed != 1 {
		t.Fatalf("swept %d workspaces: %v", removed, err)
	}
	if _, err := os.Stat(detached); !os.IsNotExist(err) {
		t.Fatalf("detached files remain: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(restored, "notes.txt")); err != nil || string(data) != "content" {
		t.Fatalf("restored checkout changed: %q, %v", data, err)
	}
}

func TestProtectedWorkspaceMatchesSeparatorBoundaries(t *testing.T) {
	keep := map[string]struct{}{"run-7": {}, "persist-run-7": {}, "a-b-c": {}}
	for _, name := range []string{"run-7", "persist-run-7-sandbox", "run-78", "run-7-temp-dir", "run-7x-other", "a-b-c", "a-b", "a-b-c-", "a-b--c", ""} {
		want := false
		for id := range keep {
			want = want || name == id || strings.HasPrefix(name, id+"-")
		}
		if got := protectedWorkspace(keep, name); got != want {
			t.Fatalf("match(%q) = %t want %t", name, got, want)
		}
	}
}

func BenchmarkWorkspaceProtection(b *testing.B) {
	keep := map[string]struct{}{}
	for i := 0; i < 10000; i++ {
		keep[fmt.Sprintf("run-%05d", i)] = struct{}{}
	}
	name := "run-12000-node-output"
	b.Run("linear", func(b *testing.B) {
		for b.Loop() {
			for id := range keep {
				if name == id || strings.HasPrefix(name, id+"-") {
					b.Fatal("unexpected match")
				}
			}
		}
	})
	b.Run("prefix", func(b *testing.B) {
		for b.Loop() {
			if protectedWorkspace(keep, name) {
				b.Fatal("unexpected match")
			}
		}
	})
}
