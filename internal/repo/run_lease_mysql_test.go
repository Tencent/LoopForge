package repo

import (
	"errors"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

// Issue a renewal on a second connection while the run row is locked.
// The deadline must cover the full TTL after the lock is released.
func TestMySQLRunRenewalDoesNotSpendTTLWaitingForLock(t *testing.T) {
	stores, id := admissionMySQLStores(t)
	writer, heartbeat := stores[0], stores[1]
	admissionMySQLCleanup(t, writer, []string{id})
	run := putLeaseTestRun(t, writer, id)
	if err := writer.TryAcquireRunLease(id, "owner", run.Generation, time.Minute); err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	var once sync.Once
	start := func(tx *gorm.DB) {
		if tx.Statement.Table == "runs" {
			once.Do(func() { close(entered) })
		}
	}
	if err := heartbeat.DB.Callback().Query().Before("gorm:query").Register("test:renew-read", start); err != nil {
		t.Fatal(err)
	}
	if err := heartbeat.DB.Callback().Update().Before("gorm:update").Register("test:renew-write", start); err != nil {
		t.Fatal(err)
	}
	const ttl = 5 * time.Second
	var released time.Time
	done := make(chan error, 1)
	err := writer.DB.Transaction(func(tx *gorm.DB) error {
		locked, err := writer.takeRunForUpdate(tx, id)
		if err != nil {
			return err
		}
		go func() { done <- heartbeat.RenewRunLease(id, "owner", locked.Generation, ttl) }()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			return errors.New("renewal did not start")
		}
		select {
		case err := <-done:
			t.Errorf("renewal returned while row locked: %v", err)
			return errors.New("expected row lock")
		case <-time.After(200 * time.Millisecond):
		}
		released = time.Now().UTC()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got, ok := writer.RunState(id)
	if !ok || got.LeaseUntil.Before(released.Add(ttl-5*time.Millisecond)) {
		t.Fatalf("lease remaining at release: %v, want full %v", got.LeaseUntil.Sub(released), ttl)
	}
}
