package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateMCPServer(t *testing.T) {
	if err := ValidateMCPServer(MCPServerDefinition{ID: "gongfeng", Name: "Gongfeng", Transport: "http", URL: "https://example.com/mcp"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMCPServer(MCPServerDefinition{ID: "local", Name: "Local", Command: "npx"}); err != nil {
		t.Fatal(err)
	}
	err := ValidateMCPServer(MCPServerDefinition{ID: "bad", Name: "Bad", Transport: "http", URL: "ftp://nope"})
	if err == nil || !strings.Contains(err.Error(), "url") {
		t.Fatalf("http without http(s) url should fail, got %v", err)
	}
	if err := ValidateMCPServer(MCPServerDefinition{ID: "github", Name: "GitHub", Transport: "http", URL: "https://api.githubcopilot.com/mcp/", AuthType: "github-token"}); err != nil {
		t.Fatalf("github-token HTTP MCP should pass: %v", err)
	}
	if err := ValidateMCPServer(MCPServerDefinition{ID: "bad-auth", Name: "Bad", Command: "npx", AuthType: "github-token"}); err == nil {
		t.Fatal("stdio MCP must not accept github-token auth")
	}
	if err := ValidateMCPServer(MCPServerDefinition{ID: "static-auth", Name: "Static", Transport: "http", URL: "https://example.com", AuthType: "github-token", Headers: map[string]string{"authorization": "Bearer secret"}}); err == nil {
		t.Fatal("github-token MCP must not store an Authorization header")
	}
}

func TestValidateMCPServerScope(t *testing.T) {
	base := MCPServerDefinition{ID: "wiki", Name: "Wiki", Transport: "http", URL: "https://example.com/mcp"}
	project := base
	project.Scope, project.ProjectID = "project", "p1"
	if err := ValidateMCPServer(project); err != nil {
		t.Fatalf("valid project MCP rejected: %v", err)
	}
	personal := base
	personal.Scope, personal.OwnerUserID = "personal", 2
	if err := ValidateMCPServer(personal); err != nil {
		t.Fatalf("valid personal MCP rejected: %v", err)
	}
	personal.OwnerUserID = 0
	if err := ValidateMCPServer(personal); err == nil {
		t.Fatal("personal MCP without owner should be rejected")
	}
	personal.OwnerUserID, personal.MarketID = 2, "wiki"
	if err := ValidateMCPServer(personal); err == nil {
		t.Fatal("personal market MCP should be rejected")
	}
	shared := base
	shared.Scope = "shared"
	if err := ValidateMCPServer(shared); err != nil {
		t.Fatalf("valid shared MCP rejected: %v", err)
	}
	shared.ProjectID = "example"
	if err := ValidateMCPServer(shared); err == nil {
		t.Fatal("shared MCP must not carry project ownership")
	}
}

func TestParseMCPImportShapes(t *testing.T) {
	one, err := ParseMCPImport(json.RawMessage(`{"id":"a","name":"A","command":"npx"}`))
	if err != nil || len(one) != 1 || one[0].ID != "a" {
		t.Fatalf("object: %v %#v", err, one)
	}
	many, err := ParseMCPImport(json.RawMessage(`[{"id":"a","name":"A","command":"npx"},{"id":"b","name":"B","transport":"http","url":"https://x"}]`))
	if err != nil || len(many) != 2 {
		t.Fatalf("array: %v %#v", err, many)
	}
	wrapped, err := ParseMCPImport(json.RawMessage(`{"mcpServers":{"gongfeng":{"id":"gongfeng","name":"Gongfeng","transport":"http","url":"https://mcp.example/gongfeng"}}}`))
	if err != nil || len(wrapped) != 1 || wrapped[0].ID != "gongfeng" {
		t.Fatalf("map envelope: %v %#v", err, wrapped)
	}
	if _, err := ParseMCPImport(json.RawMessage(`{"foo":1}`)); err == nil {
		t.Fatal("garbage JSON should fail")
	}
}

func TestPublicMCPServerMasksLiteralEnvironmentValues(t *testing.T) {
	server := MCPServerDefinition{Environment: map[string]string{
		"API_TOKEN": "saved-value",
		"SERVICE":   "example.test",
		"COMPOSITE": "saved-value:${secret:EXAMPLE}",
		"REFERENCE": "${secret:EXAMPLE}",
		"EMPTY":     "",
	}}
	got := PublicMCPServer(server)
	for _, key := range []string{"API_TOKEN", "SERVICE", "COMPOSITE"} {
		if got.Environment[key] != MaskedSecretValue {
			t.Errorf("literal %s was not masked: %q", key, got.Environment[key])
		}
	}
	if got.Environment["REFERENCE"] != server.Environment["REFERENCE"] || got.Environment["EMPTY"] != "" {
		t.Errorf("secret reference or empty value changed: %v", got.Environment)
	}
	if server.Environment["SERVICE"] != "example.test" {
		t.Error("masking modified the stored definition")
	}
}
