package tracker

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

type projectAuthFixture struct {
	credentials map[int64]map[string]domain.GitHTTPCredentialSecret
	projects    map[string]domain.Project
	users       map[int64]domain.User
	servers     []domain.MCPServerDefinition
	repos       []domain.Repository
}

func (f projectAuthFixture) Projects() []domain.Project {
	out := make([]domain.Project, 0, len(f.projects))
	for _, project := range f.projects {
		out = append(out, project)
	}
	return out
}

func (f projectAuthFixture) Project(id string) (domain.Project, bool) {
	project, ok := f.projects[id]
	return project, ok
}

func (f projectAuthFixture) Repositories() []domain.Repository { return f.repos }

func (f projectAuthFixture) User(id int64) (domain.User, bool) {
	user, ok := f.users[id]
	return user, ok
}

func (f projectAuthFixture) MCPServers() []domain.MCPServerDefinition { return f.servers }

func TestBindTrackerMCPPrefersCatalogHeadersOverEnvToken(t *testing.T) {
	cfg := domain.SyncConfig{
		GongfengMCPURL: "https://mcp-gateway.example.com/gongfeng",
		TAPDMCPURL:     "https://mcp-gateway.example.com/tapd/",
	}
	servers := []domain.MCPServerDefinition{{
		ID:        "gongfeng-delivery",
		Transport: "http",
		URL:       "https://mcp-gateway.example.com/gongfeng",
		Headers:   map[string]string{"Authorization": "Bearer catalog-pat"},
	}}
	gf := bindTrackerMCP("gongfeng", cfg, servers, "expired-env-token")
	if gf.Source != "catalog:gongfeng-delivery" {
		t.Fatalf("gongfeng source=%q", gf.Source)
	}
	if gf.Headers["Authorization"] != "Bearer catalog-pat" {
		t.Fatalf("gongfeng auth=%q", gf.Headers["Authorization"])
	}
	tapd := bindTrackerMCP("tapd", cfg, servers, "expired-env-token")
	if tapd.Source != "catalog:gongfeng-delivery+tapd-url" {
		t.Fatalf("tapd source=%q", tapd.Source)
	}
	if tapd.URL != cfg.TAPDMCPURL {
		t.Fatalf("tapd url=%q", tapd.URL)
	}
	if tapd.Headers["Authorization"] != "Bearer catalog-pat" {
		t.Fatalf("tapd should reuse gongfeng catalog auth, got %q", tapd.Headers["Authorization"])
	}
}

func TestBindTrackerMCPUsesDedicatedTAPDCatalog(t *testing.T) {
	cfg := domain.SyncConfig{TAPDMCPURL: "https://mcp-gateway.example.com/tapd/"}
	servers := []domain.MCPServerDefinition{
		{ID: "gongfeng-delivery", Transport: "http", URL: "https://mcp-gateway.example.com/gongfeng", Headers: map[string]string{"Authorization": "Bearer gf"}},
		{ID: "tapd-delivery", Transport: "http", URL: "https://mcp-gateway.example.com/tapd/", Headers: map[string]string{"Authorization": "Bearer tapd"}},
	}
	got := bindTrackerMCP("tapd", cfg, servers, "env")
	if got.Source != "catalog:tapd-delivery" || got.Headers["Authorization"] != "Bearer tapd" {
		t.Fatalf("got %+v", got)
	}
}

func TestBindTrackerMCPFallsBackWhenCatalogMissing(t *testing.T) {
	cfg := domain.SyncConfig{GongfengMCPURL: "https://mcp-gateway.example.com/gongfeng"}
	got := bindTrackerMCP("gongfeng", cfg, nil, "env-token")
	if got.Source != "env:AGENTFLOW_MCP_TOKEN" {
		t.Fatalf("source=%q", got.Source)
	}
	if got.Headers["Authorization"] != "Bearer env-token" {
		t.Fatalf("auth=%q", got.Headers["Authorization"])
	}
	got = bindTrackerMCP("gongfeng", cfg, nil, "")
	if got.Source != "none" || got.Headers["Authorization"] != "" {
		t.Fatalf("got %+v", got)
	}
}

const (
	trackerForbiddenReference = "Bearer ${secret:LF_TEST_UNSCOPED_VAR}"
	trackerReferenceMarker    = "test-marker-value"
)

