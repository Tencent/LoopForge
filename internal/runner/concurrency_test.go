package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestPersonalRunnerFollowsWorkspaceLimit(t *testing.T) {
	server, s, _ := newDaemonTestServer(t)
	const token = "owner-test-token"
	if err := s.PutAPIToken(domain.APIToken{ID: "owner", UserID: 1, TokenHash: fmt.Sprintf("%x", sha256.Sum256([]byte(token)))}); err != nil {
		t.Fatal(err)
	}
	owner := NewClient(server.URL)
	owner.SetSession(token)
	var bind struct{ Code string }
	if err := owner.do(t.Context(), http.MethodPost, "/api/runners/bind-codes", nil, &bind); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		ServerURL: server.URL, BootstrapToken: bind.Code, StatePath: filepath.Join(t.TempDir(), "state.json"),
		DefaultWorkspaceRoot: t.TempDir(), MaxConcurrency: 1, DisableAutoUpdate: true, HeartbeatInterval: time.Hour,
	}
	first, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.ensureRegistered(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := first.taskConcurrency(); got != domain.DefaultRunnerRunLimit {
		t.Fatalf("registration limit = %d", got)
	}
	id := first.runnerID()
	setLimit := func(limit int) {
		t.Helper()
		if err := owner.do(t.Context(), http.MethodPut, "/api/runners/"+id+"/run-limit", map[string]int{"runLimit": limit}, nil); err != nil {
			t.Fatal(err)
		}
	}
	first.disconnect(t.Context())
	setLimit(5)

	// Simulate an upgraded service restarting with its saved session and
	// legacy -concurrency 1. Hold six distinct workspaces during preparation.
	cfg.BootstrapToken = ""
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var gates []*sync.RWMutex
	for i := range 6 {
		runID := fmt.Sprintf("run-%d", i)
		gate := d.workspaceGate(runID)
		gate.Lock()
		gates = append(gates, gate)
		if err := s.PutRun(domain.Run{
			ID: runID, Status: "running",
			ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: id, ResponsibleUserID: 1},
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.PutRunnerTask(domain.RunnerTask{
			ID: fmt.Sprintf("task-%d", i), RunID: runID, RunnerID: id, Workspace: "runs/" + runID,
			Provider: mockProviderKind, CreatedAt: time.Now().Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatal(err)
		}
	}
	release := sync.OnceFunc(func() {
		for _, gate := range gates {
			gate.Unlock()
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	defer func() {
		release()
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitFor(t, 5*time.Second, "five concurrent tasks after restart", func() bool {
		current, _ := s.Runner(id)
		return d.wsOnline.Load() && current.MaxConcurrency == 5 && atomic.LoadInt32(&d.running) == 5
	})
	if sixth, _ := s.RunnerTask("task-5"); sixth.Status != domain.RunnerTaskQueued {
		t.Fatalf("sixth task = %s, want queued", sixth.Status)
	}

	// The long heartbeat interval makes this exercise the control socket.
	setLimit(2)
	waitFor(t, 3*time.Second, "lower limit reported", func() bool {
		current, _ := s.Runner(id)
		return current.MaxConcurrency == 2 && current.RunLimit == 2
	})
	if d.claimCapacity() > 0 || atomic.LoadInt32(&d.running) != 5 {
		t.Fatal("lowering the limit must drain existing tasks without claiming more")
	}
	setLimit(6)
	waitFor(t, 3*time.Second, "sixth task after increasing limit", func() bool {
		return atomic.LoadInt32(&d.running) == 6
	})
	setLimit(0)
	waitFor(t, 3*time.Second, "unlimited capacity", func() bool {
		current, _ := s.Runner(id)
		return current.MaxConcurrency == 0 && d.taskConcurrency() == 0 && d.claimCapacity() > 0
	})
	release()
	waitFor(t, 5*time.Second, "all six tasks completed", func() bool {
		for _, task := range s.RunnerTasks() {
			if task.Status != domain.RunnerTaskSuccess {
				return false
			}
		}
		return atomic.LoadInt32(&d.running) == 0
	})
}

func TestPersonalRunnerRechecksLimitAfterLongPoll(t *testing.T) {
	d := &Daemon{cfg: Config{MaxConcurrency: 3, DisableAutoUpdate: true}, running: 2}
	if d.claimCapacity() != 1 {
		t.Fatal("platform runner or legacy server must preserve local concurrency")
	}
	high, low := 250, 2
	d.applyRunLimit(&high)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ClaimRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Preflight || req.Capacity != high-2 {
			t.Errorf("unexpected claim %+v, %v", req, err)
		}
		d.applyRunLimit(&low)
		_, _ = w.Write([]byte(`{"taskAvailable":true}`))
	}))
	defer server.Close()
	d.client = NewClient(server.URL)
	if _, claimed, err := d.claimTask(t.Context(), []string{mockProviderKind}, d.claimCapacity()); err != nil || claimed || d.claimCapacity() != 0 {
		t.Fatalf("claim after shrink: claimed=%v capacity=%d err=%v", claimed, d.claimCapacity(), err)
	}
}

func TestRunnerUpgradeWhileWaitingForTask(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rollback bool
	}{
		{"upgrade", false},
		{"upgrade after rollback", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &Daemon{cfg: Config{MaxConcurrency: 4, DisableAutoUpdate: true}, running: 1}
			var upgraded atomic.Bool
			var leases atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/runners/heartbeat":
					if upgraded.Load() {
						fmt.Fprint(w, `{"ok":true,"runLimit":1}`)
					} else {
						fmt.Fprint(w, `{"ok":true}`)
					}
				case runnerTaskClaimPath:
					var req ClaimRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					// The first poll starts with three free local slots. Switch
					// protocols before making the second task available.
					if !upgraded.Swap(true) {
						if !req.Preflight || req.NoWait || req.Capacity != 3 {
							t.Errorf("initial poll = %+v", req)
						}
						d.heartbeat(r.Context())
					}
					if req.Preflight {
						fmt.Fprint(w, `{"taskAvailable":true}`)
						return
					}
					leases.Add(1)
					if !req.NoWait || req.Capacity != 1 {
						t.Errorf("lease request = %+v", req)
					}
					fmt.Fprint(w, `{"task":{"id":"second"}}`)
				default:
					t.Errorf("unexpected request %s with updates disabled", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			d.client = NewClient(server.URL)
			if tc.rollback {
				unlimited := 0
				d.applyRunLimit(&unlimited)
			}
			d.heartbeat(t.Context())
			claim := func() (*domain.RunnerTask, bool, error) {
				return d.claimTask(t.Context(), []string{mockProviderKind}, d.claimCapacity())
			}
			if task, found, err := claim(); err != nil || found || task != nil || leases.Load() != 0 || d.claimCapacity() != 0 {
				t.Fatalf("claim at new limit: found=%v leases=%d capacity=%d err=%v", found, leases.Load(), d.claimCapacity(), err)
			}
			atomic.AddInt32(&d.running, -1) // first task finished
			if task, found, err := claim(); err != nil || !found || task == nil || task.ID != "second" || leases.Load() != 1 {
				t.Fatalf("claim after release: found=%v leases=%d err=%v", found, leases.Load(), err)
			}
		})
	}
}

func TestRestoredRunnerWaitsForLimitAfterFailedHeartbeat(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct {
		name, response string
		want           int
	}{
		{"personal", `{"ok":true,"runLimit":1}`, 1},
		{"legacy", `{"ok":true}`, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var heartbeats atomic.Int32
			claims := make(chan ClaimRequest, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/runners/heartbeat":
					var report HeartbeatRequest
					if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
						t.Error(err)
					}
					n := heartbeats.Add(1)
					if n <= 2 && report.MaxConcurrency != nil {
						t.Errorf("reported unconfirmed concurrency %d", *report.MaxConcurrency)
					}
					if n == 1 {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					fmt.Fprint(w, tc.response)
				case runnerTaskClaimPath:
					var req ClaimRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						t.Error(err)
					}
					if heartbeats.Load() < 2 {
						t.Error("claimed before the first successful heartbeat")
					}
					claims <- req
					<-ctx.Done()
				default:
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			defer server.Close()
			d, err := New(Config{
				ServerURL: server.URL, BootstrapToken: "fixture", StatePath: filepath.Join(t.TempDir(), "state.json"),
				DefaultWorkspaceRoot: t.TempDir(), DisableAutoUpdate: true, MaxConcurrency: 4, HeartbeatInterval: time.Hour,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := d.saveState(daemonState{RunnerID: "restored", SessionToken: "saved-session", ServerURL: server.URL}); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- d.Run(ctx) }()
			select {
			case req := <-claims:
				if req.Capacity != tc.want {
					t.Errorf("first capacity = %d, want %d", req.Capacity, tc.want)
				}
			case <-ctx.Done():
				t.Error("no claim after heartbeat recovery")
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEmptyHeartbeatDoesNotConfirmLegacyProtocol(t *testing.T) {
	for _, body := range []string{"", "null"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, body)
		}))
		_, err := NewClient(server.URL).Heartbeat(t.Context(), HeartbeatRequest{})
		server.Close()
		if err == nil {
			t.Errorf("accepted empty heartbeat %q", body)
		}
	}
}

func TestRunnerRollbackWhileWaitingForTask(t *testing.T) {
	// One active task fills the local fallback. A preflight started while the
	// server allowed unlimited work must not lease a second task after rollback.
	d := &Daemon{cfg: Config{MaxConcurrency: 1, DisableAutoUpdate: true}, running: 1}
	var beats atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/runners/heartbeat":
			switch beats.Add(1) {
			case 1, 4:
				fmt.Fprint(w, `{"ok":true,"runLimit":0}`)
			case 2:
				w.WriteHeader(http.StatusServiceUnavailable)
			default:
				fmt.Fprint(w, `{"ok":true}`)
			}
		case runnerTaskClaimPath:
			var req ClaimRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Preflight {
				t.Error("attempted to claim after rollback")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			for range 3 {
				d.heartbeat(r.Context())
			}
			fmt.Fprint(w, `{"taskAvailable":true}`)
		}
	}))
	defer server.Close()
	d.client = NewClient(server.URL)
	d.heartbeat(t.Context())
	d.heartbeat(t.Context()) // a failed request must preserve the known limit
	if d.taskConcurrency() != 0 {
		t.Fatal("lost personal limit after 503")
	}
	d.heartbeat(t.Context()) // a single older instance during a rolling deployment
	if d.taskConcurrency() != 0 {
		t.Fatal("one legacy response cleared the personal limit")
	}
	if _, claimed, err := d.claimTask(t.Context(), []string{mockProviderKind}, d.claimCapacity()); err != nil || claimed {
		t.Fatalf("claim after rollback: claimed=%v, err=%v", claimed, err)
	}
	if d.taskConcurrency() != 1 || d.claimCapacity() != 0 {
		t.Fatalf("rollback left concurrency=%d, capacity=%d", d.taskConcurrency(), d.claimCapacity())
	}
}
