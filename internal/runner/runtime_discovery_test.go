//go:build linux || darwin

package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestRuntimeDiscoveryBoundsAndCancelsProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var attempted, finished atomic.Int32
		var returned atomic.Bool
		go func() {
			scanProviders(ctx, 3*runtimeProbeConcurrency, func(i int) {
				attempted.Add(1)
				<-ctx.Done()
				finished.Add(1)
			})
			returned.Store(true)
		}()
		synctest.Wait()
		if attempted.Load() != runtimeProbeConcurrency || returned.Load() {
			t.Errorf("active probes=%d, discovery returned=%v", attempted.Load(), returned.Load())
		}
		cancel()
		synctest.Wait()
		if attempted.Load() != runtimeProbeConcurrency || finished.Load() != runtimeProbeConcurrency || !returned.Load() {
			t.Fatalf("cancellation started or leaked a probe: attempted=%d finished=%d returned=%v",
				attempted.Load(), finished.Load(), returned.Load())
		}
	})
}

func TestRunnerStartupScansOnceAndRefreshesOnResume(t *testing.T) {
	root := t.TempDir()
	logPath := filepath.Join(root, "versions")
	t.Setenv("LOOPFORGE_TEST_VERSIONS", logPath)
	binaries := map[string]string{}
	for _, spec := range defaultProviders {
		path := filepath.Join(root, spec.Binary)
		binaries[spec.Kind] = path
		script := "#!/bin/sh\nprintf 'probe\\n' >> \"$LOOPFORGE_TEST_VERSIONS\"\nprintf '%s\\n' \"$LOOPFORGE_TEST_VERSION\"\n"
		if err := os.WriteFile(path, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var registrations atomic.Int32
	claims := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runners/register":
			registrations.Add(1)
			var req RegisterRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Runtimes) != len(defaultProviders)+2 {
				t.Errorf("bad advertised inventory: %d, %v", len(req.Runtimes), err)
			}
			_ = json.NewEncoder(w).Encode(RegisterResponse{RunnerID: "fixture", SessionToken: "test", ExpiresAt: time.Now().Add(time.Hour)})
		case runnerTaskClaimPath:
			select {
			case claims <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	cfg := Config{ServerURL: server.URL, BootstrapToken: "test", StatePath: filepath.Join(root, "state.json"), ExtraBinaries: binaries,
		DisableAutoUpdate: true, DefaultWorkspaceRoot: filepath.Join(root, "workspaces")}
	for _, version := range []string{"1.0.0", "2.0.0"} {
		t.Setenv("LOOPFORGE_TEST_VERSION", version)
		if err := os.WriteFile(logPath, nil, 0600); err != nil {
			t.Fatal(err)
		}
		daemon, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		done := make(chan error, 1)
		go func() { done <- daemon.Run(ctx) }()
		select {
		case err := <-done:
			cancel()
			t.Fatalf("exited before claim: %v", err)
		case <-ctx.Done():
			cancel()
			t.Fatal("did not reach first claim")
		case <-claims:
			cancel()
			<-done
		}
		logs, err := os.ReadFile(logPath)
		runtimes := daemon.currentRuntimes()
		if err != nil || len(runtimes) != len(defaultProviders)+2 || bytes.Count(logs, []byte("probe")) != len(defaultProviders) {
			t.Fatalf("version %s: log=%q err=%v runtimes=%d", version, logs, err, len(runtimes))
		}
		for i, spec := range defaultProviders {
			if rt := runtimes[i+2]; rt.Provider != spec.Kind || rt.Version != version {
				t.Errorf("runtime %d=%+v, want %s version %s", i, rt, spec.Kind, version)
			}
		}
		cfg.BootstrapToken = ""
	}
	if registrations.Load() != 1 {
		t.Fatalf("saved session triggered %d registrations", registrations.Load())
	}
}