// An invalid reference is a configuration error, not missing authentication:
// neither the deployment token nor a sibling entry may stand in for it.
func TestStandaloneTrackerRejectsUnscopedHeaderReference(t *testing.T) {
	cfg := domain.SyncConfig{GongfengMCPURL: "https://mcp.example.test/gongfeng", TAPDMCPURL: "https://mcp.example.test/tapd"}
	entry := func(kind, authorization string) domain.MCPServerDefinition {
		return domain.MCPServerDefinition{
			ID: kind + "-delivery", Transport: "http", URL: "https://mcp.example.test/" + kind,
			Headers: map[string]string{"Authorization": authorization},
		}
	}
	for _, env := range []struct{ name, value string }{{"value set", trackerReferenceMarker}, {"value unset", ""}} {
		t.Run(env.name, func(t *testing.T) {
			t.Setenv("LF_TEST_UNSCOPED_VAR", env.value)
			configure := func(servers ...domain.MCPServerDefinition) *Service {
				svc := NewService()
				svc.SetAuthToken("test-deployment-token")
				svc.ConfigureWithCatalog(cfg, servers)
				return svc
			}
			t.Run("selected entry", func(t *testing.T) {
				if configure(entry("gongfeng", trackerForbiddenReference)).gongfeng != nil {
					t.Error("an invalid gongfeng entry must not produce a client")
				}
			})
			t.Run("no sibling fallback", func(t *testing.T) {
				svc := configure(entry("tapd", trackerForbiddenReference), entry("gongfeng", "Bearer test-literal"))
				if svc.tapd != nil {
					t.Error("an invalid tapd entry must not produce a client")
				}
				if svc.gongfeng == nil || svc.gongfeng.Header("Authorization") != "Bearer test-literal" {
					t.Error("the valid gongfeng entry must stay usable")
				}
			})
			t.Run("invalid reused entry", func(t *testing.T) {
				if configure(entry("gongfeng", trackerForbiddenReference)).tapd != nil {
					t.Error("tapd must not fall back past an invalid gongfeng entry")
				}
			})
		})
	}
}

func TestProjectTrackerRejectsUnscopedHeaderReference(t *testing.T) {
	t.Setenv("LF_TEST_UNSCOPED_VAR", trackerReferenceMarker)
	t.Setenv("AGENTFLOW_MCP_TOKEN", trackerReferenceMarker)
	for _, tc := range []struct {
		name, header string
		headers      map[string]string
	}{
		{"arbitrary name", "Authorization", map[string]string{"Authorization": trackerForbiddenReference}},
		{"deployment token", "Authorization", map[string]string{"Authorization": "Bearer ${secret:AGENTFLOW_MCP_TOKEN}"}},
		{"beside literal authorization", "X-Tracker-Key", map[string]string{"Authorization": "Bearer test-literal", "X-Tracker-Key": "${secret:LF_TEST_UNSCOPED_VAR}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			servers := []domain.MCPServerDefinition{
				{ID: "tapd-project-a", Scope: "project", ProjectID: "a", Transport: "http", URL: "https://mcp.example.test/tapd", Headers: tc.headers},
				{ID: "gongfeng-project-a", Scope: "project", ProjectID: "a", Transport: "http", URL: "https://mcp.example.test/gongfeng", Headers: map[string]string{"Authorization": "Bearer test-literal"}},
			}
			_, err := bindProjectOwnerTrackerMCP("tapd", domain.SyncConfig{}, servers, "a", domain.User{LoginName: "owner"})
			if err == nil {
				t.Fatal("an invalid header reference must fail the project binding")
			}
			if !strings.Contains(err.Error(), "tapd-project-a") || !strings.Contains(err.Error(), tc.header) {
				t.Error("the error must name the server and the header")
			}
			if strings.Contains(err.Error(), trackerReferenceMarker) {
				t.Error("the error must not contain the referenced value")
			}
		})
	}
}

func TestStandaloneTrackerKeepsFallbackForEmptyAllowedReference(t *testing.T) {
	servers := []domain.MCPServerDefinition{{
		ID: "gongfeng-delivery", Transport: "http", URL: "https://mcp.example.test/gongfeng",
		Headers: map[string]string{"Authorization": "Bearer ${secret:AGENTFLOW_MCP_TOKEN}"},
	}}
	for _, tc := range []struct{ name, env, source, authorization string }{
		{"empty", "", "env:AGENTFLOW_MCP_TOKEN", "Bearer test-explicit-token"},
		{"set", "test-env-token", "catalog:gongfeng-delivery", "Bearer test-env-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("AGENTFLOW_MCP_TOKEN", tc.env)
			svc := NewService()
			svc.SetAuthToken("test-explicit-token")
			svc.ConfigureWithCatalog(domain.SyncConfig{}, servers)
			if svc.gongfeng == nil || svc.gfSource != tc.source || svc.gongfeng.Header("Authorization") != tc.authorization {
				t.Fatalf("unexpected binding, source = %q", svc.gfSource)
			}
		})
	}
}

