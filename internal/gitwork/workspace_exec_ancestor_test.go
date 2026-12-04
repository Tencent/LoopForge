package gitwork

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostGitFallbackCannotDiscoverAncestorRepository(t *testing.T) {
	root := t.TempDir()
	host := filepath.Join(root, "host")
	if err := os.MkdirAll(host, 0o700); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git(host, "init", "-q", "-b", "main")
	git(host, "config", "user.name", "Host")
	git(host, "config", "user.email", "host@example.test")
	git(host, "commit", "--allow-empty", "-qm", "host-only-history")

	workspace := filepath.Join(host, "managed")
	unbound := filepath.Join(workspace, "unbound")
	malformed := filepath.Join(workspace, "broken")
	for _, dir := range []string{unbound, filepath.Join(malformed, ".git")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relativeUnbound, err := filepath.Rel(cwd, unbound)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias-to-unbound")
	if err := os.Symlink(unbound, alias); err != nil {
		t.Fatal(err)
	}
	// A broad parent ceiling must never leak through to a host Git read.
	t.Setenv("GIT_CEILING_DIRECTORIES", string(filepath.Separator))
	for _, tc := range []struct {
		name string
		dir  string
	}{
		{name: "unbound", dir: unbound},
		{name: "malformed metadata", dir: malformed},
		{name: "relative unbound", dir: relativeUnbound},
		{name: "symlink to unbound", dir: alias},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := RunWorkspaceCommand(context.Background(), tc.dir, WorkspaceCommand{
				Args: []string{"log", "-1", "--format=%s"}, StdoutOnly: true,
			})
			if err == nil {
				t.Fatalf("host repository was used instead of declared checkout: %q", out)
			}
		})
	}

	checkout := filepath.Join(workspace, "declared")
	if err := os.MkdirAll(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	git(checkout, "init", "-q", "-b", "main")
	git(checkout, "config", "user.name", "Declared")
	git(checkout, "config", "user.email", "declared@example.test")
	git(checkout, "commit", "--allow-empty", "-qm", "declared-only-history")
	out, err := RunWorkspaceCommand(context.Background(), checkout, WorkspaceCommand{
		Args: []string{"log", "-1", "--format=%s"}, StdoutOnly: true,
	})
	if err != nil || strings.TrimSpace(out) != "declared-only-history" {
		t.Fatalf("declared checkout must remain readable: output=%q err=%v", out, err)
	}

	// A caller's inherited Git environment must not override the declared
	// checkout even when its cwd and ceiling are correct.
	t.Setenv("GIT_DIR", filepath.Join(host, ".git"))
	t.Setenv("GIT_WORK_TREE", host)
	t.Setenv("GIT_COMMON_DIR", filepath.Join(host, ".git"))
	for _, dir := range []string{unbound, malformed} {
		out, err := RunWorkspaceCommand(context.Background(), dir, WorkspaceCommand{
			Args: []string{"log", "-1", "--format=%s"}, StdoutOnly: true,
		})
		if err == nil {
			t.Fatalf("inherited Git environment escaped checkout %q: %q", dir, out)
		}
	}
	out, err = RunWorkspaceCommand(context.Background(), checkout, WorkspaceCommand{
		Args: []string{"log", "-1", "--format=%s"}, StdoutOnly: true,
	})
	if err != nil || strings.TrimSpace(out) != "declared-only-history" {
		t.Fatalf("declared checkout must override inherited Git metadata: output=%q err=%v", out, err)
	}
}
