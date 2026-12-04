package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/mcpclient"
)

func TestMCPDiscoveryGatewayCacheHonorsTTLAndIdentity(t *testing.T) {
	for _, ttl := range []int{0, 60000} {
		t.Run(fmt.Sprint(ttl), func(t *testing.T) {
			resetAgentToolCatalogCacheForTest()
			var lists, calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					return
				}
				var result any
				switch request.Method {
				case "server/discover":
					result = map[string]any{"resultType": "complete", "supportedVersions": []string{mcpclient.ModernProtocolVersion}, "capabilities": map[string]any{"tools": map[string]any{}}}
				case "tools/list":
					lists.Add(1)
					result = map[string]any{"resultType": "complete", "ttlMs": ttl, "cacheScope": "private", "tools": []map[string]any{{"name": "search", "description": r.Header.Get("Authorization")}}}
				default:
					calls.Add(1)
					t.Errorf("unexpected business request %s", request.Method)
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
			}))
			defer upstream.Close()
			h := &agentToolGateway{deps: &deps{}}
			session := &AgentToolSession{User: domain.User{ID: 1}, UserID: 1, ProjectID: "a", Mode: AgentToolAssistant, catalogExpiresAt: time.Now().Add(time.Minute)}
			server := domain.MCPServerDefinition{ID: "remote", Scope: "personal", Transport: "http", URL: upstream.URL, Headers: map[string]string{"Authorization": "Bearer first-fixture"}}
			read := func() string {
				t.Helper()
				tools, err := h.listUpstreamTools(context.Background(), session, server)
				if err != nil || len(tools) != 1 {
					t.Fatalf("tools=%v err=%v", tools, err)
				}
				return tools[0].Description
			}
			read()
			read()
			want := int32(1)
			if ttl == 0 {
				want = 2
				if time.Now().Before(session.catalogExpiresAt) {
					t.Fatal("session cache overrode zero TTL")
				}
			}
			if lists.Load() != want {
				t.Fatalf("lists=%d want=%d", lists.Load(), want)
			}
			server.Headers = map[string]string{"Authorization": "Bearer second-fixture"}
			if got := read(); got != "Bearer second-fixture" {
				t.Fatalf("cached another credential: %q", got)
			}
			session.User.ID = 2
			read()
			session.ProjectID = "b"
			read()
			if lists.Load() != want+3 || calls.Load() != 0 {
				t.Fatalf("lists=%d calls=%d", lists.Load(), calls.Load())
			}
		})
	}
}
