package httpapi

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

// The same generator also supplies the primary key for generation diagnostics.
func TestAssistantSessionIDsInOneClockTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var ids [64]string
		var wg sync.WaitGroup
		for i := range ids {
			wg.Go(func() { ids[i] = newAssistantSessionID() })
		}
		wg.Wait()
		seen := make(map[string]bool)
		for _, id := range ids {
			if !strings.HasPrefix(id, "af") || len(id) > 64 || assistantRecordID(id) != id {
				t.Fatalf("invalid conversation ID %q", id)
			}
			key := strings.ToLower(id) // MySQL keys are case insensitive.
			if seen[key] {
				t.Fatal("two concurrent turns received the same ID")
			}
			seen[key] = true
		}
	})
}
