package opensandbox

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestManagedCapacity(t *testing.T) {
	cfg := testConfig(t)
	box := func(id, state string) sandbox {
		s := sandbox{Metadata: map[string]string{runnerKey: id}}
		s.Status.State = state
		return s
	}
	live := []sandbox{box("a", "Running"), box("b", "Running"), box("c", "Pending"), box("d", "Running")}
	online := map[string]bool{"a": true, "b": true, "c": true, "d": false}
	loads := map[string]int64{"a": 8, "c": 8, "d": 8, "external": 8}
	check := func(want int) {
		t.Helper()
		if got := cfg.target(live, online, loads); got != want {
			t.Fatalf("target=%d, want %d", got, want)
		}
	}
	check(1)
	cfg.maxSize = 3
	check(2)
	loads["b"] = 1
	check(3)
	online["d"] = true
	check(3)
	clear(loads)
	check(1)
	cfg.size = 0
	loads["b"] = 1
	check(0)
	t.Setenv("AGENTFLOW_OPENSANDBOX_SIZE", "2")
	for _, s := range []string{"1", "33", "-1", "bad"} {
		t.Setenv("AGENTFLOW_OPENSANDBOX_MAX_SIZE", s)
		if _, err := FromEnv(); err == nil {
			t.Errorf("accepted ceiling %q", s)
		}
	}
}

func TestCapacityReconcilesThroughLifecycle(t *testing.T) {
	testConfig(t)
	t.Setenv("AGENTFLOW_OPENSANDBOX_MAX_SIZE", "2")
	cfg, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	reg := &registry{online: true}
	var renew, create atomic.Int32
	var inventory atomic.Value
	inventory.Store([]sandbox{})
	c := start(t, cfg, reg, func(w http.ResponseWriter, r *http.Request) {
		boxes := inventory.Load().([]sandbox)
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/sandboxes":
			json.NewEncoder(w).Encode(map[string]any{"items": boxes, "pagination": map[string]any{"page": 1, "hasNextPage": false, "totalItems": len(boxes)}})
		case r.Method == "POST" && r.URL.Path == "/v1/sandboxes":
			var s sandbox
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				t.Error(err)
				return
			}
			s.ExpiresAt = time.Now().Add(time.Minute)
			s.Status.State = "Running"
			s.ID = "box-" + s.Metadata[runnerKey]
			inventory.Store(append(boxes, s))
			create.Add(1)
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(s)
		case r.Method == "POST" && slices.ContainsFunc(boxes, func(s sandbox) bool {
			return r.URL.Path == "/v1/sandboxes/"+s.ID+"/renew-expiration"
		}):
			renew.Add(1)
			w.WriteHeader(200)
			var receipt map[string]any
			json.NewDecoder(r.Body).Decode(&receipt)
			json.NewEncoder(w).Encode(receipt)
		default:
			t.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	})
	check := func(wantCreate, wantRenew int32) {
		t.Helper()
		c.nextCreate = time.Time{}
		if err := c.Reconcile(t.Context()); err != nil {
			t.Fatal(err)
		}
		if create.Load() != wantCreate || renew.Load() != wantRenew {
			t.Fatalf("creates=%d renewals=%d", create.Load(), renew.Load())
		}
	}
	check(1, 0)
	check(1, 1)
	reg.load = 1
	check(2, 2)
	check(2, 4)
	reg.load = 0
	check(2, 5)
	cfg.size = 0
	check(2, 5)
}
