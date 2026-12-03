package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeRestartDocker(t *testing.T, limit string, running ...string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AGENTFLOW_DOCKER_SANDBOX_MAX_COUNT", limit)
	t.Setenv("AGENTFLOW_DOCKER_SANDBOX_LOCK_DIR", dir)
	t.Setenv("LOOPFORGE_TEST_CAPACITY_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "running"), []byte(strings.Join(running, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const docker = `#!/bin/sh
state="$LOOPFORGE_TEST_CAPACITY_DIR/running"
case "$1" in
  ps) grep -v '^$' "$state" ;;
  inspect)
    if [ "$2" = "--type" ]; then
      if grep -qx "$6" "$state"; then echo running; else echo exited; fi
    else
      printf '/%s\t/sandbox\n' "$4"
    fi
    ;;
  start) grep -qx "$2" "$state" || echo "$2" >> "$state" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "running")
}

func startedWorkspaces(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

func TestRestartingStoppedWorkspaceRespectsDockerCapacity(t *testing.T) {
	state := fakeRestartDocker(t, "1", "agentflow-a")
	err := startDockerWorkspaceWithinCapacity(t.Context(), "agentflow-b")
	if !errors.Is(err, ErrDockerSandboxCapacity) {
		t.Fatalf("restart over the limit: %v", err)
	}
	if got := startedWorkspaces(t, state); len(got) != 1 {
		t.Fatalf("stopped workspace started over the limit: %v", got)
	}
}

func TestRunningWorkspaceReusesItsSlotWhenFull(t *testing.T) {
	state := fakeRestartDocker(t, "1", "agentflow-a")
	if err := startDockerWorkspaceWithinCapacity(t.Context(), "agentflow-a"); err != nil {
		t.Fatalf("reuse a running workspace at the limit: %v", err)
	}
	if got := startedWorkspaces(t, state); len(got) != 1 {
		t.Fatalf("running workspace took a second slot: %v", got)
	}
}

func TestRestartingStoppedWorkspaceWithFreeSlot(t *testing.T) {
	state := fakeRestartDocker(t, "2", "agentflow-a")
	if err := startDockerWorkspaceWithinCapacity(t.Context(), "agentflow-b"); err != nil {
		t.Fatalf("restart with a free slot: %v", err)
	}
	if got := startedWorkspaces(t, state); len(got) != 2 {
		t.Fatalf("stopped workspace did not start: %v", got)
	}
}
