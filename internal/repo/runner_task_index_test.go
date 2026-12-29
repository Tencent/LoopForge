package repo

import (
	"slices"
	"testing"
)

// The sweeper, active-task lookups and capacity checks must be able to
// select active statuses without scanning the finished task history.
func TestRunnerTaskLeaseIndexStartsWithStatus(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	var columns []string
	if err := store.DB.Raw("SELECT name FROM pragma_index_info('idx_runner_tasks_lease') ORDER BY seqno").Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(columns, []string{"status", "lease_until"}) {
		t.Fatalf("lease index = %v, want status then lease_until", columns)
	}
}
