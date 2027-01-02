package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestCapabilitiesAndMCPShareAuthenticatedHTTPServer(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	handler := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "user", "pass")

	for _, path := range []string{"/api/capabilities", "/mcp"} {
		method, body := http.MethodGet, ""
		if path == "/mcp" {
			method = http.MethodPost
			body = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without auth status = %d", path, rec.Code)
		}

		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.SetBasicAuth("user", "pass")
		if path == "/mcp" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s with auth status = %d body=%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestCapabilitiesDescribeBothMCPTransports(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	handler := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	req := httptest.NewRequest(http.MethodGet, "/api/capabilities", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var result struct {
		Operations []any          `json:"operations"`
		MCP        map[string]any `json:"mcp"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Operations) < 70 || result.MCP["streamableHttp"] != "/mcp" || result.MCP["stdioCommand"] != "agentflow-mcp" {
		t.Fatalf("unexpected capabilities: %+v", result)
	}
}

func TestOpenAPIContractIsServedFromBinary(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	handler := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	req := httptest.NewRequest(http.MethodGet, "/api/openapi.yaml", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/yaml") {
		t.Fatalf("status=%d content-type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "openapi: 3.1.0") || !strings.Contains(rec.Body.String(), "/api/capabilities:") {
		t.Fatalf("unexpected OpenAPI body")
	}
}

func TestSingleProjectRepositoryAndTaskAPI(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "p1", Name: "P1", GitToken: "secret", CodeBuddyAPIKey: "secret-key"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRepository(domain.Repository{ID: "r1", ProjectID: "p1", Name: "Repo", Provider: "gongfeng", GongfengProjectID: "7", GitToken: "repo-secret"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutTask(domain.Task{ID: "t1", IssueID: "i1", Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	handler := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	for _, path := range []string{"/api/projects/p1", "/api/repositories/r1", "/api/tasks/t1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "repo-secret") || strings.Contains(rec.Body.String(), "secret-key") || strings.Contains(rec.Body.String(), `"gitToken":"secret"`) {
			t.Fatalf("%s leaked a secret: %s", path, rec.Body.String())
		}
	}
}

func TestAgentRevisionCanBeReadByID(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutAgent(domain.AgentDefinition{ID: "agent-1", Name: "Agent", Version: 1, Prompt: "v1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{ID: "agent-1", Name: "Agent", Version: 2, Prompt: "v2"}); err != nil {
		t.Fatal(err)
	}
	revisions := s.Revisions("agent", "agent-1")
	if len(revisions) == 0 {
		t.Fatal("expected an Agent revision")
	}
	handler := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	req := httptest.NewRequest(http.MethodGet, "/api/agents/agent-1/revisions/"+revisions[0].ID, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), revisions[0].ID) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRepositoryMCPPasteWinsOverGeneratedIdentity(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	api := New(st, engine.New(st, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"repositories_save","arguments":{"body":{"id":"mcp-url","projectId":"platform","url":"https://git.example.com/example/login","gongfengProjectId":"wrong/generated","webUrl":"https://git.example.com/wrong/generated","cloneUrl":"https://git.example.com/wrong/generated.git"}}}}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	var rpc struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
		Error any `json:"error"`
	}
	json.Unmarshal(w.Body.Bytes(), &rpc)
	if w.Code != 200 || rpc.Error != nil || rpc.Result.IsError {
		t.Fatal(w.Code, w.Body.String())
	}
	saved, ok := st.Repository("mcp-url")
	if !ok || saved.GongfengProjectID != "example/login" || saved.WebURL != "https://git.example.com/example/login" || saved.CloneURL != "https://git.example.com/example/login.git" {
		t.Fatalf("URL and stored identity diverged: %+v", saved)
	}
}

func TestGiteaRepositoryAndDeliveryOverMCP(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	call := func(name string, args map[string]any, out any) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		}, true)
		var rpc struct {
			Result struct {
				Content struct {
					Status int             `json:"status"`
					Data   json.RawMessage `json:"data"`
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rec.Code != http.StatusOK || rpc.Result.Content.Status != http.StatusOK {
			t.Fatalf("%s: HTTP %d %s", name, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rpc.Result.Content.Data, out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	const remote = "https://gitea.example.com/team/api.git"
	var saved domain.Repository
	call("repositories_save", map[string]any{"body": map[string]string{
		"projectId": "platform", "repoUrl": remote, "provider": "https",
		"defaultBranch": "master", "integrateBranch": "test",
	}}, &saved)
	stored, ok := f.s.Repository(saved.ID)
	if !ok || stored.Name != "api" || stored.Provider != "https" || stored.CloneURL != remote ||
		stored.DefaultBranch != "master" || stored.IntegrateBranch != "test" {
		t.Fatalf("stored repository: %+v", stored)
	}
	var web domain.Repository
	call("repositories_save", map[string]any{"body": map[string]string{
		"projectId": "platform", "repoUrl": "https://gitea.example.com/team/web.git",
	}}, &web)
	if web.ID == "" || web.Provider != "https" || web.DefaultBranch != "main" || web.IntegrateBranch != "" {
		t.Fatalf("unexpected defaults for HTTPS repository: %+v", web)
	}

	issue := domain.Issue{ID: "issue-delivery", ProjectID: "platform", Title: "Multi-repository delivery", Status: "in_review"}
	issue.SetDeliveryMRs([]domain.DeliveryMR{
		{RepositoryID: saved.ID, Repository: "api", IID: 17, URL: "https://gitea.example.com/team/api/pulls/17", TargetBranch: "master", State: "merged"},
		{RepositoryID: web.ID, Repository: "web", IID: 24, URL: "https://gitea.example.com/team/web/pulls/24", TargetBranch: "test", State: "integrated"},
		{RepositoryID: "worker", Repository: "worker", IID: 31, URL: "https://gitea.example.com/team/worker/pulls/31", TargetBranch: "master", State: "opened"},
	})
	if err := f.s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	var detail struct {
		Issue struct {
			MRs   []domain.DeliveryMR `json:"deliveryMrs"`
			URL   string              `json:"deliveryMrUrl"`
			State string              `json:"deliveryMrState"`
		} `json:"issue"`
	}
	call("issues_get", map[string]any{"path": map[string]string{"id": issue.ID}}, &detail)
	if got := detail.Issue; !slices.Equal(got.MRs, issue.DeliveryMRs) || got.URL != issue.DeliveryMRs[0].URL || got.State != "opened" {
		t.Fatalf("per-repository delivery and summary: %+v", got)
	}
}
