package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Use the actual candidate files, API handlers and test store. This does not
// publish a workflow, install SkillHub packages or execute an LLM.
func TestSDLCCatalogImportDrafts(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	const project = "sdlc-staging-test"
	if err := s.PutProject(domain.Project{ID: project, Key: "SDLC", Name: "SDLC test project"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Sandbox(repo.GenericDockerSandboxID); !ok {
		if err := s.PutSandbox(domain.SandboxProfile{ID: repo.GenericDockerSandboxID, Name: "Test shared Docker metadata", Driver: domain.SandboxDriverDocker, Shared: true, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine"}}); err != nil {
			t.Fatal(err)
		}
	}
	router := New(s, engine.New(s, runtime.NewManager(t.TempDir())), tracker.NewService(), "", "")
	request := func(method, url, typ string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, url, bytes.NewReader(body))
		if typ != "" {
			r.Header.Set("Content-Type", typ)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, url, w.Code, w.Body.String())
		}
		return w
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	root := "../../catalog/universal-engineering-v1"
	capRoot := filepath.Join(root, "capability")
	entries := map[string]string{"manifest.json": string(read(filepath.Join(capRoot, "manifest.json")))}
	skills, err := filepath.Glob(filepath.Join(capRoot, "skills", "*", "SKILL.md"))
	if err != nil || len(skills) != 18 {
		t.Fatalf("skills %d %v", len(skills), err)
	}
	for _, p := range skills {
		rel, err := filepath.Rel(capRoot, p)
		if err != nil {
			t.Fatal(err)
		}
		entries[filepath.ToSlash(rel)] = string(read(p))
	}
	z := testCapabilityZip(t, entries)
	request("POST", "/api/capability-packs/preflight?projectId="+project, "application/zip", z)
	request("POST", "/api/capability-packs/import?confirm=1&projectId="+project, "application/zip", z)
	var pack struct {
		Roles []domain.AgentDefinition `json:"roles"`
	}
	if err := json.Unmarshal(read(filepath.Join(root, "role-pack.json")), &pack); err != nil {
		t.Fatal(err)
	}
	if len(pack.Roles) != 32 {
		t.Fatal("expected 32 roles")
	}
	for _, a := range pack.Roles {
		a.ProjectID = project
		for _, id := range a.Rules {
			r, ok := s.Rule(id)
			if !ok || r.ProjectID != project || r.Shared || r.Global {
				t.Fatalf("unresolved rule %s", id)
			}
		}
		for _, id := range a.Skills {
			sk, ok := s.Skill(id)
			if !ok || sk.ProjectID != project || sk.Shared || sk.Source != nil {
				t.Fatalf("unresolved core skill %s", id)
			}
			if b, ok := s.SkillFileContent(id, "SKILL.md"); !ok || len(b) == 0 {
				t.Fatalf("missing skill file %s", id)
			}
		}
		if a.PlatformMCP || a.KnowledgeBase || len(a.MCPServers)+len(a.Hooks) > 0 || a.ExecutorID != "" || a.Model != "" {
			t.Fatalf("unsafe role binding %s", a.ID)
		}
		body, _ := json.Marshal(a)
		request("PUT", "/api/agents", "application/json", body)
	}
	count := 0
	for _, dir := range []string{"sops", "pipelines"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			var w domain.WorkflowDefinition
			if err := json.Unmarshal(read(f), &w); err != nil {
				t.Fatal(err)
			}
			w.ProjectID = project
			body, _ := json.Marshal(w)
			request("PUT", "/api/workflows", "application/json", body)
			saved, ok := s.Workflow(w.ID)
			if !ok || saved.ProjectID != project || saved.Shared || saved.Status != "draft" || saved.PublishedRevision != 0 {
				t.Fatalf("unsafe saved workflow %s: %+v", w.ID, saved)
			}
			for _, n := range saved.Nodes {
				if n.Type == "sop" {
					child, ok := s.Workflow(n.SOPWorkflowID)
					if !ok || child.ProjectID != project || child.Status != "draft" || len(n.ArtifactOutputs) == 0 {
						t.Fatalf("unresolved child/output contract %s/%s", saved.ID, n.ID)
					}
				}
			}
			count++
		}
	}
	if count != 32 {
		t.Fatalf("workflows %d", count)
	}
}
