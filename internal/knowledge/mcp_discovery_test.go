package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/mcpclient"
)

func TestMCPDiscoveryConnectorHonorsCatalogTTL(t *testing.T) {
	for _, ttl := range []int{0, 60000} {
		t.Run(fmt.Sprint(ttl), func(t *testing.T) {
			ResetMCPToolsCacheForTest()
			var lists atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
				}
				json.NewDecoder(r.Body).Decode(&req)
				var result any
				switch req.Method {
				case "server/discover":
					result = map[string]any{"resultType": "complete", "supportedVersions": []string{mcpclient.ModernProtocolVersion}, "capabilities": map[string]any{"tools": map[string]any{}}}
				case "tools/list":
					lists.Add(1)
					result = map[string]any{"resultType": "complete", "ttlMs": ttl, "cacheScope": "private", "tools": []map[string]any{{"name": "kb_search", "annotations": map[string]any{"readOnlyHint": true}}}}
				default:
					t.Errorf("unexpected method %s", req.Method)
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
			}))
			defer upstream.Close()
			svc := NewService(newMemoryConnectorStore(), func() string { return fmt.Sprintf("discover-%d", ttl) })
			connector, err := svc.CreateConnector(context.Background(), 101, ConnectorInput{Name: "Discovery", Type: domain.ConnectorTypeMCP, Endpoint: upstream.URL})
			if err != nil {
				t.Fatal(err)
			}
			_, runtime, err := svc.ResolveEnabledConnector(101, connector.ID)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				tools, err := runtime.Tools(context.Background())
				if err != nil || len(tools) != 1 {
					t.Fatalf("tools=%v err=%v", tools, err)
				}
			}
			want := int32(1)
			if ttl == 0 {
				want = 2
			}
			if lists.Load() != want {
				t.Fatalf("catalog fetched %d times, want %d", lists.Load(), want)
			}
		})
	}
}

func TestMCPDiscoveryConnectorCatalogSeparatesCredentials(t *testing.T) {
	ResetMCPToolsCacheForTest()
	var lists atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var result any
		switch req.Method {
		case "server/discover":
			result = map[string]any{"resultType": "complete", "supportedVersions": []string{mcpclient.ModernProtocolVersion}, "capabilities": map[string]any{"tools": map[string]any{}}}
		case "tools/list":
			lists.Add(1)
			result = map[string]any{"resultType": "complete", "ttlMs": 60000, "cacheScope": "private", "tools": []map[string]any{{"name": "kb_search", "description": r.Header.Get("Authorization"), "annotations": map[string]any{"readOnlyHint": true}}}}
		default:
			t.Errorf("unexpected method %s", req.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer upstream.Close()
	spec := ConnectorSpec{ID: "credential-isolation", OwnerUserID: 102, Endpoint: upstream.URL, Secret: domain.KnowledgeConnectorSecret{Token: "first-fixture"}}
	first, _ := (mcpFactory{}).New(spec)
	read := func(connector Connector, want string) {
		t.Helper()
		tools, err := connector.Tools(t.Context())
		if err != nil || len(tools) != 1 || tools[0].Description != want {
			t.Fatalf("catalog=%+v err=%v, want %s", tools, err, want)
		}
	}
	read(first, "Bearer first-fixture")
	spec.Secret.Token = "second-fixture"
	second, _ := (mcpFactory{}).New(spec)
	read(second, "Bearer second-fixture")
	read(first, "Bearer first-fixture")
	if lists.Load() != 2 {
		t.Fatalf("catalog requests=%d, want two credential-specific catalogs", lists.Load())
	}
}
