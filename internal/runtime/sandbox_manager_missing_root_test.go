package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Legacy tests that manually materialize a checkout must also materialize the
// two flock files normally created by AcquireRun. The cleanup path itself is
// deliberately forbidden from creating either lock.
func seedManagedSandboxLocks(t *testing.T, root string, names ...string) {
	t.Helper()
	lockDir := filepath.Join(root, sandboxLockDir)
	if err := os.MkdirAll(lockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		id := safeID(name)
		for _, lock := range []string{id + ".lock", ".workspace-use-" + id + ".lock"} {
			f, err := os.OpenFile(filepath.Join(lockDir, lock), os.O_CREATE|os.O_RDWR, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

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

// Unknown legacy/orphan directories lack the managed run and workspace-use
// flocks. Conservatively retain them for a controlled maintenance GC.
func TestSandboxUntrackedLegacyWorkspaceIsRetained(t *testing.T) {
	root := t.TempDir()
	orphan := filepath.Join(root, "legacy-untracked")
	if err := os.Mkdir(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	removed, err := NewManager(root).ReclaimExcept(nil)
	if err != nil || removed != 0 {
		t.Fatalf("untracked workspace must not be reaped without its flock: removed=%d err=%v", removed, err)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("legacy workspace unexpectedly deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, sandboxLockDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("untracked workspace cleanup created a lock namespace: stat err=%v", err)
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
