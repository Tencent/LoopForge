//go:build linux

package runtime

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestACPWorkspacePinRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	parent, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	pin, err := pinACPRegularFileAt(parent, "input")
	if err != nil {
		t.Fatal(err)
	}
	defer pin.Close()
	// Replace the directory entry with a FIFO after the regular inode is
	// pinned. Reopen must use the pinned inode, never the replacement.
	if err := os.Rename(path, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pinACPRegularFileAt(parent, "input"); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("FIFO was not denied: %v", err)
	}
	f, err := reopenACPRegularFile(parent, pin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "original" {
		t.Fatalf("wrong pinned inode: %q, %v", data, err)
	}
	if err := os.Link(filepath.Join(dir, "old"), filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := reopenACPRegularFile(parent, pin); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("new hardlink was not denied: %v", err)
	}
}
