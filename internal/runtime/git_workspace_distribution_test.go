package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeGitToolsKeepPrivateAliases(t *testing.T) {
	root := t.TempDir()
	installed := filepath.Join(root, "installed git")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(installed, "mergetools"), 0755))
	write := func(file, text string) { t.Helper(); must(os.WriteFile(file, []byte(text), 0755)) }
	builtin := filepath.Join(root, "actual git")
	const program = "#!/bin/sh\nbasename \"$0\"\n"
	write(builtin, program)
	launcher := filepath.Join(root, "launcher")
	write(launcher, "#!/bin/sh\nprintf '%s\\n' "+shellSingleQuote(installed)+"\n")
	for _, name := range []string{"git", "git-fetch", "git-remote-http"} {
		must(os.Symlink("../actual git", filepath.Join(installed, name)))
	}
	if err := os.Link(builtin, filepath.Join(installed, "git-status")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	write(filepath.Join(installed, "git-extra"), program)
	write(filepath.Join(installed, "mergetools", "probe"), "nested")
	write(filepath.Join(installed, ".hidden"), "metadata")
	must(os.Symlink("git-remote-http", filepath.Join(installed, "git-remote-https")))
	dir, err := prepareNativeGitDistribution(t.Context(), root, launcher)
	must(err)
	dist := filepath.Join(dir, workspaceGitDistribution)
	tools := filepath.Join(dist, "exec")
	info := func(file string) os.FileInfo {
		t.Helper()
		i, err := os.Lstat(file)
		must(err)
		if !i.Mode().IsRegular() {
			t.Fatalf("expected a private regular file: %s", file)
		}
		return i
	}
	primary := info(filepath.Join(tools, "git"))
	if os.SameFile(primary, info(builtin)) || os.SameFile(primary, info(filepath.Join(tools, "git-extra"))) {
		t.Fatal("snapshot shares the installation or coalesces a separate executable")
	}
	for _, name := range []string{"git-fetch", "git-status"} {
		if !os.SameFile(primary, info(filepath.Join(tools, name))) {
			t.Errorf("%s copied the full Git executable again", name)
		}
	}
	read := func(path string) string { t.Helper(); data, err := os.ReadFile(path); must(err); return string(data) }
	if read(filepath.Join(tools, ".hidden")) != "metadata" || read(filepath.Join(tools, "mergetools", "probe")) != "nested" {
		t.Fatal("incomplete support files")
	}
	if !strings.Contains(read(filepath.Join(tools, "git-remote-http")), "agentflow-helper") {
		t.Fatal("missing HTTP shim")
	}
	write(builtin, "#!/bin/sh\nexit 70\n")
	for _, file := range []string{"git", "git-remote-http", "exec/git", "exec/git-fetch", "exec/git-status", "exec/git-remote-https"} {
		path := filepath.Join(dist, file)
		info(path)
		out, err := exec.CommandContext(t.Context(), path).Output()
		if err != nil || strings.TrimSpace(string(out)) != filepath.Base(file) {
			t.Fatalf("%s changed with the installed binary or shim: %q %v", file, out, err)
		}
	}
}

func TestNativeGitToolsCopyFallback(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "git")
	if err := os.WriteFile(file, []byte("private"), 0755); err != nil {
		t.Fatal(err)
	}
	link := func(string, string) error { return os.ErrPermission }
	if err := installNativeGitAliases(t.Context(), root, []string{"git-log", "git-status"}, link); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git-log", "git-status"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(data) != "private" {
			t.Fatalf("%s was not copied: %q %v", name, data, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := installNativeGitAliases(ctx, root, []string{"git-new"}, link); err == nil {
		t.Fatal("expected cancellation")
	}
}

func TestGitToolSnapshotWithoutNativeSelection(t *testing.T) {
	// Docker installs with just a destination argument. Keep that path
	// independent of any assumptions about the host Git installation.
	root := t.TempDir()
	tools := filepath.Join(root, "source")
	stage := filepath.Join(root, "copy")
	for _, dir := range []string{tools, stage} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte("#!/bin/sh\necho \"$FAKE_EXEC_PATH\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tools, "git-remote-http"), []byte("transport"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("git", filepath.Join(tools, "git-fetch")); err != nil {
		t.Fatal(err)
	}
	c := exec.CommandContext(t.Context(), "sh", "-ec", copyGitDistribution, "install", stage)
	c.Env = append(os.Environ(), "FAKE_EXEC_PATH="+tools, "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := os.Remove(filepath.Join(tools, "git")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git", "git-remote-http", "exec/git", "exec/git-fetch", "exec/git-remote-http"} {
		if info, err := os.Lstat(filepath.Join(stage, name)); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("invalid private copy %s: %v", name, err)
		}
	}
}
