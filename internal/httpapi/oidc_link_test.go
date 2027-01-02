package httpapi

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"agentflow/internal/repo"
)

// Upstream's feature/enterprise-sso records (issuer, subject) -> user but ships
// no writer, so a verified identity that nobody linked can only sign in after
// an operator edits oidc_identities by hand. These tests pin the link paths
// that close that gap.
func TestOIDCLinkBindsIdentityToTheAccountThatProvedItsPassword(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	alice, err := store.CreateLocalAccount("alice", "alice-password", false)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := store.CreateLocalAccount("bob", "bob-password", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "alice-sub", alice.ID, "self-service", now); err != nil {
		t.Fatal(err)
	}
	linked, err := store.UserByOIDCIdentity(context.Background(), "https://idp.test", "alice-sub")
	if err != nil {
		t.Fatalf("linked identity does not resolve: %v", err)
	}
	if linked.ID != alice.ID {
		t.Fatalf("identity resolved to %d, want %d", linked.ID, alice.ID)
	}

	// Re-pointing an identity that already belongs to someone else is refused
	// rather than silently moved: that would hand over an account.
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "alice-sub", bob.ID, "self-service", now); err == nil {
		t.Fatal("identity was moved to another account")
	}
	// Linking the same pair again stays idempotent.
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "alice-sub", alice.ID, "self-service", now.Add(time.Minute)); err != nil {
		t.Fatalf("idempotent relink failed: %v", err)
	}
	// A different subject is a different identity even under one issuer.
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "bob-sub", bob.ID, "self-service", now); err != nil {
		t.Fatal(err)
	}
}

func TestOIDCUnlinkFallsBackToPasswordAndKeepsTheAccount(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	alice, err := store.CreateLocalAccount("alice", "alice-password", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "alice-sub", alice.ID, "self-service", now); err != nil {
		t.Fatal(err)
	}

	removed, err := store.DeleteOIDCIdentityByUser(context.Background(), alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("removed %d identities, want 1", removed)
	}
	if _, err := store.UserByOIDCIdentity(context.Background(), "https://idp.test", "alice-sub"); err == nil {
		t.Fatal("identity still resolves after unlink")
	}
	// The account itself survives: unlinking a sign-in method is not deletion.
	stored, ok := store.User(alice.ID)
	if !ok || stored.ID != alice.ID {
		t.Fatalf("account disappeared after unlink: %+v", stored)
	}
	if !store.CheckLocalPassword(alice.ID, "alice-password") {
		t.Fatal("password stopped working after unlink")
	}
}

func TestOIDCIdentitiesListIsScopedToOneAccount(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	alice, err := store.CreateLocalAccount("alice", "alice-password", false)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := store.CreateLocalAccount("bob", "bob-password", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "alice-sub", alice.ID, "self-service", now); err != nil {
		t.Fatal(err)
	}
	if err := store.LinkOIDCIdentity(context.Background(), "https://idp.test", "bob-sub", bob.ID, "self-service", now); err != nil {
		t.Fatal(err)
	}

	links, err := store.OIDCIdentitiesByUser(context.Background(), alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Subject != "alice-sub" {
		t.Fatalf("alice sees %+v, want only her own identity", links)
	}
}

// Two sign-ins can reach the callback at the same moment; the primary key on
// (issuer, subject) lets exactly one win, and the loser must see the same
// "already linked" answer the sequential path gives rather than a driver error.
func TestOIDCLinkConcurrentAttemptsYieldOneConflict(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	alice, err := store.CreateLocalAccount("alice", "alice-password", false)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := store.CreateLocalAccount("bob", "bob-password", false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, id := range []int64{alice.ID, bob.ID} {
		wg.Add(1)
		go func(userID int64) {
			defer wg.Done()
			errs <- store.LinkOIDCIdentity(context.Background(), "https://idp.test", "contended-sub", userID, "self-service", now)
		}(id)
	}
	wg.Wait()
	close(errs)

	var ok, conflict int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, repo.ErrOIDCIdentityLinked):
			conflict++
		default:
			t.Fatalf("concurrent link returned a driver error: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("got %d successes and %d conflicts, want one of each", ok, conflict)
	}
}
