package opensandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testConfig(t *testing.T) *Config {
	t.Helper()
	for k, v := range map[string]string{
		"MAX_SIZE": "", "BWRAP_PROC": "", "CA_FILE": "", "ENDPOINT": "https://cloud.invalid/v1", "API_KEY": strings.Repeat("x", 32), "SERVER": "", "RUNNER_SERVER": "https://lf.invalid", "POOL": "test-a", "IMAGE": "lf/runner:test", "SIZE": "1", "TTL": "1h", "CPU": "", "MEMORY": "",
	} {
		t.Setenv("AGENTFLOW_OPENSANDBOX_"+k, v)
	}
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_LABEL", "pool=osb")
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS", "project1")
	t.Setenv("AGENTFLOW_LOCAL_EXECUTION", "false")
	cfg, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}
func TestOpenSandboxConfig(t *testing.T) {
	c := testConfig(t)
	now := time.Now()
	id, token := c.issue(now)
	got, label, ok := c.Verify(token, now)
	if !ok || got != id || label != c.label {
		t.Fatal("ticket mismatch")
	}
	if _, _, ok = c.Verify(token, now.Add(startup)); ok {
		t.Fatal("expired token")
	}
	if _, _, ok = c.Verify(token+"f", now); ok {
		t.Fatal("tampered token")
	}
	c.pool = "other"
	if _, _, ok = c.Verify(token, now); ok {
		t.Fatal("cross pool")
	}
	for k, v := range map[string]string{"BWRAP_PROC": "host", "API_KEY": "short", "RUNNER_SERVER": "http://invalid", "ENDPOINT": "https://user:foo@cloud.invalid/v1", "POOL": "bad pool", "SIZE": "33", "TTL": "1s", "CPU": "-1", "MEMORY": "1GB", "IMAGE": ""} {
		t.Run(k, func(t *testing.T) {
			t.Setenv("AGENTFLOW_OPENSANDBOX_"+k, v)
			if _, err := FromEnv(); err == nil {
				t.Fatal("accepted invalid " + k)
			}
		})
	}
	t.Setenv("AGENTFLOW_LOCAL_EXECUTION", "true")
	if _, err := FromEnv(); err == nil {
		t.Fatal("unsafe fallback accepted")
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_ENDPOINT", "")
	if cfg, err := FromEnv(); cfg != nil || err != nil {
		t.Fatal("default must be disabled")
	}
}

type registry struct {
	online bool
	load   int64
	err    error
}

func (r *registry) WithRunnerPoolLock(_ context.Context, _ string, work func() error) error {
	return work()
}
func (r *registry) OnlinePoolIDs(_ context.Context, ids []string) (map[string]bool, error) {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = r.online
	}
	return m, r.err
}
func (r *registry) PoolTaskLoads(_ context.Context, ids []string) (map[string]int64, error) {
	m := map[string]int64{}
	for _, id := range ids {
		m[id] = r.load
	}
	return m, r.err
}
func start(t *testing.T, cfg *Config, r *registry, h http.HandlerFunc) *Controller {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	cfg.endpoint = srv.URL + "/v1"
	c := New(cfg, r)
	c.http.Transport = srv.Client().Transport
	return c
}
func TestOpenSandboxTLSLifecycle(t *testing.T) {
	cfg := testConfig(t)
	if cfg.procMode != "private" {
		t.Fatal("unsafe proc default")
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_BWRAP_PROC", "empty")
	cfg, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	reg := &registry{}
	var inventory atomic.Value
	inventory.Store([]sandbox{})
	var creates, renews atomic.Int32
	c := start(t, cfg, reg, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("OPEN-SANDBOX-API-KEY") != cfg.key || r.URL.Query().Has("apiKey") {
			t.Error("API key")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/sandboxes":
			if r.URL.Query().Get("metadata") != "loopforge-pool=test-a" || r.URL.Query().Get("page") != "1" {
				t.Error("filter")
			}
			boxes := inventory.Load().([]sandbox)
			json.NewEncoder(w).Encode(map[string]any{"items": boxes, "pagination": map[string]any{"page": 1, "hasNextPage": false, "totalItems": len(boxes)}})
		case "POST /v1/sandboxes":
			creates.Add(1)
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Metadata, Env, Image, ResourceLimits map[string]string
				Entrypoint                           []string
				Timeout                              int
			}
			if json.Unmarshal(body, &req) != nil || req.Image["uri"] != cfg.image || req.Timeout != 600 || req.ResourceLimits["memory"] != "2Gi" || len(req.Entrypoint) == 0 || req.Entrypoint[0] != "/usr/local/bin/agentflow-runner" || strings.Contains(string(body), cfg.key) {
				t.Error("bad create request")
			}
			id, label, ok := cfg.Verify(req.Env["AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN"], time.Now())
			if !ok || label != cfg.label || id != req.Metadata[runnerKey] || req.Env["AGENTFLOW_SERVER_URL"] != cfg.server || req.Env["AGENTFLOW_BWRAP_PROC"] != "empty" {
				t.Error("enrollment")
			}
			s := sandbox{ID: "box-1", Metadata: req.Metadata, ExpiresAt: time.Now().Add(startup)}
			s.Status.State = "Pending"
			inventory.Store([]sandbox{s})
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(s)
		case "POST /v1/sandboxes/box-1/renew-expiration":
			renews.Add(1)
			var receipt struct {
				ExpiresAt time.Time `json:"expiresAt"`
			}
			if json.NewDecoder(r.Body).Decode(&receipt) != nil || time.Until(receipt.ExpiresAt) < 59*time.Minute {
				t.Error("wrong renewal")
			}
			json.NewEncoder(w).Encode(receipt)
		default:
			t.Errorf("unexpected %v %v", r.Method, r.URL.Path)
			w.WriteHeader(405)
		}
	})
	check := func(n int32) {
		t.Helper()
		if err := c.Reconcile(t.Context()); err != nil {
			t.Fatal(err)
		}
		if creates.Load() != 1 || renews.Load() != n {
			t.Fatalf("creates %d renews %d", creates.Load(), renews.Load())
		}
	}
	check(0)
	c.nextCreate = time.Time{}
	check(0)
	s := inventory.Load().([]sandbox)[0]
	s.Status.State = "Running"
	inventory.Store([]sandbox{s})
	check(0)
	reg.online = true
	check(1)
	cfg.size = 0
	check(1)
	reg.load = 1
	check(2)
	reg.err = errors.New("DB unavailable")
	if err := c.Reconcile(t.Context()); err == nil || renews.Load() != 2 {
		t.Fatal("acted on failed inventory")
	}
}
func TestOpenSandboxFailureModes(t *testing.T) {
	for _, desc := range []string{"malformed", "redirect", "unavailable", "foreign", "unknown", "traversal", "incomplete", "denied", "timeout"} {
		t.Run(desc, func(t *testing.T) {
			cfg := testConfig(t)
			var calls atomic.Int32
			c := start(t, cfg, &registry{online: true}, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) > 1 || r.Method != "GET" {
					t.Error("unsafe follow-up request")
					return
				}
				switch desc {
				case "redirect":
					http.Redirect(w, r, "/redirect", 307)
				case "unavailable":
					http.Error(w, cfg.key, 503)
				case "denied":
					http.Error(w, cfg.key, 403)
				case "malformed":
					fmt.Fprint(w, "{")
				case "timeout":
					<-r.Context().Done()
				case "incomplete":
					fmt.Fprint(w, `{"items":[]}`)
				default:
					id, _ := cfg.issue(time.Now())
					s := sandbox{ID: "box", Metadata: map[string]string{ownerKey: cfg.pool, runnerKey: id}, ExpiresAt: time.Now().Add(time.Minute)}
					s.Status.State = "Running"
					switch desc {
					case "foreign":
						s.Metadata[ownerKey] = "other"
					case "unknown":
						s.Status.State = "Unexpected"
					case "traversal":
						s.ID = "../other"
					}
					json.NewEncoder(w).Encode(map[string]any{"items": []sandbox{s}, "pagination": map[string]any{"page": 1, "hasNextPage": false, "totalItems": 1}})
				}
			})
			if desc == "timeout" {
				c.http.Timeout = 70 * time.Millisecond
			}
			if err := c.Reconcile(t.Context()); err == nil || strings.Contains(err.Error(), cfg.key) {
				t.Fatalf("expected sanitized failure: %v", err)
			}
		})
	}
}

