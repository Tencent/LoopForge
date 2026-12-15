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
