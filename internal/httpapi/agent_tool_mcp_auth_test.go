package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAgentToolGatewayCallerSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "tok-caller-secret-test"
	const secret = "sec-bound-to-process"
	session := &AgentToolSession{Token: token, CallerSecret: secret}
	agentToolSessions.sessions[token] = session
	t.Cleanup(func() { delete(agentToolSessions.sessions, token) })

	r := gin.New()
	gw := &agentToolGateway{}
	r.Any("/internal/agent-tools/:token/mcp", gw.ServeHTTP)

	post := func(hdr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/internal/agent-tools/"+token+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		if hdr != "" {
			req.Header.Set("X-Agent-Tool-Secret", hdr)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	if w := post(""); w.Code != http.StatusUnauthorized {
		t.Fatalf("missing secret = %d, want 401", w.Code)
	}
	if w := post("wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret = %d, want 401", w.Code)
	}
	if w := post(secret); w.Code != http.StatusOK {
		t.Fatalf("valid secret = %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
}
