package runtime

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

const (
	headerScopeServerID = "docs-server"
	headerScopeHeader   = "X-Docs-Key"
	headerScopeMarker   = "test-marker-value"
	// The only environment name a platform-shared definition may reference.
	headerScopeAllowed   = "${secret:AGENTFLOW_MCP_TOKEN}"
	headerScopeForbidden = "${secret:LF_TEST_UNSCOPED_VAR}"
)

// headerScopeServer returns a platform-shared HTTP definition: scope, project,
// owner and auth type are all empty.
func headerScopeServer(value string) domain.MCPServerDefinition {
	return domain.MCPServerDefinition{
		ID: headerScopeServerID, Name: headerScopeServerID,
		Transport: "http", URL: "https://docs.invalid/mcp",
		Headers: map[string]string{headerScopeHeader: value, "X-Plain": "literal"},
	}
}

func setHeaderScopeEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LF_TEST_UNSCOPED_VAR", headerScopeMarker)
	t.Setenv("AGENTFLOW_MCP_TOKEN", headerScopeMarker)
	t.Setenv("AGENTFLOW_MCP_USERNAME", "")
}

// requireHeaderRejection never prints the error or a header value, so a
// regression cannot copy a resolved value into the test log.
func requireHeaderRejection(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected the environment reference to be rejected")
	}
	message := err.Error()
	if !strings.Contains(message, headerScopeServerID) || !strings.Contains(message, headerScopeHeader) {
		t.Error("rejection must name the server and the header")
	}
	if strings.Contains(message, headerScopeMarker) {
		t.Error("rejection must not contain the referenced value")
	}
}

func TestResolveMCPHeadersAllowsSharedDeploymentToken(t *testing.T) {
	setHeaderScopeEnv(t)
	for _, tc := range []struct{ name, value, want string }{
		{"whole value", headerScopeAllowed, headerScopeMarker},
		{"bearer", "Bearer " + headerScopeAllowed, "Bearer " + headerScopeMarker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers, err := ResolveMCPHeaders(headerScopeServer(tc.value))
			if err != nil {
				t.Fatal("the deployment token must be available to a platform-shared definition")
			}
			if headers[headerScopeHeader] != tc.want || headers["X-Plain"] != "literal" {
				t.Fatal("resolved headers do not match the definition")
			}
		})
	}
	t.Run("empty value", func(t *testing.T) {
		t.Setenv("AGENTFLOW_MCP_TOKEN", "")
		headers, err := ResolveMCPHeaders(headerScopeServer(headerScopeAllowed))
		requireHeaderRejection(t, err)
		if headers != nil {
			t.Error("rejection must not return headers")
		}
	})
}

func TestResolveMCPHeadersKeepsLiteralsInEveryScope(t *testing.T) {
	setHeaderScopeEnv(t)
	project := headerScopeServer("literal-key")
	project.Scope, project.ProjectID = "project", "test-project"
	personal := headerScopeServer("literal-key")
	personal.Scope, personal.OwnerUserID = "personal", 81
	for name, server := range map[string]domain.MCPServerDefinition{
		"shared": headerScopeServer("literal-key"), "project": project, "personal": personal,
	} {
		t.Run(name, func(t *testing.T) {
			headers, err := ResolveMCPHeaders(server)
			if err != nil || headers[headerScopeHeader] != "literal-key" || headers["X-Plain"] != "literal" {
				t.Fatal("literal headers must be preserved")
			}
		})
	}
}