func TestBindProjectOwnerTrackerMCPUsesOnlyTargetProjectCredential(t *testing.T) {
	cfg := domain.SyncConfig{GongfengMCPURL: "https://fallback.example/gongfeng"}
	servers := []domain.MCPServerDefinition{
		{ID: "mcp-gongfeng-project-a", MarketID: "gongfeng", ProjectID: "a", Scope: "project", Transport: "http", URL: "https://a.example/gongfeng", Headers: map[string]string{"Authorization": "Bearer token-a"}},
		{ID: "mcp-gongfeng-project-b", MarketID: "gongfeng", ProjectID: "b", Scope: "project", Transport: "http", URL: "https://b.example/gongfeng", Headers: map[string]string{"Authorization": "Bearer token-b"}},
	}
	got, err := bindProjectOwnerTrackerMCP("gongfeng", cfg, servers, "b", domain.User{LoginName: "owner-b"})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://b.example/gongfeng" {
		t.Fatalf("url=%q", got.URL)
	}
	if got.Headers["Authorization"] != "Bearer token-b" {
		t.Fatalf("authorization=%q", got.Headers["Authorization"])
	}
	if got.Source != "project-owner:owner-b" {
		t.Fatalf("source=%q", got.Source)
	}
}

func TestBindProjectOwnerTrackerMCPRejectsConfiguredURLWithoutCredential(t *testing.T) {
	cfg := domain.SyncConfig{TAPDMCPURL: "https://mcp.example.com/tapd/"}
	got, err := bindProjectOwnerTrackerMCP("tapd", cfg, nil, "dns", domain.User{LoginName: "owner"})
	if err == nil || !strings.Contains(err.Error(), "TAPD MCP 未配置认证") {
		t.Fatalf("err=%v", err)
	}
	if got.URL != cfg.TAPDMCPURL {
		t.Fatalf("got %+v", got)
	}
}

func TestBindProjectOwnerTrackerMCPUsesMarketNumericID(t *testing.T) {
	cfg := domain.SyncConfig{TAPDMCPURL: "https://fallback.example/tapd"}
	got, err := bindProjectOwnerTrackerMCP("tapd", cfg, []domain.MCPServerDefinition{{
		ID: "mcp-70-project-dns", MarketID: "70", Name: "TAPD MCP", ProjectID: "dns", Scope: "project",
		Transport: "http", URL: "https://mcp.example.com/tapd/", Headers: map[string]string{"Authorization": "Bearer tapd-token"},
	}}, "dns", domain.User{LoginName: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://mcp.example.com/tapd/" || got.Headers["Authorization"] != "Bearer tapd-token" {
		t.Fatalf("got %+v", got)
	}
}

func TestBindProjectOwnerTrackerMCPRequiresProjectCredential(t *testing.T) {
	_, err := bindProjectOwnerTrackerMCP("gongfeng", domain.SyncConfig{}, []domain.MCPServerDefinition{{
		ID: "mcp-61-project-dns", MarketID: "61", ProjectID: "dns", Scope: "project", Transport: "http", URL: "https://mcp.example.com/gongfeng",
	}}, "dns", domain.User{LoginName: "owner"})
	if err == nil || !strings.Contains(err.Error(), "工蜂 MCP 未配置认证") || !strings.Contains(err.Error(), "Owner owner") {
		t.Fatalf("err=%v", err)
	}
}

func TestServiceResolvesDifferentCredentialPerProject(t *testing.T) {
	fixture := projectAuthFixture{
		projects: map[string]domain.Project{
			"a": {ID: "a", OwnerID: 1},
			"b": {ID: "b", OwnerID: 2},
		},
		users: map[int64]domain.User{
			1: {ID: 1, LoginName: "owner-a"},
			2: {ID: 2, LoginName: "owner-b"},
		},
		servers: []domain.MCPServerDefinition{
			{ID: "mcp-61-project-a", MarketID: "61", ProjectID: "a", Scope: "project", Transport: "http", URL: "https://mcp.example.com/gongfeng", Headers: map[string]string{"Authorization": "Bearer token-a"}},
			{ID: "mcp-61-project-b", MarketID: "61", ProjectID: "b", Scope: "project", Transport: "http", URL: "https://mcp.example.com/gongfeng", Headers: map[string]string{"Authorization": "Bearer token-b"}},
		},
	}
	svc := NewService()
	svc.ConfigureWithStore(domain.SyncConfig{GongfengMCPURL: "https://mcp.example.com/gongfeng"}, fixture)
	clientA, _, err := svc.trackerClientForProject("gongfeng", "a")
	if err != nil {
		t.Fatal(err)
	}
	clientB, _, err := svc.trackerClientForProject("gongfeng", "b")
	if err != nil {
		t.Fatal(err)
	}
	if clientA.Header("Authorization") != "Bearer token-a" || clientB.Header("Authorization") != "Bearer token-b" {
		t.Fatalf("unexpected project auth: a=%q b=%q", clientA.Header("Authorization"), clientB.Header("Authorization"))
	}
}

func (f projectAuthFixture) GitHTTPCredentialForHost(ctx context.Context, userID int64, host string) (domain.GitHTTPCredentialSecret, bool) {
	c, ok := f.credentials[userID][host]
	return c, ok
}
