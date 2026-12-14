package runtime

import (
	"context"
	"testing"
	"time"
)

func TestRepositoryCacheIdlePolicy(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    time.Duration
		invalid bool
	}{
		{"", 720 * time.Hour, false}, {"0", 0, false}, {" 48h ", 48 * time.Hour, false}, {"1h", 0, true}, {"-1h", 0, true}, {"no", 0, true},
	} {
		d, err := repositoryCacheIdle(tc.raw)
		if d != tc.want || (err != nil) != tc.invalid {
			t.Errorf("idle %q: got %v %v", tc.raw, d, err)
		}
	}
}
func TestCacheMaintenanceRespectsShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	n := 0
	runCacheMaintenance(ctx, 0, time.Millisecond, func(context.Context) {
		n++
		if n == 2 {
			cancel()
		}
	})
	runCacheMaintenance(ctx, 0, time.Millisecond, func(context.Context) { t.Fatal("scan after shutdown") })
	if n != 2 {
		t.Fatalf("scan count %d", n)
	}
}
