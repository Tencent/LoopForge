package repo

import "testing"

// Use only for single-connection fixtures. Pending deliveries and active runs
// are visible to unrelated queue consumers if left in the shared MySQL suite.
func rollbackBotFixture(t *testing.T, store *Store) *Store {
	t.Helper()
	tx := store.DB.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() {
		if err := tx.Rollback().Error; err != nil {
			t.Errorf("rollback bot fixture: %v", err)
		}
	})
	return newStore(tx)
}

// pinDBClock fixes the database clock used for Bot leases at start (epoch
// microseconds) and returns a function that advances it.
func pinDBClock(t *testing.T, start int64) func(deltaUS int64) {
	t.Helper()
	dbClockOverrideUS.Store(start)
	t.Cleanup(func() { dbClockOverrideUS.Store(0) })
	return func(delta int64) { dbClockOverrideUS.Add(delta) }
}
