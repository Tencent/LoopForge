package runtime

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkspaceContentFingerprintIgnoresOnlyHostMetadata(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "repo")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git: %s %v", out, err)
		}
	}
	git("init", "-q")
	p := filepath.Join(dir, "code")
	if err := os.WriteFile(p, []byte("content"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "code")
	digest := func() string {
		t.Helper()
		d, err := WorkspaceContentFingerprint(t.Context(), root)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	read := func() []byte {
		b, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	original, index := digest(), read()
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, then, then); err != nil {
		t.Fatal(err)
	}
	git("update-index", "--refresh")
	if bytes.Equal(read(), index) {
		t.Fatal("stat cache was not refreshed")
	}
	if original != digest() {
		t.Fatal("index refresh or mtime forced review")
	}
	archive, err := CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CheckpointContentFingerprint(t.Context(), bytes.NewReader(archive)); err != nil || got != original {
		t.Fatalf("archive comparison: %v", err)
	}
	git("update-index", "--chmod=+x", "code")
	if original == digest() {
		t.Fatal("index-only executable bit lost")
	}
	if err = os.Chmod(p, 0755); err != nil {
		t.Fatal(err)
	}
	other := digest()
	if err = os.Chmod(p, 0644); err != nil {
		t.Fatal(err)
	}
	if other == digest() {
		t.Fatal("working executable bit lost")
	}
	archive[len(archive)-1] ^= 1
	if _, err = CheckpointContentFingerprint(t.Context(), bytes.NewReader(archive)); err == nil {
		t.Fatal("damaged stream accepted")
	}
}
