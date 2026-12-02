package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDockerSandboxCapacitySerializesGateCreation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AGENTFLOW_DOCKER_SANDBOX_MAX_COUNT", "2")
	t.Setenv("AGENTFLOW_DOCKER_SANDBOX_LOCK_DIR", dir)
	t.Setenv("LOOPFORGE_TEST_CAPACITY_DIR", dir)
	const docker = `#!/bin/sh
case "$1" in
  ps)
    printf 'workspace\nbrowser\n'
    if [ -f "$LOOPFORGE_TEST_CAPACITY_DIR/gate" ]; then printf 'gate\n'; fi
    ;;
  inspect)
    case "$4" in
      browser) printf '/agentflow-browser\t\n' ;;
      *) printf '/agentflow-%s\t/sandbox\n' "$4" ;;
    esac
    ;;
  create) touch "$LOOPFORGE_TEST_CAPACITY_DIR/gate" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o700); err != nil {
		t.Fatal(err)
	}
	const callers = 5
	results := make(chan error, callers)
	var wg sync.WaitGroup
	for range callers {
		wg.Go(func() {
			args, err := prepareLimitedDockerGate(t.Context(), "agentflow-gate", []string{"run", "--rm", "test-image"}, false)
			if err == nil && strings.Join(args, " ") != "start -a agentflow-gate" {
				err = errors.New("isolated gate did not use the reserved container")
			}
			results <- err
		})
	}
	wg.Wait()
	close(results)
	var admitted int
	for err := range results {
		if err == nil {
			admitted++
		} else if !errors.Is(err, ErrDockerSandboxCapacity) {
			t.Fatal(err)
		}
	}
	if admitted != 1 {
		t.Fatalf("admitted %d new containers with one free slot", admitted)
	}
}

func TestDockerSandboxCapacityIgnoresStoppedContainers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const docker = `#!/bin/sh
case "$1" in
  ps)
    printf 'live\n'
    case "$*" in *status=running*) ;; *) printf 'stopped\n' ;; esac
    ;;
  inspect) for name in "$@"; do case "$name" in live|stopped) printf '/agentflow-%s\t/sandbox\n' "$name" ;; esac; done ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := checkDockerSandboxCapacity(t.Context(), 2); err != nil {
		t.Fatalf("a stopped sandbox consumed a slot: %v", err)
	}
	if err := checkDockerSandboxCapacity(t.Context(), 1); !errors.Is(err, ErrDockerSandboxCapacity) {
		t.Fatalf("running sandbox not counted: %v", err)
	}
}
