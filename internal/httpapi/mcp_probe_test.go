package httpapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/mcpclient"

	"github.com/gin-gonic/gin"
)

func TestMCPProbeUsesSavedDefinitionAndActor(t *testing.T) {
	_, st := newTestAuthServer(t, nil)
	// Loopback MCPs work for the assistant without any egress allowlist, so
	// the probe must reach them without one too.
	t.Setenv(approvalEgressAllowCIDRsEnv, "")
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
		if r.URL.Path == "/web-page" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>test-probe-token</html>"))
			return
		}
		var body struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/json-api" {
			_, _ = w.Write([]byte(`{"status":"ok","result":{"name":"test-probe-token"}}`))
			return
		}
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
			if r.URL.Path == "/no-tools" {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"items":["test-probe-token"]}}`, body.ID)
				return
			}
			if r.URL.Path == "/empty" {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[]}}`, body.ID)
				return
			}
			if r.URL.Path == "/other-id" {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[]}}`, body.ID+100)
				return
			}
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"test-probe-token"}]}}`, body.ID)
		default:
			t.Errorf("unexpected probe method %q", body.Method)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(remote.Close)
	for _, id := range []string{"reachable", "unauthorized", "protocol-error", "web-page", "json-api", "no-tools", "empty", "other-id"} {
		server := domain.MCPServerDefinition{
			ID: id, Name: id, Scope: "personal", OwnerUserID: 81,
			Transport: "http", URL: remote.URL + "/" + id,
			Headers: map[string]string{"Authorization": "Bearer test-probe-token"},
		}
		if err := st.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedURL := "http://" + closed.Addr().String() + "/mcp"
	_ = closed.Close()
	for _, server := range []domain.MCPServerDefinition{
		{ID: "refused", Name: "refused", Transport: "http", URL: closedURL},
		{ID: "metadata", Name: "metadata", Transport: "http", URL: "http://169.254.169.254/mcp?token=test-probe-token"},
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
	for _, tc := range []struct{ id, body string }{
		{"reachable", `{"code":"ok","endpoint":"` + remote.URL + `/reachable","toolCount":1}`},
		{"unauthorized", `{"code":"http","endpoint":"` + remote.URL + `/unauthorized","httpStatus":401,"stage":"initialize"}`},
		{"protocol-error", `{"code":"protocol","endpoint":"` + remote.URL + `/protocol-error","rpcCode":-32601,"stage":"tools/list"}`},
		{"web-page", `{"code":"response","endpoint":"` + remote.URL + `/web-page","stage":"tools/list"}`},
		{"json-api", `{"code":"response","endpoint":"` + remote.URL + `/json-api","stage":"tools/list"}`},
		{"no-tools", `{"code":"response","endpoint":"` + remote.URL + `/no-tools","stage":"tools/list"}`},
		{"empty", `{"code":"ok","endpoint":"` + remote.URL + `/empty","toolCount":0}`},
		{"other-id", `{"code":"response","endpoint":"` + remote.URL + `/other-id","stage":"tools/list"}`},
		{"refused", `{"code":"connection","endpoint":"` + closedURL + `","reason":"refused","stage":"initialize"}`},
		{"metadata", `{"code":"egress","endpoint":"http://169.254.169.254/mcp","stage":"initialize"}`},
	} {
		out := probe(81, tc.id)
		if out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != tc.body {
			t.Fatalf("%s probe = %d %s, want %s", tc.id, out.Code, out.Body.String(), tc.body)
		}
		if strings.Contains(out.Body.String(), "test-probe-token") {
			t.Fatalf("%s probe leaked remote content: %s", tc.id, out.Body.String())
		}
	}
}

// A saved header that references an environment value its definition may not
// use is a credential problem, reported before the endpoint is contacted.
func TestMCPProbeRejectsUnscopedHeaderReference(t *testing.T) {
	_, st := newTestAuthServer(t, nil)
	t.Setenv(approvalEgressAllowCIDRsEnv, "")
	t.Setenv("LF_TEST_UNSCOPED_VAR", "test-marker-value")
	t.Setenv("AGENTFLOW_MCP_TOKEN", "test-marker-value")
	if err := st.PutUser(domain.User{ID: 81, LoginName: "probe-owner"}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(remote.Close)
	handlers := &mcpHandlers{deps: &deps{repo: st}}
	route := gin.New()
	route.POST("/api/mcp-servers/:id/probe", handlers.probeMCPServer)
	for _, tc := range []struct{ id, value string }{
		{"arbitrary-name", "Bearer ${secret:LF_TEST_UNSCOPED_VAR}"},
		{"deployment-token", "Bearer ${secret:AGENTFLOW_MCP_TOKEN}"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			calls.Store(0)
			if err := st.PutMCPServer(domain.MCPServerDefinition{
				ID: tc.id, Name: tc.id, Scope: "personal", OwnerUserID: 81,
				Transport: "http", URL: remote.URL, Headers: map[string]string{"Authorization": tc.value},
			}); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/mcp-servers/"+tc.id+"/probe", nil)
			req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, &auth.User{ID: 81}))
			out := httptest.NewRecorder()
			route.ServeHTTP(out, req)
			if out.Code != http.StatusOK || strings.TrimSpace(out.Body.String()) != `{"code":"credential"}` {
				t.Errorf("probe = %d %s, want only the credential code", out.Code, out.Body.String())
			}
			if got := calls.Load(); got != 0 {
				t.Errorf("remote calls = %d, want 0", got)
			}
		})
	}
}

func TestMCPProbeFailureClassifiesWrappedErrors(t *testing.T) {
	wrapInit := func(err error) error { return fmt.Errorf("%w: %w", mcpclient.ErrInit, err) }
	for _, tc := range []struct {
		name string
		err  error
		want gin.H
	}{
		{"dns", wrapInit(&url.Error{Op: "Post", URL: "http://x", Err: fmt.Errorf("mcp address cannot be resolved: %w", &net.DNSError{Err: "no such host", Name: "x"})}), gin.H{"code": "connection", "stage": "initialize", "reason": "dns"}},
		{"tls", wrapInit(&url.Error{Op: "Post", URL: "https://x", Err: &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}}), gin.H{"code": "connection", "stage": "initialize", "reason": "tls"}},
		{"redirect", fmt.Errorf("mcp request tools/list: %w", &url.Error{Op: "Post", URL: "http://x", Err: mcpclient.ErrCrossOriginRedirect}), gin.H{"code": "connection", "stage": "tools/list", "reason": "redirect"}},
		{"reset", fmt.Errorf("mcp request tools/list: %w", syscall.ECONNRESET), gin.H{"code": "connection", "stage": "tools/list", "reason": "reset"}},
		{"deadline", wrapInit(context.DeadlineExceeded), gin.H{"code": "timeout", "stage": "initialize"}},
		{"sse", fmt.Errorf("mcp response tools/list: %w", errors.New("no data in SSE stream")), gin.H{"code": "response", "stage": "tools/list"}},
		{"other", errors.New("mcp gateway error: test-probe-token"), gin.H{"code": "connection", "stage": "tools/list"}},
	} {
		if got := mcpProbeFailure(tc.err); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s: mcpProbeFailure = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := mcpProbeEndpoint("https://user:pass@mcp.example.test/v1/mcp/?key=secret#frag"); got != "https://mcp.example.test/v1/mcp" {
		t.Errorf("mcpProbeEndpoint = %q", got)
	}
}
