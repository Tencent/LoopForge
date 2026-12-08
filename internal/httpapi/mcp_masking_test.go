package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestMCPServerCredentialsAreMaskedAndSurviveEdits(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	server := domain.MCPServerDefinition{
		ID: "gateway", Name: "Gateway", Transport: "http", URL: "https://gateway.example/mcp", TimeoutSec: 60,
		Headers:     map[string]string{"X-Gateway-Api-Token": "gateway-secret", "X-Env": "prod", "Authorization": "Bearer ${secret:GATEWAY}"},
		Environment: map[string]string{"SERVICE": "stored-service-config"},
	}
	rec := requestWithHeaders(t, h, http.MethodPut, "/api/mcp-servers", server, nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "gateway-secret") || strings.Contains(rec.Body.String(), "stored-service-config") {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/api/mcp-servers", "/api/bootstrap"} {
		if body := requestWithHeaders(t, h, http.MethodGet, path, nil, nil).Body.String(); strings.Contains(body, "gateway-secret") || strings.Contains(body, "stored-service-config") {
			t.Fatalf("GET %s returned a stored value", path)
		}
	}
	var listed []domain.MCPServerDefinition
	if err := json.Unmarshal(requestWithHeaders(t, h, http.MethodGet, "/api/mcp-servers", nil, nil).Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	var edited domain.MCPServerDefinition
	for _, item := range listed {
		if item.ID == "gateway" {
			edited = item
		}
	}
	if edited.Headers["X-Gateway-Api-Token"] != domain.MaskedSecretValue || edited.Headers["Authorization"] != "Bearer ${secret:GATEWAY}" {
		t.Fatalf("listed headers = %v", edited.Headers)
	}
	if edited.Environment["SERVICE"] != domain.MaskedSecretValue {
		t.Fatal("literal environment value was not masked")
	}
	edited.Description = "改了描述"
	edited.Headers["X-Unknown"] = domain.MaskedSecretValue
	if rec := requestWithHeaders(t, h, http.MethodPut, "/api/mcp-servers", edited, nil); rec.Code != http.StatusOK {
		t.Fatalf("re-save = %d %s", rec.Code, rec.Body.String())
	}
	stored, _ := s.MCPServer("gateway")
	if stored.Environment["SERVICE"] != server.Environment["SERVICE"] {
		t.Fatal("saving a masked environment value did not preserve the stored value")
	}
	want := map[string]string{"X-Gateway-Api-Token": "gateway-secret", "X-Env": "prod", "Authorization": "Bearer ${secret:GATEWAY}"}
	if len(stored.Headers) != len(want) {
		t.Fatalf("stored headers = %v", stored.Headers)
	}
	for k, v := range want {
		if stored.Headers[k] != v {
			t.Fatalf("stored headers = %v", stored.Headers)
		}
	}
	edited.Headers["X-Gateway-Api-Token"] = "rotated"
	requestWithHeaders(t, h, http.MethodPut, "/api/mcp-servers", edited, nil)
	if stored, _ := s.MCPServer("gateway"); stored.Headers["X-Gateway-Api-Token"] != "rotated" {
		t.Fatalf("token rotation not saved: %v", stored.Headers)
	}
}

func TestPersonalMCPDefinitionAndImportUseSignedInOwner(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	server := domain.MCPServerDefinition{
		ID: "personal-notes", Name: "Personal notes", Scope: "personal",
		Transport: "http", URL: "https://example.test/mcp",
	}
	create := cvBRequest(t, f, http.MethodPut, "/api/mcp-servers", server, true)
	if create.Code != http.StatusOK {
		t.Fatalf("create: %d %s", create.Code, create.Body.String())
	}
	server.Description = "Updated notes"
	update := cvBRequest(t, f, http.MethodPost, "/api/mcp-servers/import", []domain.MCPServerDefinition{server}, true)
	if update.Code != http.StatusOK {
		t.Fatalf("import: %d %s", update.Code, update.Body.String())
	}
	saved, ok := f.s.MCPServer(server.ID)
	if !ok || saved.OwnerUserID != f.user.ID || saved.Scope != "personal" || saved.Description != server.Description {
		t.Fatalf("saved MCP = %+v", saved)
	}
}
