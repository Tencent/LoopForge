package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/procwatch"
)

func TestSandboxPushTransportSettings(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx := gitwork.WithHTTPRemote(t.Context(), "https://git.example.invalid/repo.git")
	ctx = WithSandboxGit(ctx, &localSandbox{id: "push", workspace: dir}, RunCredentials{})
	for _, args := range [][]string{
		{"push", "origin", "HEAD:refs/heads/topic"},
		{"push", "--force-with-lease=refs/heads/topic:1234", "origin", "HEAD:refs/heads/topic"},
		{"fetch", "origin", "+refs/heads/topic:refs/remotes/origin/topic"},
	} {
		out, err := gitwork.C(ctx, dir, args...)
		if err != nil {
			t.Fatalf("%s: %v", args[0], err)
		}
		for _, option := range []string{"http.lowSpeedLimit=1", "http.lowSpeedTime=60"} {
			if strings.Contains(out, option) != (args[0] == "push") {
				t.Errorf("unexpected transport options for %s: %s", args[0], out)
			}
		}
	}
}

func TestDockerSandboxPushCleanup(t *testing.T) {
	bin := t.TempDir()
	// A canceled docker exec client cannot signal the guest. Only a second
	// exec with the same control file can stop that specific Git process.
	script := `#!/bin/sh
for arg do
  case "$arg" in
    /tmp/agentflow-process-*.pid) pid=$arg ;;
    git) guest=git ;;
  esac
done
if [ "$guest" = git ]; then
  echo "${pid:-direct}"
  if [ "$HANG" = yes ]; then exec /bin/sleep 10; fi
elif [ -n "$pid" ]; then
  echo "$pid" > "$STOP_FILE"
else
  exit "$PYTHON_STATUS"
fi`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", "")
	for _, tc := range []struct {
		name, recipe, python, operation string
		hang, supervised, mounted       bool
	}{
		{"built-in timeout", IsolatedDockerfile, "1", "push", true, true, false},
		{"custom Python", "FROM custom", "0", "push", false, true, false},
		{"minimal image", "FROM minimal", "1", "push", false, false, false},
		{"incompatible toolchain", "FROM minimal", "1", "push", false, false, true},
		{"other watched Git", IsolatedDockerfile, "0", "fetch", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mounted {
				useToolchainFixture(t, writeToolchainFixture(t), t.TempDir())
				if _, err := RuntimeToolchainDir(); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin)
			dir := t.TempDir()
			stop := filepath.Join(dir, "stopped")
			t.Setenv("STOP_FILE", stop)
			t.Setenv("PYTHON_STATUS", tc.python)
			t.Setenv("HANG", "no")
			if tc.hang {
				t.Setenv("HANG", "yes")
				t.Setenv("AGENTFLOW_GIT_NETWORK_TIMEOUT", "1s")
			}
			sb := &dockerSandbox{started: true, name: "box", workspace: dir,
				dockerfile: domain.DockerfileDefinition{Content: tc.recipe}}
			ctx := WithSandboxGit(t.Context(), sb, RunCredentials{})
			out, err := gitwork.Watch(ctx, dir, procwatch.Options{Stage: "transfer"}, tc.operation, "origin", "HEAD")
			if tc.hang && !errors.Is(err, context.DeadlineExceeded) || !tc.hang && err != nil {
				t.Fatalf("output=%q err=%v", out, err)
			}
			stopped, readErr := os.ReadFile(stop)
			if tc.supervised {
				if out == "direct" || readErr != nil || strings.TrimSpace(string(stopped)) != out {
					t.Fatalf("launch=%q stop=%q err=%v", out, stopped, readErr)
				}
			} else if out != "direct" || !os.IsNotExist(readErr) {
				t.Fatalf("expected direct Git, launch=%q stop=%q err=%v", out, stopped, readErr)
			}
		})
	}
}