func TestOpenSandboxPaginationAndAmbiguousCreate(t *testing.T) {
	cfg := testConfig(t)
	id, _ := cfg.issue(time.Now())
	var writes atomic.Int32
	c := start(t, cfg, &registry{}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			writes.Add(1)
			http.Error(w, cfg.key, http.StatusBadGateway)
			return
		}
		page := r.URL.Query().Get("page")
		s := sandbox{ID: "sandbox-" + page, Metadata: map[string]string{ownerKey: cfg.pool, runnerKey: id}, ExpiresAt: time.Now().Add(startup)}
		s.Status.State = "Terminated"
		if page == "2" {
			s.Status.State = "Pending"
		}
		fmt.Fprint(w, `{"items":[`)
		json.NewEncoder(w).Encode(s)
		fmt.Fprintf(w, `],"pagination":{"page":%s,"hasNextPage":%t,"totalItems":2}}`, page, page == "1")
	})
	if err := c.Reconcile(t.Context()); err != nil || writes.Load() != 0 {
		t.Fatal("pending second page ignored", err)
	}
	cfg.size = 2
	if err := c.Reconcile(t.Context()); err == nil || strings.Contains(err.Error(), cfg.key) {
		t.Fatalf("ambiguous create %v", err)
	}
	if err := c.Reconcile(t.Context()); err != nil || writes.Load() != 1 {
		t.Fatal("retried non-idempotent POST", err)
	}
}

func TestOpenSandboxScopeAndDuplicateLiveIdentity(t *testing.T) {
	cfg := testConfig(t)
	t.Setenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS", "project1, *")
	if _, err := FromEnv(); err == nil {
		t.Fatal("accepted wildcard projects")
	}
	id, _ := cfg.issue(time.Now())
	a := sandbox{ID: "sandbox-a", Metadata: map[string]string{ownerKey: cfg.pool, runnerKey: id}, ExpiresAt: time.Now().Add(startup)}
	a.Status.State = "Running"
	b := a
	b.ID = "sandbox-b"
	c := start(t, cfg, &registry{online: true}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		json.NewEncoder(w).Encode(map[string]any{"items": []sandbox{a, b}, "pagination": map[string]any{"page": 1, "hasNextPage": false, "totalItems": 2}})
	})
	if err := c.Reconcile(t.Context()); err == nil {
		t.Fatal("duplicate live runner identity was accepted")
	}
}
