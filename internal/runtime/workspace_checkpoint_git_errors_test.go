package runtime

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckpointRejectsUnreadableTrackedFileIndex(t *testing.T) {
	for _, failure := range []string{"invalid-index", "invalid-index-plain-repo", "git-failure", "partial-output", "output-overflow"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			testRuntimeGit(t, root, "init", "-q", "--template=")
			rel := "node_modules/vendored.js"
			if failure == "invalid-index-plain-repo" {
				rel = "requirement.md"
			}
			file := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("tracked asset"), 0600); err != nil {
				t.Fatal(err)
			}
			testRuntimeGit(t, root, "add", "-f", "--", rel)
			if strings.HasPrefix(failure, "invalid-index") {
				if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("broken index"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				script := "#!/bin/sh\nexit 1\n"
				if failure == "partial-output" {
					script = "#!/bin/sh\nprintf 'node_modules/vendored.js\\0'\nexit 1\n"
				}
				if failure == "output-overflow" {
					script = "#!/bin/sh\nhead -c 16777217 /dev/zero\n"
				}
				bin := t.TempDir()
				if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			if archive, err := CreateWorkspaceCheckpoint(root); err == nil || archive != nil {
				t.Fatalf("unreadable index authorized an incomplete snapshot: archive=%d bytes, err=%v", len(archive), err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != "tracked asset" {
				t.Fatalf("original asset changed: %q, %v", got, err)
			}
		})
	}
}

func TestCheckpointRejectsIndexReplacedDuringCapture(t *testing.T) {
	root := t.TempDir()
	testRuntimeGit(t, root, "init", "-q", "--template=")
	for _, name := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	testRuntimeGit(t, root, "add", "first")
	changed := false
	destination := checkpointTestWriter(func(p []byte) (int, error) {
		if !changed {
			// Writing the first tar header (.git) starts the gzip stream.
			changed = true
			testRuntimeGit(t, root, "add", "second")
		}
		return io.Discard.Write(p)
	})
	if err := CreateWorkspaceCheckpointTo(root, destination); err == nil || !strings.Contains(err.Error(), "changed during checkpoint") {
		t.Fatalf("concurrent git add: got %v", err)
	}
	if got := testRuntimeGit(t, root, "ls-files"); got != "first\nsecond" {
		t.Fatalf("source index changed: %q", got)
	}
	if _, err := CreateWorkspaceCheckpoint(root); err != nil {
		t.Fatalf("retry after git add: %v", err)
	}
}
