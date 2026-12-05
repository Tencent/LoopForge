package runtime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerScriptTemporaryDirectoryCleansAfterFailure(t *testing.T) {
	workspace := t.TempDir()
	spec := CommandSpec{Argv: []string{"sh", "-lc", `
set -eu
printf '%s\n' "$LOOPFORGE_NODE_TMPDIR" > scratch-path
printf '%s\n' intermediate > "$LOOPFORGE_NODE_TMPDIR/build-cache"
printf '%s\n' output > result
exit 17
`}}
	bound, cleanup := WithScriptTemporaryDirectory(workspace, &dockerSandbox{}, spec)
	defer cleanup()
	cmd := exec.CommandContext(t.Context(), bound.Argv[0], bound.Argv[1:]...)
	cmd.Dir = workspace
	var exitErr *exec.ExitError
	if output, err := cmd.CombinedOutput(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 17 {
		t.Fatalf("script exit status changed: %v\n%s", err, output)
	}
	path, err := os.ReadFile(filepath.Join(workspace, "scratch-path"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(strings.TrimSpace(string(path))); !os.IsNotExist(err) {
		t.Fatalf("script scratch still exists: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(workspace, "result")); err != nil || string(data) != "output\n" {
		t.Fatalf("workspace output changed: %q, %v", data, err)
	}
}

func TestPruneWorkspaceBuildCachesPreservesRepositoryData(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required")
	}
	workspace := t.TempDir()
	checkout := filepath.Join(workspace, "repo")
	write := func(root, file, body string) {
		t.Helper()
		target := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	preserved := []string{"src.js", ".next/server/app.js", ".next/cache/tracked", ".next/cache/staged-deletion",
		".next/cache/staged-addition", ".next/cache/nested/user-file", "node_modules/dependency/package.json",
		"node_modules/.cache/keep", ".agentflow/private-home/provider/history"}
	for _, file := range preserved {
		write(checkout, file, file)
	}
	write(checkout, ".gitignore", "/.next/\n/node_modules/.cache/*\n!/node_modules/.cache/keep\n")
	git(checkout, "init", "-q")
	git(checkout, "add", "-f", ".gitignore", "src.js", ".next/cache/tracked", ".next/cache/staged-deletion")
	git(checkout, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-qm", "test checkout")
	git(checkout, "rm", "--cached", ".next/cache/staged-deletion")
	git(checkout, "add", "-f", ".next/cache/staged-addition")
	git(filepath.Join(checkout, ".next/cache/nested"), "init", "-q")
	for _, file := range []string{".next/cache/bundle", "node_modules/.cache/dep"} {
		write(checkout, file, file)
	}
	if err := os.Symlink("../../src.js", filepath.Join(checkout, ".next/cache/link")); err != nil {
		t.Fatal(err)
	}
	write(workspace, ".agentflow/script-tmp/abandoned/entry", "scratch")
	if err := PruneWorkspaceBuildCaches(t.Context(), workspace, []string{"repo"}); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{".next/cache/bundle", "node_modules/.cache/dep"} {
		if _, err := os.Lstat(filepath.Join(checkout, file)); !os.IsNotExist(err) {
			t.Fatalf("cache file %s left behind: %v", file, err)
		}
	}
	for _, file := range preserved {
		if got, err := os.ReadFile(filepath.Join(checkout, file)); err != nil || string(got) != file {
			t.Fatalf("persistent file %s changed: %q %v", file, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace, ".agentflow/script-tmp")); !os.IsNotExist(err) {
		t.Fatalf("abandoned script scratch not reclaimed: %v", err)
	}
	if err := PruneWorkspaceBuildCaches(t.Context(), workspace, []string{"repo"}); err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
}

func TestScriptTemporaryDirectoryIsPerInvocation(t *testing.T) {
	t.Parallel()
	workspace := t.TempDir()
	first, cleanupFirst := WithScriptTemporaryDirectory(workspace, nil, CommandSpec{})
	second, cleanupSecond := WithScriptTemporaryDirectory(workspace, nil, CommandSpec{})
	t.Cleanup(cleanupSecond)
	firstDir, secondDir := first.environment["LOOPFORGE_NODE_TMPDIR"], second.environment["LOOPFORGE_NODE_TMPDIR"]
	if firstDir == "" || secondDir == "" || firstDir == secondDir {
		t.Fatalf("scratch paths are not isolated: %q and %q", firstDir, secondDir)
	}
	if err := os.WriteFile(filepath.Join(secondDir, "in-use"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	cleanupFirst()
	if _, err := os.Stat(firstDir); !os.IsNotExist(err) {
		t.Fatalf("completed invocation left its directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(secondDir, "in-use")); err != nil {
		t.Fatalf("other invocation lost its file: %v", err)
	}
}
