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
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
