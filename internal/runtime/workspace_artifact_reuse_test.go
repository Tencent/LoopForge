package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteArtifactInputReusesIdenticalFile(t *testing.T) {
	ws := t.TempDir()
	const rel = ".agentflow/inputs/upstream/sample.json"
	body := "{}" + strings.Repeat(" ", 337)
	sum := sha256.Sum256([]byte(body))
	digest := hex.EncodeToString(sum[:])

	if err := WriteArtifactInput(ws, rel, digest, strings.NewReader(body)); err != nil {
		t.Fatalf("first write: %v", err)
	}
	full := filepath.Join(ws, filepath.FromSlash(rel))
	firstInfo, err := os.Stat(full)
	if err != nil {
		t.Fatalf("stat first: %v", err)
	}

	// Re-writing the exact same artifact keeps the existing file intact.
	if err := WriteArtifactInput(ws, rel, digest, strings.NewReader(body)); err != nil {
		t.Fatalf("second write: %v", err)
	}
	secondInfo, err := os.Stat(full)
	if err != nil {
		t.Fatalf("stat second: %v", err)
	}
	if !os.SameFile(firstInfo, secondInfo) {
		t.Fatal("expected identical artifact input rewrite to reuse existing file inode")
	}

	// Mismatched source stream must still fail even when existing file matches digest.
	if err := WriteArtifactInput(ws, rel, digest, strings.NewReader("corrupted")); err == nil {
		t.Fatal("expected checksum mismatch error for corrupted source")
	}
}
