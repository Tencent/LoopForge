package runtime

import (
	"agentflow/internal/domain"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// An engine can finish a run in the background after its test owner has
// removed the workspace root. Cleanup is not allowed to resurrect that tree:
// Go's TempDir finalizer would otherwise race newly created lock files.
func TestSandboxCleanupDoesNotRecreateRemovedRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspaces")
	if err := os.MkdirAll(filepath.Join(root, sandboxLockDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}

	m := NewManager(root)
	if err := m.DestroyRun("completed-run"); err != nil {
		t.Fatalf("destroy an already removed workspace: %v", err)
	}
	if _, held, err := m.tryHoldWorkspaceUse("completed-run"); err != nil || held {
		t.Fatalf("cleanup use lock after owner removed root: held=%v err=%v", held, err)
	}
	if _, held, err := m.tryHoldSandboxLocks("completed-run"); err != nil || held {
		t.Fatalf("cleanup run lock after owner removed root: held=%v err=%v", held, err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup recreated removed workspace root: stat err=%v", err)
	}
}

// TempDir.RemoveAll can have already swept .locks while the parent root is
// still linked. Late cleanup must not introduce a new entry behind that sweep.
func TestSandboxCleanupDoesNotWriteLockAfterDirectorySweep(t *testing.T) {
	root := t.TempDir()
	lockDir := filepath.Join(root, sandboxLockDir)
	if err := os.Mkdir(lockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	m := NewManager(root)
	if release, held, err := m.tryHoldSandboxLocks("finished"); err != nil || held {
		if held {
			release()
		}
		t.Fatalf("late run cleanup created a lock: held=%v err=%v", held, err)
	}
	if release, held, err := m.tryHoldWorkspaceUse("finished"); err != nil || held {
		if held {
			release()
		}
		t.Fatalf("late workspace cleanup created a lock: held=%v err=%v", held, err)
	}
	entries, err := os.ReadDir(lockDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("late cleanup wrote into a swept directory: entries=%v err=%v", entries, err)
	}
	if err := os.Remove(lockDir); err != nil {
		t.Fatalf("the completed lock directory is not removable: %v", err)
	}
}

// A checkpoint/legacy checkout may exist before any sandbox acquisition.
// Cleanup must reclaim it under the same flocks as managed workspaces.
func TestSandboxUntrackedLegacyWorkspaceIsReclaimed(t *testing.T) {
	root := t.TempDir()
	orphan := filepath.Join(root, "legacy-untracked")
	if err := os.Mkdir(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	removed, err := NewManager(root).ReclaimExcept(nil)
	if err != nil || removed != 1 {
		t.Fatalf("legacy workspace should be reclaimed under its flock: removed=%d err=%v", removed, err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy workspace was not reclaimed: %v", err)
	}
}

// A previously managed workspace can temporarily remain linked while an owner
// removes the lock namespace. Late cleanup cannot repopulate the swept tree.
func TestSandboxCleanupDoesNotRecreateManagedLockNamespace(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root)
	sb, err := m.AcquireRun(context.Background(), "known", domain.SandboxProfile{Driver: "local"}, SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, sandboxLockDir)); err != nil {
		t.Fatal(err)
	}
	if err := m.DestroyRun("known"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, sandboxLockDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup recreated swept managed lock namespace: %v", err)
	}
}

func TestSandboxCleanupDoesNotRecreateSweptManagedLockFile(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root)
	sb, err := m.AcquireRun(context.Background(), "known", domain.SandboxProfile{Driver: "local"}, SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	if err := sb.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	lock := m.lockPath("known")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := m.DestroyRun("known"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup recreated a swept managed lock file: %v", err)
	}
}

func TestSandboxCleanupReclaimsChildOnlySharedCheckout(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root)
	child, err := m.AcquireRunIn(context.Background(), "child", "parent", domain.SandboxProfile{Driver: "local"}, SandboxRequirements{}, RunCredentials{}, SandboxResources{})
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	removed, err := m.ReclaimExcept(nil)
	if err != nil || removed != 1 {
		t.Fatalf("idle shared checkout should be reclaimed: removed=%d err=%v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(root, "parent")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shared checkout remained after the child released it: %v", err)
	}
}

func TestSandboxConcurrentCleanupDoesNotResurrectRemovedRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspaces")
	if err := os.MkdirAll(filepath.Join(root, sandboxLockDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	m := NewManager(root)
	const goroutines = 24
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			id := "finished-run"
			if i%2 == 0 {
				_ = m.DestroyRun(id)
			} else {
				release, held, err := m.tryHoldWorkspaceUse(id)
				if err == nil && held {
					release()
				}
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("background cleanup recreated ownerless workspace root: stat err=%v", err)
	}
}

// Docker inspection is evidence of a stale bind even after the checkout was
// removed. The legacy container should still be reclaimed under actual flocks.
func TestSandboxCleanupReclaimsLegacyContainerWithoutCheckout(t *testing.T) {
	root := t.TempDir()
	log := installCleanupLockFakeDocker(t, root, "missing-workspace", "agentflow-missing-workspace")
	m := NewManager(root)
	removed, err := m.ReclaimDockerSandboxes(context.Background(), nil)
	if err != nil || removed != 1 {
		t.Fatalf("stale container was not reclaimed: removed=%d err=%v", removed, err)
	}
	actions, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(actions), "agentflow-missing-workspace") {
		t.Fatalf("Docker container removal not reached: %q err=%v", actions, err)
	}
	if _, err := os.Stat(os.Getenv("CLEANUP_PROBE_ACQUIRED")); !os.IsNotExist(err) {
		t.Fatalf("another process accessed the stale run flock during Docker removal: %v", err)
	}
}

func TestSandboxCleanupReclaimsLegacyCacheWithoutCheckout(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root)
	if err := os.MkdirAll(m.dependencyCacheRoot("cache-only"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := m.DestroyRun("cache-only"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.dependencyCacheRoot("cache-only")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy cache was not reclaimed: %v", err)
	}
}
