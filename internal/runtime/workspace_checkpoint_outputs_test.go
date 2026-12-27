package runtime

import (
	"bytes"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckpointGeneratedOutputsRespectSourceAndGitIgnore(t *testing.T) {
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
	}
	for _, name := range keep {
		write(name, []byte(name))
	}
	git("add", "-f", "web/dist/version")
	// Modified staged files must keep the bytes from the working tree.
	write("app/web/dist/version", []byte("changed"))
	drop := []string{"app/web/dist/app.js", "app/build/output", "app/target/debug/bin", "app/web/.vite/chunk.js"}
	data := make([]byte, 1<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	for _, name := range drop {
		write(name, data)
	}
	archive, err := CreateWorkspaceCheckpoint(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("4 MiB of ignored output, archive=%d bytes", len(archive))
	if len(archive) > 256<<10 {
		t.Errorf("ignored outputs inflated archive to %d bytes", len(archive))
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
	for _, name := range drop {
		if _, err := os.Stat(filepath.Join(dst, name)); !os.IsNotExist(err) {
			t.Errorf("kept ignored output %s: %v", name, err)
		}
	}
}

func TestCheckpointKeepsOutputOnFailedGitQuery(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".git", "target"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "target", "new.go"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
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
	if got, err := os.ReadFile(filepath.Join(dst, "target", "new.go")); err != nil || string(got) != "source" {
		t.Fatalf("restore %q, %v", got, err)
	}
}
