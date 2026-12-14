package httpapi

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
)

func TestCodeBuddyDiscoverySharesOnlyMatchingWork(t *testing.T) {
	stubCLIModelDiscovery(t)
	synctest.Test(t, func(t *testing.T) {
		var probes atomic.Int32
		release := make(chan struct{})
		discoverCLIModels = func(ctx context.Context, env, key string) []string {
			probes.Add(1)
			select {
			case <-ctx.Done():
				return nil
			case <-release:
				return []string{env + "-" + key}
			}
		}
		// A canceled owner must not poison the negative cache, and a canceled
		// waiter must not have to wait for the process it does not own.
		owner, stop := context.WithCancel(t.Context())
		go refreshCLIModels(owner, "ioa", "first")
		synctest.Wait()
		waiter, leave := context.WithCancel(t.Context())
		var left atomic.Bool
		go func() { refreshCLIModels(waiter, "ioa", "first"); left.Store(true) }()
		for range 8 {
			go refreshCLIModels(t.Context(), "ioa", "first")
		}
		go refreshCLIModels(t.Context(), "ioa", "second")
		go refreshCLIModels(t.Context(), "intl", "first")
		synctest.Wait()
		leave()
		synctest.Wait()
		if probes.Load() != 3 || !left.Load() {
			t.Errorf("probes=%d want 3, canceled waiter returned=%t", probes.Load(), left.Load())
		}
		stop()
		synctest.Wait()
		close(release)
		synctest.Wait()
		if probes.Load() != 4 {
			t.Fatalf("owner replacement started %d total probes, want 4", probes.Load())
		}
		for _, tc := range [][2]string{{"ioa", "first"}, {"ioa", "second"}, {"intl", "first"}} {
			if got := cachedCLIModels(tc[0], tc[1]); !slices.Equal(got, []string{tc[0] + "-" + tc[1]}) {
				t.Errorf("cross-account or missing catalog: %v", got)
			}
		}
	})
}

func TestCodeBuddyInstallReleasesWaitersBeforeOldProbeFinishes(t *testing.T) {
	stubCLIModelDiscovery(t)
	synctest.Test(t, func(t *testing.T) {
		var probes atomic.Int32
		release := make(chan struct{})
		discoverCLIModels = func(context.Context, string, string) []string {
			if probes.Add(1) == 1 {
				<-release
				return []string{"old"}
			}
			return []string{"new"}
		}
		go refreshCLIModels(t.Context(), "ioa", "first")
		synctest.Wait()
		go refreshCLIModels(t.Context(), "ioa", "first")
		synctest.Wait()
		forgetCLIModels()
		synctest.Wait()
		if got := cachedCLIModels("ioa", "first"); !slices.Equal(got, []string{"new"}) {
			t.Errorf("waiting for stale CLI after install: %v", got)
		}
		close(release)
		synctest.Wait()
		if got := cachedCLIModels("ioa", "first"); !slices.Equal(got, []string{"new"}) {
			t.Errorf("stale result overwrote installation: %v", got)
		}
	})
}

func TestAssistantGatewayDiscoveryOverlapsAndKeepsPickerOrder(t *testing.T) {
	previous := assistantEngineDiscover
	t.Cleanup(func() { assistantEngineDiscover = previous })
	synctest.Test(t, func(t *testing.T) {
		user := domain.User{CodexAPIKey: "one", CodexBaseURL: "https://one.example", ClaudeCodeAPIKey: "two", ClaudeCodeBaseURL: "https://two.example"}
		defer invalidateAssistantEngineDiscoveryCache(user)
		var probes atomic.Int32
		assistantEngineDiscover = func(ctx context.Context, engine string, anthropic bool, key, endpoint string) ([]assistantDiscoveredModel, error) {
			probes.Add(1)
			delay := time.Second
			if engine == assistantEngineCodex {
				delay = 2 * time.Second
			}
			time.Sleep(delay)
			return []assistantDiscoveredModel{{ID: "ready"}}, nil
		}
		started := time.Now()
		var results [8][]assistantModel
		for i := range results {
			go func() { results[i], _ = assistantEngineModels(t.Context(), user, nil, nil) }()
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if probes.Load() != 2 || time.Since(started) != 2*time.Second {
			t.Fatalf("probes=%d elapsed=%s", probes.Load(), time.Since(started))
		}
		for _, models := range results {
			if len(models) != 2 || models[0].ID != "codex:ready" || models[1].ID != "claude-code:ready" {
				t.Errorf("independent gateways must complete together in picker order: %v", models)
			}
		}
	})
}

func TestAssistantGatewayInvalidationDuringDiscovery(t *testing.T) {
	previous := assistantEngineDiscover
	t.Cleanup(func() { assistantEngineDiscover = previous })
	synctest.Test(t, func(t *testing.T) {
		user := domain.User{CodexAPIKey: "one", CodexBaseURL: "https://one.example"}
		defer invalidateAssistantEngineDiscoveryCache(user)
		var probes atomic.Int32
		release := make(chan struct{})
		assistantEngineDiscover = func(context.Context, string, bool, string, string) ([]assistantDiscoveredModel, error) {
			if probes.Add(1) == 1 {
				<-release
				return []assistantDiscoveredModel{{ID: "old"}}, nil
			}
			return []assistantDiscoveredModel{{ID: "new"}}, nil
		}
		read := func() []assistantDiscoveredModel {
			return assistantDiscoveredModelsFor(t.Context(), user, assistantEngineCodex).models
		}
		go read()
		synctest.Wait()
		invalidateAssistantEngineDiscoveryCache(user)
		fresh := read()
		close(release)
		synctest.Wait()
		for _, got := range [][]assistantDiscoveredModel{fresh, read()} {
			if len(got) != 1 || got[0].ID != "new" {
				t.Fatalf("stale catalog after refresh: %v", got)
			}
		}
	})
}
