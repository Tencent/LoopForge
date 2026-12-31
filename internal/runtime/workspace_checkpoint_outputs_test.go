package runtime

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckpointGitIgnoreDoesNotAuthorizeDiscardingUserFiles(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "app")
	write := func(name string, content []byte) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write("app/.gitignore", []byte("/web/dist/\n/target/\n/build/*\n!/build/source.go\n/web/.vite/\n*.ignored\n"))
	git("init", "-q", "-b", "main")
	keep := []string{
		"app/internal/build/flags.go", "app/pkg/target/NewHandler.java", "app/docs/dist/roadmap.md",
		"app/scripts/build", "app/web/dist/version", "app/build/source.go", "app/src/other.ignored",
		"app/client/.vite/new.js", "outside/build/main.go", "outside/target/user.txt",
		"app/web/dist/app.js", "app/web/dist/manual-backup.txt", "app/target/debug/bin",
		"app/web/.vite/chunk.js", "app/build/output",
	}
	for _, name := range keep {
		write(name, []byte(name))
	}
	git("add", "-f", "web/dist/version")
	// Modified staged files must keep the bytes from the working tree.
	write("app/web/dist/version", []byte("changed"))
	archive, err := CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "restore")
	if err := RestoreWorkspaceCheckpoint(dst, archive); err != nil {
		t.Fatal(err)
	}
	for _, name := range keep {
		want, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("lost working copy of %s: %v", name, err)
		}
	}
}

func TestCheckpointFailedGitQueryPreservesDependencyEdits(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".git", "node_modules"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "new.go"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-f", "node_modules/new.go"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	t.Setenv("PATH", t.TempDir())
	archive, err := CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "restore")
	if err := RestoreWorkspaceCheckpoint(dst, archive); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "node_modules", "new.go")); err != nil || string(got) != "source" {
		t.Fatalf("restore %q, %v", got, err)
	}
}

func TestCheckpointEmptyTrackedSelectionStillSkipsDependencies(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "local.js"), []byte("cache"), 0644); err != nil {
		t.Fatal(err)
	}
	archive, err := CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "restore")
	if err := RestoreWorkspaceCheckpoint(dst, archive); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("included untracked dependency directory: %v", err)
	}
}
