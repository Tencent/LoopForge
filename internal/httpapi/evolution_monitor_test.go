package httpapi

import (
	"context"
	"sync"
	"testing"
	"time"

	"agentflow/internal/repo"
)

func TestEvolutionReplayMonitorLifecycle(t *testing.T) {
	for _, mode := range []string{"unmanaged", "context", "waiting-gate", "already-closed"} {
		t.Run(mode, func(t *testing.T) {
			s, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			h := newEvolutionHandlers(&deps{repo: s})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var gate chan struct{}
			if mode == "waiting-gate" {
				gate = make(chan struct{})
			}
			if mode == "already-closed" {
				s.Close()
			}
			done := make(chan struct{})
			go func() { defer close(done); h.monitorReplays(ctx, gate) }()
			started := func() bool {
				h.sopBatchM.Lock()
				defer h.sopBatchM.Unlock()
				return !h.sopBatchAt.IsZero()
			}
			if mode == "unmanaged" || mode == "context" {
				deadline := time.Now().Add(2 * time.Second)
				for !started() && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
				if !started() {
					t.Fatal("initial sweep never ran")
				}
			}
			if mode == "context" {
				cancel()
			} else {
				// Concurrent Close calls all wait for a monitor to finish.
				var wg sync.WaitGroup
				for i := 0; i < 3; i++ {
					wg.Add(1)
					go func() { defer wg.Done(); s.Close() }()
				}
				wg.Wait()
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("replay monitor outlived cancellation or database close")
			}
			if (mode == "already-closed" || mode == "waiting-gate") && started() {
				t.Fatal("swept before recovery ownership")
			}
		})
	}
	var empty repo.Store
	empty.Close()
	empty.Close()
}
