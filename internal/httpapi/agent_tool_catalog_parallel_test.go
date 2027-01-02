package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func catalogTestServer(t *testing.T, list func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "tools/list" {
			list(w, r)
			return
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCatalogParallelDiscoveryPreservesOrder(t *testing.T) {
	h, u := workbenchFixture(t)
	gw := &agentToolGateway{deps: h.deps}
	resetAgentToolCatalogCacheForTest()
	first := make(chan struct{}, 1)
	release := make(chan struct{})
	var calls, active, peak atomic.Int32
	srv := catalogTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		if n == 4 {
			select {
			case first <- struct{}{}:
			default:
			}
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"lookup"}]}}`)
	})
	// The first two IDs normalize to the same namespace. The earlier one wins.
	ids := []string{"same-id", "same_id", "third", "fourth", "fifth", "sixth"}
	var servers []domain.MCPServerDefinition
	for _, id := range ids {
		servers = append(servers, domain.MCPServerDefinition{ID: id, URL: srv.URL + "/" + id, Transport: "http"})
	}
	load := func() []agentToolDescriptor {
		return gw.buildCatalog(t.Context(), &AgentToolSession{User: u, Mode: AgentToolAssistant, MCPServers: servers})
	}
	done := make(chan []agentToolDescriptor, 1)
	go func() { done <- load() }()
	select {
	case <-first:
	case <-time.After(3 * time.Second):
		close(release)
		<-done
		t.Fatal("four MCPs did not start together")
	}
	close(release)
	for _, catalog := range [][]agentToolDescriptor{<-done, load()} {
		var got []string
		for _, tool := range catalog {
			if tool.ServerID != "" {
				got = append(got, tool.ServerID)
			}
		}
		if !slices.Equal(got, []string{"same-id", "third", "fourth", "fifth", "sixth"}) {
			t.Fatalf("server order or duplicate precedence: %v", got)
		}
	}
	if calls.Load() != int32(len(ids)) || peak.Load() != 4 {
		t.Fatalf("lists=%d peak=%d", calls.Load(), peak.Load())
	}
}

func TestCatalogWorkspaceSelectionAndRetry(t *testing.T) {
	h, u := workbenchFixture(t)
	gw := &agentToolGateway{deps: h.deps}
	resetAgentToolCatalogCacheForTest()
	var retries atomic.Int32
	srv := catalogTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			if retries.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		case "/ok":
		default:
			t.Errorf("unexpected MCP %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"lookup"}]}}`)
	})
	for i := 1; i <= 2; i++ {
		s := &AgentToolSession{User: u, Mode: AgentToolAssistant, RuntimeMode: domain.AssistantModeWorkspace, SelectedMCPIDs: map[string]bool{"ok": true, "slow": true}}
		for _, id := range []string{"ok", "ignored", "slow"} {
			s.MCPServers = append(s.MCPServers, domain.MCPServerDefinition{ID: id, URL: srv.URL + "/" + id, Transport: "http"})
		}
		names := catalogToolNames(gw.buildCatalog(t.Context(), s))
		if !strings.Contains(names, "ok__lookup") || strings.Contains(names, "ignored__lookup") || strings.Contains(names, "slow__lookup") != (i == 2) {
			t.Fatalf("turn %d: %s", i, names)
		}
	}
}

func TestCatalogDiscoveryCancellation(t *testing.T) {
	h, u := workbenchFixture(t)
	gw := &agentToolGateway{deps: h.deps}
	resetAgentToolCatalogCacheForTest()
	entered := make(chan struct{}, 8)
	srv := catalogTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &AgentToolSession{ctx: ctx, User: u, Mode: AgentToolAssistant}
	for i := range 8 {
		s.MCPServers = append(s.MCPServers, domain.MCPServerDefinition{ID: fmt.Sprint(i), Transport: "http", URL: srv.URL})
	}
	done := make(chan struct{})
	go func() { defer close(done); gw.buildCatalog(ctx, s) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no discovery started")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("discovery did not stop after cancellation")
	}
}
