package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Exercise the candidate roles through the real importer/handler and runtime
// asset resolver using an ephemeral database. This is contract evidence only:
// it does not execute a provider, approve an asset, or write a production row.
func TestSDLCRoleContractsResolveAfterImport(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const project = "sdlc-role-contract-test"
	if err := st.PutProject(domain.Project{ID: project, Key: "SDLCROLE", Name: "Role contract acceptance fixture"}); err != nil {
		t.Fatal(err)
	}
	e := engine.New(st, runtime.NewManager(t.TempDir()))
	router := New(st, e, tracker.NewService(), "", "")
	request := func(t *testing.T, method, route, contentType string, body []byte) []byte {
		t.Helper()
		req := httptest.NewRequest(method, route, bytes.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, route, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	root := "../../catalog/universal-engineering-v1"
	capRoot := filepath.Join(root, "capability")
	entries := map[string]string{"manifest.json": string(read(filepath.Join(capRoot, "manifest.json")))}
	files, err := filepath.Glob(filepath.Join(capRoot, "skills", "*", "SKILL.md"))
	if err != nil || len(files) != 18 {
		t.Fatalf("expected 18 skill files, got %d: %v", len(files), err)
	}
	for _, path := range files {
		rel, err := filepath.Rel(capRoot, path)
		if err != nil {
			t.Fatal(err)
		}
		entries[filepath.ToSlash(rel)] = string(read(path))
	}
	z := testCapabilityZip(t, entries)
	request(t, http.MethodPost, "/api/capability-packs/preflight?projectId="+project, "application/zip", z)
	request(t, http.MethodPost, "/api/capability-packs/import?confirm=1&projectId="+project, "application/zip", z)
	var pack struct {
		Roles []domain.AgentDefinition `json:"roles"`
	}
	if err := json.Unmarshal(read(filepath.Join(root, "role-pack.json")), &pack); err != nil {
		t.Fatal(err)
	}
	if len(pack.Roles) != 32 {
		t.Fatalf("expected 32 roles, got %d", len(pack.Roles))
	}

	for _, source := range pack.Roles {
		t.Run(source.ID, func(t *testing.T) {
			source.ProjectID = project
			payload, err := json.Marshal(source)
			if err != nil {
				t.Fatal(err)
			}
			request(t, http.MethodPut, "/api/agents", "application/json", payload)
			var stored domain.AgentDefinition
			if err := json.Unmarshal(request(t, http.MethodGet, "/api/agents/"+source.ID, "", nil), &stored); err != nil {
				t.Fatal(err)
			}
			wantVersion := source.Version
			if wantVersion == 0 {
				wantVersion = 1
			}
			if stored.ID != source.ID || stored.Version != wantVersion || stored.ProjectID != project || stored.Shared ||
				stored.Name != source.Name || stored.Description != source.Description || stored.Prompt != source.Prompt {
				t.Fatal("import changed role identity, metadata, prompt or scope")
			}
			if stored.ExecutorID != source.ExecutorID || stored.Model != source.Model || stored.Effort != source.Effort ||
				stored.PlatformMCP != source.PlatformMCP || stored.KnowledgeBase != source.KnowledgeBase ||
				!slices.Equal(stored.MCPServers, source.MCPServers) || len(stored.Hooks) != len(source.Hooks) ||
				len(stored.Interventions) != len(source.Interventions) || !reflect.DeepEqual(stored.Loop, source.Loop) {
				t.Fatal("import changed role execution or permission contract")
			}
			if !slices.Equal(stored.Rules, source.Rules) || !slices.Equal(stored.Skills, source.Skills) ||
				!slices.Equal(stored.ArtifactOutputs, source.ArtifactOutputs) ||
				!reflect.DeepEqual(stored.Verification, source.Verification) {
				t.Fatal("import changed role dependencies or deliverables")
			}

			assets := e.RoleAssets(stored, project, 1)
			var resolvedRules, resolvedSkills []string
			for _, rule := range assets.Rules {
				resolvedRules = append(resolvedRules, rule.ID)
				if rule.ProjectID != project || rule.Shared {
					t.Fatalf("rule %s unexpectedly outside private staging", rule.ID)
				}
			}
			for _, skill := range assets.Skills {
				resolvedSkills = append(resolvedSkills, skill.ID)
				if skill.ProjectID != project || skill.Shared {
					t.Fatalf("skill %s unexpectedly outside private staging", skill.ID)
				}
				key := filepath.ToSlash(filepath.Join("skills", skill.ID, "SKILL.md"))
				want, exists := entries[key]
				got := assets.SkillFiles[skill.ID]["SKILL.md"]
				if !exists || len(got) == 0 || !bytes.Equal(got, []byte(want)) {
					t.Fatalf("runtime did not resolve exact skill bytes: %s", skill.ID)
				}
			}
			if !slices.Equal(resolvedRules, source.Rules) || !slices.Equal(resolvedSkills, source.Skills) {
				t.Fatal("runtime silently dropped or altered a requested role binding")
			}
			if len(assets.MCPServers) != 0 {
				t.Fatal("unapproved MCP server injected into draft role")
			}
			foreign := e.RoleAssets(stored, "another-project", 1)
			if len(foreign.Rules) != 0 || len(foreign.Skills) != 0 || len(foreign.MCPServers) != 0 {
				t.Fatal("private role bindings escaped their project")
			}
		})
	}
}
