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

// Two API instances may see the same gate. A stale decision may not install
// or even transiently publish a lease on the winning instance's run.
func TestMySQLWaitingDecisionAndLeaseAreAtomic(t *testing.T) {
	stores, prefix := admissionMySQLStores(t)
	writer, other := stores[0], stores[1]
	for _, state := range []string{"cancelled", "failed", "running", "paused", "held", "expired", "waiting"} {
		t.Run(state, func(t *testing.T) {
			id := prefix + "-" + state
			admissionMySQLCleanup(t, writer, []string{id})
			putLeaseTestRun(t, writer, id)
			if err := writer.DB.Model(&runRow{}).Where("id = ?", id).UpdateColumn("status", "waiting").Error; err != nil {
				t.Fatal(err)
			}
			decision, ok := writer.RunState(id)
			if !ok {
				t.Fatal("missing gate")
			}
			decision.Status = "running"
			denied := ErrRunDecisionStale
			switch state {
			case "waiting":
				denied = nil
			case "held", "expired":
				if err := other.TryAcquireRunLease(id, "previous", decision.Generation, time.Minute); err != nil {
					t.Fatal(err)
				}
				if state == "expired" {
					if err := other.DB.Model(&runRow{}).Where("id = ?", id).UpdateColumn("lease_until", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
						t.Fatal(err)
					}
					denied = nil
				} else {
					denied = ErrRunLeaseHeld
				}
				decision, ok = writer.RunState(id)
				if !ok {
					t.Fatal("missing leased gate")
				}
				decision.Status = "running"
			case "paused":
				if err := other.DB.Model(&runRow{}).Where("id = ?", id).UpdateColumn("pause_requested", true).Error; err != nil {
					t.Fatal(err)
				}
			default:
				if err := other.DB.Model(&runRow{}).Where("id = ?", id).UpdateColumns(map[string]any{"status": state, "revision": gorm.Expr("revision+1")}).Error; err != nil {
					t.Fatal(err)
				}
			}
			before, ok := other.RunState(id)
			if !ok {
				t.Fatal("missing run")
			}
			if err := writer.PutWaitingRunWithLease(decision, "decider", time.Minute, false); !errors.Is(err, denied) {
				t.Fatalf("got %v, want %v", err, denied)
			}
			after, ok := other.RunState(id)
			if !ok {
				t.Fatal("missing decision")
			}
			if denied != nil {
				if after.Status != before.Status || after.Revision != before.Revision || after.OwnerInstanceID != before.OwnerInstanceID || !after.LeaseUntil.Equal(before.LeaseUntil) || after.Generation != before.Generation || after.PauseRequested != before.PauseRequested {
					t.Fatal("failed decision changed the row")
				}
			} else if after.Status != "running" || after.OwnerInstanceID != "decider" || after.Generation != before.Generation+1 || !after.LeaseUntil.After(time.Now()) {
				t.Fatal("decision did not install a fresh lease")
			}
		})
	}
}
