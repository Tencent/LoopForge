package gitwork

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestIdentityLockDoesNotRetainWorkspaces(t *testing.T) {
	for i := 0; i < 8; i++ {
		dir := initTestIdentityRepo(t)
		if err := EnsureLocalIdentity(t.Context(), dir, "Test", "test@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	localIdentityLocks.mu.Lock()
	defer localIdentityLocks.mu.Unlock()
	if n := len(localIdentityLocks.entries); n != 0 {
		t.Fatalf("%d idle entries retained", n)
	}
}

func TestIdentityLockWaitHonorsContext(t *testing.T) {
	dir := initTestIdentityRepo(t)
	unlock, err := localIdentityLocks.Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- EnsureLocalIdentity(ctx, dir, "Test", "test@example.com") }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("identity write blocked after context expired")
	}
}