func TestResolveMCPHeadersRejectsUnscopedEnv(t *testing.T) {
	setHeaderScopeEnv(t)
	for _, tc := range []struct {
		name, value string
		change      func(*domain.MCPServerDefinition)
	}{
		{"shared arbitrary name", headerScopeForbidden, nil},
		{"shared arbitrary name in bearer", "Bearer " + headerScopeForbidden, nil},
		{"shared allowed and arbitrary names", headerScopeAllowed + headerScopeForbidden, nil},
		{"project scope", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.Scope, s.ProjectID = "project", "test-project" }},
		{"project scope arbitrary name", headerScopeForbidden, func(s *domain.MCPServerDefinition) { s.Scope, s.ProjectID = "project", "test-project" }},
		{"personal scope", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.Scope, s.OwnerUserID = "personal", 81 }},
		{"scope only", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.Scope = "project" }},
		{"project ID only", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.ProjectID = "test-project" }},
		{"owner only", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.OwnerUserID = 81 }},
		{"github token auth", headerScopeAllowed, func(s *domain.MCPServerDefinition) { s.AuthType = "github-token" }},
		{"credential auth", headerScopeAllowed, func(s *domain.MCPServerDefinition) {
			s.AuthType, s.CredentialKind = MCPAuthCredential, "test-gateway"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := headerScopeServer(tc.value)
			if tc.change != nil {
				tc.change(&server)
			}
			headers, err := ResolveMCPHeaders(server)
			if headers != nil {
				t.Error("rejection must not return headers")
			}
			requireHeaderRejection(t, err)
		})
	}
}

func TestResolveMCPHeadersRejectsMalformedReference(t *testing.T) {
	setHeaderScopeEnv(t)
	for name, value := range map[string]string{
		"unclosed":               "${secret:AGENTFLOW_MCP_TOKEN",
		"empty name":             "${secret:}",
		"padded name":            "${secret: AGENTFLOW_MCP_TOKEN }",
		"allowed then unclosed":  headerScopeAllowed + "${secret:",
		"unclosed swallows next": "${secret:" + headerScopeAllowed,
	} {
		t.Run(name, func(t *testing.T) {
			headers, err := ResolveMCPHeaders(headerScopeServer(value))
			if headers != nil {
				t.Error("rejection must not return headers")
			}
			requireHeaderRejection(t, err)
		})
	}
}

// A saved credential is a literal: text that looks like a reference must not
// be expanded after it has been bound.
func TestResolveMCPHeadersDoesNotExpandBoundCredential(t *testing.T) {
	setHeaderScopeEnv(t)
	server := headerScopeServer("literal-key")
	server.AuthType, server.CredentialKind = MCPAuthCredential, "test-gateway"
	resolve := func(credential string) (map[string]string, error) {
		bound, _, err := BindCredentialMCPHeaders(
			domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{server}},
			map[string]string{"test-gateway": credential}, true)
		if err != nil {
			t.Fatal("binding the saved credential failed")
		}
		return ResolveMCPHeaders(bound.MCPServers[0])
	}
	t.Run("ordinary credential", func(t *testing.T) {
		headers, err := resolve("test-credential")
		if err != nil || headers["Authorization"] != "Bearer test-credential" {
			t.Fatal("the bound credential must be used as is")
		}
	})
	t.Run("credential containing a reference", func(t *testing.T) {
		headers, err := resolve(headerScopeAllowed)
		if err == nil || headers != nil {
			t.Fatal("a reference inside a bound credential must be rejected")
		}
		if strings.Contains(err.Error(), headerScopeMarker) {
			t.Error("rejection must not contain the referenced value")
		}
	})
}

func TestMCPClientConfigRejectsUnscopedEnv(t *testing.T) {
	setHeaderScopeEnv(t)
	server := headerScopeServer(headerScopeForbidden)
	server.Scope, server.ProjectID = "project", "test-project"
	t.Run("config entries", func(t *testing.T) {
		entries, err := mcpConfigEntries([]domain.MCPServerDefinition{server})
		if entries != nil {
			t.Error("rejection must not return configuration")
		}
		requireHeaderRejection(t, err)
	})
	t.Run("codex arguments", func(t *testing.T) {
		headerEnv := map[string]string{}
		args, err := codexMCPServerArgs(server, headerEnv)
		if args != nil || len(headerEnv) != 0 {
			t.Error("rejection must not return arguments or header environment")
		}
		requireHeaderRejection(t, err)
	})
}
