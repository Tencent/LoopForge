package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
)

// Fork: project sandboxes and project MCP servers are readable by members
// only. Another project's shared sandbox stays listed for everyone, with its
// environment values masked; platform assets are unaffected.
func TestProjectSandboxesAndMCPServersRequireMembership(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s := openEmptyUserStore(t)
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), nil, "", "")
	session := func(login string) *http.Cookie {
		r := httptest.NewRequest("POST", "http://localhost/api/auth/register", bytes.NewBufferString(`{"login":"`+login+`","password":"secret1"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost")
		r.RemoteAddr = "192.0.2.10:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("register %s: %d %s", login, w.Code, w.Body.String())
		}
		return w.Result().Cookies()[0]
	}
	get := func(cookie *http.Cookie, path string) string {
		r := httptest.NewRequest("GET", "http://localhost"+path, nil)
		r.Header.Set("Origin", "http://localhost")
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	admin := session("admin")
	member, other := session("member"), session("other")
	memberUser, _ := s.UserByLoginName("member")
	if err := s.PutProject(domain.Project{ID: "p1", Key: "P1", Name: "Private", OwnerID: memberUser.ID}); err != nil {
		t.Fatal(err)
	}
	for _, sb := range []domain.SandboxProfile{
		{ID: "sb-private", Name: "private", ProjectID: "p1", Driver: "native", Environment: map[string]string{"PRIVATE_FLAG": "private-value"}},
		{ID: "sb-shared", Name: "shared", ProjectID: "p1", Shared: true, Driver: "native", Environment: map[string]string{"SHARED_TOKEN": "shared-value"}},
	} {
		if err := s.PutSandbox(sb); err != nil {
			t.Fatal(err)
		}
	}
	for _, server := range []domain.MCPServerDefinition{
		{ID: "mcp-private", Name: "private mcp", Scope: "project", ProjectID: "p1", Transport: "http", URL: "https://mcp.example/private"},
		// Saved without a scope but naming the project: still the project's.
		{ID: "mcp-unscoped", Name: "unscoped mcp", ProjectID: "p1", Transport: "http", URL: "https://mcp.example/unscoped"},
		// A legacy shared server names no project: listed for everyone, masked.
		{ID: "mcp-legacy", Name: "legacy mcp", Transport: "http", URL: "https://mcp.example/legacy", Headers: map[string]string{"Authorization": "Bearer legacy-secret"}},
	} {
		if err := s.PutMCPServer(server); err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range []string{"/api/sandboxes", "/api/sandboxes?projectId=p1", "/api/bootstrap"} {
		body := get(other, path)
		if strings.Contains(body, "sb-private") || strings.Contains(body, "private-value") || strings.Contains(body, "shared-value") {
			t.Fatalf("non-member %s leaks a private sandbox or a value:\n%.2000s", path, body)
		}
		if !strings.Contains(body, "sb-shared") || !strings.Contains(body, "SHARED_TOKEN") || !strings.Contains(body, domain.MaskedSecretValue) {
			t.Fatalf("non-member %s must list the shared sandbox, masked:\n%.2000s", path, body)
		}
		for _, cookie := range []*http.Cookie{member, admin} {
			if body := get(cookie, path); !strings.Contains(body, "private-value") || !strings.Contains(body, "shared-value") {
				t.Fatalf("reader %s must see the stored values:\n%.2000s", path, body)
			}
		}
	}
	for _, path := range []string{"/api/mcp-servers", "/api/bootstrap"} {
		body := get(other, path)
		if strings.Contains(body, "mcp-private") || strings.Contains(body, "mcp-unscoped") {
			t.Fatalf("non-member %s lists another project's MCP server", path)
		}
		if !strings.Contains(body, "mcp-legacy") || strings.Contains(body, "legacy-secret") {
			t.Fatalf("non-member %s must list the legacy server masked:\n%.2000s", path, body)
		}
		if body := get(member, path); !strings.Contains(body, "mcp-private") || !strings.Contains(body, "mcp-unscoped") {
			t.Fatalf("member %s must list the project MCP servers", path)
		}
	}
	var sandboxes []domain.SandboxProfile
	if err := json.Unmarshal([]byte(get(other, "/api/sandboxes")), &sandboxes); err != nil {
		t.Fatal(err)
	}
	for _, sb := range sandboxes {
		if sb.ID == "sb-shared" && sb.Environment["SHARED_TOKEN"] != domain.MaskedSecretValue {
			t.Fatalf("shared sandbox environment = %+v", sb.Environment)
		}
	}
}
