package repo

import (
	"errors"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
)

func TestEvolutionAssetGateMySQLReentry(t *testing.T) {
	stores, id := admissionMySQLStores(t)
	kind := domain.EvoAssetRule
	t.Cleanup(func() {
		if err := stores[0].DB.Where("asset_kind = ? AND asset_id = ?", kind, id).Delete(&evoAssetGateRow{}).Error; err != nil {
			t.Error(err)
		}
	})
	// Pre-existing gates are the common case. A first writer rolling back
	// must release the same gate so all subsequent callers can enter it.
	noOp := func(*EvolutionRepo) error { return nil }
	if err := stores[0].assetTx(kind, id, noOp); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback asset transaction")
	if err := stores[0].assetTx(kind, id, func(*EvolutionRepo) error { return rollback }); !errors.Is(err, rollback) {
		t.Fatalf("rollback: %v", err)
	}
	const n = 16
	var calls atomic.Int32
	results := make(chan error, n)
	start := make(chan struct{})
	for i := range n {
		go func() {
			<-start
			results <- stores[i%2].assetTx(kind, id, func(tr *EvolutionRepo) error {
				calls.Add(1)
				var row evoAssetGateRow
				return tr.DB.Where("asset_kind = ? AND asset_id = ?", kind, id).Take(&row).Error
			})
		}()
	}
	close(start)
	for range n {
		if err := <-results; err != nil {
			t.Errorf("gate: %v", err)
		}
	}
	if got := calls.Load(); got != n {
		t.Fatalf("entered %d times, want %d", got, n)
	}
}
