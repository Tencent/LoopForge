package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/mcpclient"

	"github.com/gin-gonic/gin"
)

func TestMCPProbeUsesSavedDefinitionAndActor(t *testing.T) {
	_, st := newTestAuthServer(t, nil)
	t.Setenv(approvalEgressAllowCIDRsEnv, "127.0.0.1/32")
	for id, login := range map[int64]string{81: "probe-owner", 82: "probe-viewer"} {
		if err := st.PutUser(domain.User{ID: id, LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	remote := httptest.NewServer(legacyMCPHandler(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-probe-token" {
			t.Error("probe did not attach the saved header")
		}
		if r.URL.Path == "/unauthorized" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("test-probe-token"))
			return
		}
		var body struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch body.Method {
		case "initialize":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{}}`, body.ID)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			if r.URL.Path == "/protocol-error" {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"test-probe-token"}}`, body.ID)
				return
			}
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"test-probe-token"}]}}`, body.ID)
		default:
			t.Errorf("unexpected probe method %q", body.Method)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(remote.Close)
	for _, id := range []string{"reachable", "unauthorized", "protocol-error"} {
		server := domain.MCPServerDefinition{
			ID: id, Name: id, Scope: "personal", OwnerUserID: 81,
			Transport: "http", URL: remote.URL + "/" + id,
			Headers: map[string]string{"Authorization": "Bearer test-probe-token"},
		}
		if err := st.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}
	for _, server := range []domain.MCPServerDefinition{
		{ID: "stdio", Name: "stdio", Transport: "stdio", Command: "probe-fixture"},
		{ID: "userinfo", Name: "userinfo", Transport: "http", URL: "http://fixture-user@" + strings.TrimPrefix(remote.URL, "http://")},
		{ID: "missing-token", Name: "missing-token", Transport: "http", URL: remote.URL, AuthType: "github-token"},
	} {
		server.Scope, server.OwnerUserID = "personal", 81
		if err := st.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}
	handlers := &mcpHandlers{deps: &deps{repo: st}}
	route := gin.New()
	route.POST("/api/mcp-servers/:id/probe", handlers.probeMCPServer)
	probe := func(actor int64, id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/mcp-servers/"+id+"/probe", nil)
		req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, &auth.User{ID: actor}))
		out := httptest.NewRecorder()
		route.ServeHTTP(out, req)
		return out
	}
	if out := probe(82, "reachable"); out.Code != http.StatusForbidden || calls.Load() != 0 {
		t.Fatalf("foreign probe = %d, remote calls = %d", out.Code, calls.Load())
	}
	if out := probe(0, "reachable"); out.Code != http.StatusUnauthorized || calls.Load() != 0 {
		t.Fatalf("anonymous probe = %d, remote calls = %d", out.Code, calls.Load())
	}
	if out := probe(81, "missing"); out.Code != http.StatusNotFound {
		t.Fatalf("missing probe = %d", out.Code)
	}
	for _, tc := range []struct{ id, code string }{
		{"stdio", "transport"},
		{"userinfo", "url"},
		{"missing-token", "credential"},
	} {
		out := probe(81, tc.id)
		if out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != fmt.Sprintf(`{"code":%q}`, tc.code) || calls.Load() != 0 {
			t.Fatalf("%s probe = %d %s, remote calls = %d", tc.id, out.Code, out.Body.String(), calls.Load())
		}
	}
	if out := probe(81, "reachable"); out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != `{"code":"ok","toolCount":1}` {
		t.Fatalf("successful probe = %d %s", out.Code, out.Body.String())
	}
	if out := probe(81, "unauthorized"); out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != `{"code":"http","httpStatus":401}` {
		t.Fatalf("failed probe = %d %s", out.Code, out.Body.String())
	}
	if out := probe(81, "protocol-error"); out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != `{"code":"protocol","rpcCode":-32601}` {
		t.Fatalf("protocol error probe = %d %s", out.Code, out.Body.String())
	}
	t.Setenv(approvalEgressAllowCIDRsEnv, "")
	before := calls.Load()
	if out := probe(81, "reachable"); out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != `{"code":"egress"}` || calls.Load() != before {
		t.Fatalf("blocked probe = %d %s, remote calls = %d (was %d)", out.Code, out.Body.String(), calls.Load(), before)
	}
}

func TestMCPProbeDiscoversStatelessToolsWithoutCallingThem(t *testing.T) {
	_, st := newTestAuthServer(t, nil)
	t.Setenv(approvalEgressAllowCIDRsEnv, "127.0.0.1/32")
	const ownerID = 81
	if err := st.PutUser(domain.User{ID: ownerID, LoginName: "discovery-probe-owner"}); err != nil {
		t.Fatal(err)
	}
	var discoveries, lists, unexpected atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("Mcp-Method") != request.Method || r.Header.Get("Authorization") != "Bearer discovery-probe-fixture" {
			t.Error("probe omitted saved credentials or protocol method metadata")
		}
		var result any
		switch request.Method {
		case "server/discover":
			discoveries.Add(1)
			result = map[string]any{"resultType": "complete", "supportedVersions": []string{mcpclient.ModernProtocolVersion}, "capabilities": map[string]any{"tools": map[string]any{}}}
		case "tools/list":
			lists.Add(1)
			result = map[string]any{"resultType": "complete", "tools": []map[string]any{{"name": "search"}, {"name": "write"}}}
		default:
			unexpected.Add(1)
			t.Errorf("probe sent unexpected method %q", request.Method)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
	}))
	t.Cleanup(remote.Close)
	if err := st.PutMCPServer(domain.MCPServerDefinition{ID: "discovery-probe", Name: "Discovery", Scope: "personal", OwnerUserID: ownerID, Transport: "http", URL: remote.URL, Headers: map[string]string{"Authorization": "Bearer discovery-probe-fixture"}}); err != nil {
		t.Fatal(err)
	}
	h := &mcpHandlers{deps: &deps{repo: st}}
	route := gin.New()
	route.POST("/api/mcp-servers/:id/probe", h.probeMCPServer)
	request := httptest.NewRequest(http.MethodPost, "/api/mcp-servers/discovery-probe/probe", nil)
	request = request.WithContext(context.WithValue(request.Context(), requestUserContextKey{}, &auth.User{ID: ownerID}))
	response := httptest.NewRecorder()
	route.ServeHTTP(response, request)
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != `{"code":"ok","toolCount":2}` || discoveries.Load() != 1 || lists.Load() != 1 || unexpected.Load() != 0 {
		t.Fatalf("probe = %d %s; discoveries=%d lists=%d unexpected=%d", response.Code, response.Body.String(), discoveries.Load(), lists.Load(), unexpected.Load())
	}
}
