package runtime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// The fake Docker CLI probes the real filesystem flock from a separate
// process while docker rm runs; a successful probe exposes the cleanup race.
func installCleanupLockFakeDocker(t *testing.T, root, workspace, container string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, sandboxLockDir), 0o700); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := `#!/bin/sh
case "$1" in
  ps)
    printf 'sandbox-id\n'
    ;;
  inspect)
    printf '/%s\t%s/%s\n' "$CLEANUP_CONTAINER" "$CLEANUP_ROOT" "$CLEANUP_WORKSPACE"
    ;;
  rm)
    if [ "$3" = "$CLEANUP_CONTAINER" ]; then
      "$CLEANUP_TEST_BINARY" -test.run='^TestCleanupLockProbeProcess$' >/dev/null 2>&1
    fi
    printf '%s\n' "$3" >> "$CLEANUP_RM_LOG"
    ;;
  rmi)
    ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "removed")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CLEANUP_CONTAINER", container)
	t.Setenv("CLEANUP_ROOT", root)
	t.Setenv("CLEANUP_WORKSPACE", workspace)
	t.Setenv("CLEANUP_TEST_BINARY", os.Args[0])
	t.Setenv("CLEANUP_RM_LOG", log)
	t.Setenv("CLEANUP_PROBE_CHILD", "1")
	t.Setenv("CLEANUP_PROBE_LOCK", filepath.Join(root, sandboxLockDir, workspace+".lock"))
	t.Setenv("CLEANUP_PROBE_ACQUIRED", filepath.Join(t.TempDir(), "acquired"))
	return log
}

func TestCleanupLockProbeProcess(t *testing.T) {
	if os.Getenv("CLEANUP_PROBE_CHILD") != "1" {
		return
	}
	f, err := os.OpenFile(os.Getenv("CLEANUP_PROBE_LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		if err := os.WriteFile(os.Getenv("CLEANUP_PROBE_ACQUIRED"), []byte("lock leaked"), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
		t.Fatal(err)
	}
}

func TestReclaimDockerSandboxesHoldsRunLockDuringDockerRemoval(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "run-one"), 0o700); err != nil {
		t.Fatal(err)
	}
	log := installCleanupLockFakeDocker(t, root, "run-one", "agentflow-run-one")
	seedManagedSandboxLocks(t, root, "run-one")
	removed, err := NewManager(root).ReclaimDockerSandboxes(context.Background(), nil)
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	actions, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(actions), "agentflow-run-one") {
		t.Fatalf("Docker container removal not reached: %q err=%v", actions, err)
	}
	if _, err := os.Stat(os.Getenv("CLEANUP_PROBE_ACQUIRED")); !os.IsNotExist(err) {
		t.Fatalf("another process acquired run flock while docker rm executed: %v", err)
	}
}

func TestReclaimDockerSandboxesRespectsChildRunLockNotJustMountedParent(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	child, err := manager.AcquireRunIn(context.Background(), "child", "parent",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close(context.Background())
	log := installCleanupLockFakeDocker(t, root, "parent", "agentflow-child")
	removed, err := manager.ReclaimDockerSandboxes(context.Background(), nil)
	if err != nil || removed != 0 {
		t.Fatalf("active child sandbox removed=%d err=%v", removed, err)
	}
	if actions, err := os.ReadFile(log); err == nil && strings.Contains(string(actions), "agentflow-child") {
		t.Fatalf("active child Docker container was removed: %q", actions)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestReclaimExceptPreservesCheckoutUsedByActiveChildRun(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	child, err := manager.AcquireRunIn(context.Background(), "child", "parent",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close(context.Background())
	workspace := child.Workspace()
	if err := os.WriteFile(filepath.Join(workspace, "uncommitted.txt"), []byte("must stay"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ReclaimExcept(nil); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(workspace, "uncommitted.txt")); err != nil || string(content) != "must stay" {
		t.Fatalf("active child checkout deleted or changed: content=%q err=%v", content, err)
	}
}

func TestDestroyRunDoesNotKillContainerOrCheckoutUsedByChild(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	child, err := manager.AcquireRunIn(context.Background(), "child", "parent",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close(context.Background())
	workspace := child.Workspace()
	if err := os.WriteFile(filepath.Join(workspace, "child-work.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	log := installCleanupLockFakeDocker(t, root, "parent", "agentflow-parent")
	if err := manager.DestroyRun("parent"); err != nil {
		t.Fatal(err)
	}
	if actions, err := os.ReadFile(log); err == nil && strings.Contains(string(actions), "agentflow-parent") {
		t.Fatalf("destroy killed container backing active child: %q", actions)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(workspace, "child-work.txt")); err != nil || string(content) != "keep" {
		t.Fatalf("destroy deleted active child checkout: content=%q err=%v", content, err)
	}
}

func TestDestroyRunPreservesParentDependencyCacheWhileChildUsesCheckout(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	child, err := manager.AcquireRunIn(context.Background(), "child", "parent",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close(context.Background())
	cache := manager.dependencyCacheRoot("parent")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(cache, "shared-download")
	if err := os.WriteFile(file, []byte("pending child install"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := manager.DestroyRun("parent"); err != nil {
		t.Fatal(err)
	}
	if contents, err := os.ReadFile(file); err != nil || string(contents) != "pending child install" {
		t.Fatalf("parent dependency cache removed under child: content=%q err=%v", contents, err)
	}
}

func TestDiscardRunContainerDoesNotKillActiveOwner(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	active, err := manager.AcquireRun(context.Background(), "run-one",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close(context.Background())
	log := installCleanupLockFakeDocker(t, root, "run-one", "agentflow-run-one")
	manager.DiscardRunContainer(context.Background(), "run-one")
	if actions, err := os.ReadFile(log); err == nil && strings.Contains(string(actions), "agentflow-run-one") {
		t.Fatalf("direct container discard killed active owner: %q", actions)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestDiscardIdleRunContainerProtectsChildSharedCheckout(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	child, err := manager.AcquireRunIn(context.Background(), "child", "parent",
		domain.SandboxProfile{ID: "local", Driver: "local"},
		SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	defer child.Close(context.Background())
	log := installCleanupLockFakeDocker(t, root, "parent", "agentflow-parent")
	if manager.DiscardIdleRunContainer(context.Background(), "parent") {
		t.Fatal("idle reclaim reported success while child uses the checkout")
	}
	if actions, err := os.ReadFile(log); err == nil && strings.Contains(string(actions), "agentflow-parent") {
		t.Fatalf("idle reclaim killed parent container used by child: %q", actions)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestRecycleRunDoesNotTouchCacheDuringNewOwnerRunLockAcquire(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	cache := manager.dependencyCacheRoot("parent")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2024, time.January, 2, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(cache, old, old); err != nil {
		t.Fatal(err)
	}
	// Simulates m.open after taking parent run EX but before obtaining its
	// shared workspace-use lock; recycle must not finalize this live cache.
	lock, err := manager.acquireLock(context.Background(), "parent")
	if err != nil {
		t.Fatal(err)
	}
	defer unlockFile(lock)
	if err := manager.RecycleRun("parent"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cache)
	if err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("cache touched while new owner held run lock: mtime=%v err=%v", info, err)
	}
}

func TestReclaimExceptHoldsRunLockUntilWorkspaceTreeRemoved(t *testing.T) {
	root := t.TempDir()
	manager := NewManager(root)
	workspace := filepath.Join(root, "run-old")
	if err := os.MkdirAll(filepath.Join(root, sandboxLockDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "work-in-progress"), []byte("user work"), 0o600); err != nil {
		t.Fatal(err)
	}
	seedManagedSandboxLocks(t, root, "run-old")
	probeMarker := filepath.Join(t.TempDir(), "acquired")
	removed, err := manager.removeMatchingWith(func(name string) bool {
		return name == "run-old"
	}, func(path string) error {
		// Probe from a separate process at the actual removal boundary.
		probe := exec.Command(os.Args[0], "-test.run=^TestCleanupLockProbeProcess$")
		probe.Env = append(os.Environ(),
			"CLEANUP_PROBE_CHILD=1",
			"CLEANUP_PROBE_LOCK="+filepath.Join(root, sandboxLockDir, "run-old.lock"),
			"CLEANUP_PROBE_ACQUIRED="+probeMarker)
		if out, err := probe.CombinedOutput(); err != nil {
			return fmt.Errorf("workspace lock probe: %w: %s", err, out)
		}
		return RemoveWorkspaceTree(path)
	})
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	if _, err := os.Stat(probeMarker); !os.IsNotExist(err) {
		t.Fatalf("another process acquired run lock during workspace removal: %v", err)
	}
	if _, err := os.Stat(workspace); !os.IsNotExist(err) {
		t.Fatalf("stale workspace not removed: %v", err)
	}
}
