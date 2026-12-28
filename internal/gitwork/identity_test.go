package gitwork

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func initTestIdentityRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := C(context.Background(), dir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init: %v", err)
	}
	return dir
}

func TestEnsureLocalIdentityConcurrentNoLockFailure(t *testing.T) {
	t.Parallel()
	dir := initTestIdentityRepo(t)
	ctx := context.Background()

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := EnsureLocalIdentity(ctx, dir, "LoopForge Reviewer", "reviewer@example.com"); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent EnsureLocalIdentity failed: %v", err)
	}
	name, ok := readLocalConfigValue(ctx, dir, "user.name")
	if !ok || name != "LoopForge Reviewer" {
		t.Fatalf("user.name = %q (ok=%v)", name, ok)
	}
	email, ok := readLocalConfigValue(ctx, dir, "user.email")
	if !ok || email != "reviewer@example.com" {
		t.Fatalf("user.email = %q (ok=%v)", email, ok)
	}
}

func TestEnsureLocalIdentitySkipsWriteWhenAlreadyMatching(t *testing.T) {
	t.Parallel()
	dir := initTestIdentityRepo(t)
	ctx := context.Background()

	if err := EnsureLocalIdentity(ctx, dir, "Alice", "alice@example.com"); err != nil {
		t.Fatalf("initial EnsureLocalIdentity: %v", err)
	}
	// Hold .git/config.lock to prove read-only fast path never acquires a write lock.
	lockPath := filepath.Join(dir, ".git", "config.lock")
	if err := os.WriteFile(lockPath, []byte("held"), 0o600); err != nil {
		t.Fatalf("create config.lock: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(lockPath) })

	if err := EnsureLocalIdentity(ctx, dir, "Alice", "alice@example.com"); err != nil {
		t.Fatalf("read-only fast path should succeed while config.lock exists: %v", err)
	}
}

func TestEnsureLocalIdentityRetriesTransientConfigLock(t *testing.T) {
	t.Parallel()
	dir := initTestIdentityRepo(t)
	ctx := context.Background()

	lockPath := filepath.Join(dir, ".git", "config.lock")
	if err := os.WriteFile(lockPath, []byte("other-process"), 0o600); err != nil {
		t.Fatalf("create config.lock: %v", err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		_ = os.Remove(lockPath)
	}()

	if err := EnsureLocalIdentity(ctx, dir, "Bob", "bob@example.com"); err != nil {
		t.Fatalf("EnsureLocalIdentity should recover from transient config.lock: %v", err)
	}
	name, ok := readLocalConfigValue(ctx, dir, "user.name")
	if !ok || name != "Bob" {
		t.Fatalf("user.name = %q (ok=%v)", name, ok)
	}
}
