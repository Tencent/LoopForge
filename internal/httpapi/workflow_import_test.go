package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/mcpclient"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

const importEndpoint = "/api/workflows/import"

func loopHubRequest() map[string]any {
	return map[string]any{
		"projectId": "alpha", "name": "Delivery",
		"executors": map[string]any{"claude-code": map[string]string{"id": "codex", "model": "custom"}},
		"bindings":  map[string]any{"mcpServers": map[string]string{"git": ""}},
		"package": map[string]any{
			"Workflow": domain.WorkflowDefinition{
				ID: "original", ProjectID: "beta", Name: "Source", Version: 4, Status: "published", Generic: true, Shared: true,
				Tags: []string{"generic-source:original", "delivery"}, ProjectCredentialIDs: []string{"secret"},
				Nodes: []domain.WorkflowNode{
					{ID: "start", Name: "Start", Type: "agent", AgentID: "role", ExecutionRunnerID: "machine"},
					{ID: "accept", Name: "Accept", Type: "approval", RejectTo: "start", TaskPrompt: "Review"},
				},
				Edges: []domain.WorkflowEdge{{ID: "e", Source: "start", Target: "accept", When: "success"}},
			},
			"Agents": []domain.AgentDefinition{{ID: "role", Name: "Author", ExecutorID: "claude-code", Prompt: "Write docs", PlatformMCP: true, Shared: true,
				Rules: []string{"rule"}, Skills: []string{"skill"}, MCPServers: []string{"git"}}},
			"Rules":  []domain.RuleDefinition{{ID: "rule", Name: "Rule", Content: "Quality first", Shared: true, Global: true}},
			"Skills": []domain.SkillDefinition{{ID: "skill", Name: "Skill", Content: "Write documentation"}},
		},
	}
}

func TestImportWorkflowCreatesIndependentPrivateDraft(t *testing.T) {
	h, s := newGenericTemplateServer(t)
	if err := s.PutRule(domain.RuleDefinition{ID: "rule", Name: "Existing", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	body := loopHubRequest()
	imported := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
	w, ok := s.Workflow(imported.ID)
	if !ok || w.ProjectID != "alpha" || w.ID == "original" || w.Shared || w.Generic || w.Status != "draft" || w.Revision != 1 || !w.AutoSelectSandbox || len(w.ProjectCredentialIDs) > 0 || len(w.Tags) != 1 || w.Nodes[1].RejectTo != "start" || w.Nodes[0].ExecutionRunnerID != "" {
		t.Fatalf("unexpected workflow: %+v", w)
	}
	role, ok := s.Agent(w.Nodes[0].AgentID)
	if !ok || role.ID == "role" || role.ProjectID != "alpha" || role.Shared || role.PlatformMCP || role.Model != "custom" || role.ExecutorID != "codex" || len(role.MCPServers) > 0 || len(role.Rules) != 1 || len(role.Skills) != 1 {
		t.Fatalf("unexpected role: %+v", role)
	}
	r, ok := s.Rule(role.Rules[0])
	if !ok || r.ID == "rule" || r.Global || r.Shared || r.Content != "Quality first" || r.ProjectID != "alpha" {
		t.Fatalf("unexpected rule: %+v", r)
	}
	if prev, _ := s.Rule("rule"); prev.Name != "Existing" {
		t.Fatal("overwrote existing rule")
	}
	if skill, ok := s.Skill(role.Skills[0]); !ok || skill.ID == "skill" || skill.ProjectID != "alpha" || len(skill.FileRefs) != 1 {
		t.Fatalf("unexpected skill: %+v", skill)
	}
	again := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
	if again.ID == w.ID || again.Nodes[0].AgentID == role.ID {
		t.Fatal("second import replaced the first draft")
	}
}

func TestImportWorkflowRejectsInvalidBindingsAndGraph(t *testing.T) {
	h, s := newGenericTemplateServer(t)
	if err := s.PutSandbox(domain.SandboxProfile{ID: "private", Name: "Private", Driver: "native", ProjectID: "beta"}); err != nil {
		t.Fatal(err)
	}
	foreign := ""
	for _, m := range s.MCPServers() {
		if m.ProjectID == "beta" {
			foreign = m.ID
			break
		}
	}
	if foreign == "" {
		t.Fatal("missing MCP fixture")
	}
	count := func() int { return len(s.Workflows()) + len(s.Agents()) + len(s.Skills()) + len(s.Rules()) }
	before := count()
	for name, mutate := range map[string]func(map[string]any, map[string]any){
		"unknown project": func(b, p map[string]any) { b["projectId"] = "unknown" },
		"private sandbox": func(b, p map[string]any) { b["sandboxProfileId"] = "private" },
		"foreign MCP": func(b, p map[string]any) {
			b["bindings"] = map[string]any{"mcpServers": map[string]string{"git": foreign}}
		},
		"missing selection": func(b, p map[string]any) { delete(b, "bindings") },
		"invalid executor": func(b, p map[string]any) {
			b["executors"] = map[string]any{"claude-code": map[string]string{"id": "missing"}}
		},
		"missing role":       func(b, p map[string]any) { delete(p, "Agents") },
		"cycle":              func(b, p map[string]any) { p["Workflow"].(domain.WorkflowDefinition).Edges[0].Target = "start" },
		"missing rule":       func(b, p map[string]any) { delete(p, "Rules") },
		"invalid on failure": func(b, p map[string]any) { p["Workflow"].(domain.WorkflowDefinition).Nodes[0].OnFailure = "unexpected" },
		"unknown kind":       func(b, p map[string]any) { p["Workflow"].(domain.WorkflowDefinition).Nodes[0].Type = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			body := loopHubRequest()
			mutate(body, body["package"].(map[string]any))
			requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
			if count() != before {
				t.Fatal("invalid import changed the catalog")
			}
		})
	}
}

func TestImportWorkflowRollsBackOnWriteFailure(t *testing.T) {
	_, s := newGenericTemplateServer(t)
	pkg := repo.GenericTemplate{
		Workflow: domain.WorkflowDefinition{ID: "broken", Name: "Broken", ProjectID: "alpha", SandboxProfileID: "missing"},
		Agents:   []domain.AgentDefinition{{ID: "pending-role", Name: "Author", ProjectID: "alpha"}},
		Rules:    []domain.RuleDefinition{{ID: "pending-rule", Name: "Rule", ProjectID: "alpha"}},
		Skills:   []domain.SkillDefinition{{ID: "pending-skill", Name: "Skill", ProjectID: "alpha", Content: "Guide"}},
	}
	if _, err := s.CreateWorkflowPackage(pkg, nil); err == nil {
		t.Fatal("expected write failure")
	}
	_, role := s.Agent("pending-role")
	_, rule := s.Rule("pending-rule")
	_, skill := s.Skill("pending-skill")
	if role || rule || skill || workflowRowExists(t, s, "broken") {
		t.Fatal("failed import left partial data")
	}
}

func TestImportWorkflowSkillDirectory(t *testing.T) {
	h, s := newGenericTemplateServer(t)
	body := loopHubRequest()
	p := body["package"].(map[string]any)
	files := map[string]string{"SKILL.md": "Read references/guide.md", "references/guide.md": "Evidence"}
	p["Skills"] = []domain.SkillDefinition{{ID: "skill", Name: "Review", Files: files, ProjectID: "beta", Shared: true}}
	w := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
	role, _ := s.Agent(w.Nodes[0].AgentID)
	skill, ok := s.Skill(role.Skills[0])
	if !ok || skill.Shared || skill.ProjectID != "alpha" || len(skill.FileRefs) != 2 || len(skill.Files) != 0 {
		t.Fatalf("unexpected skill metadata: %+v", skill)
	}
	for path, want := range files {
		if got, exists := s.SkillFileContent(skill.ID, path); !exists || string(got) != want {
			t.Errorf("missing skill file %s", path)
		}
	}
	for _, bad := range []string{"../file", "/root", `ref\file`, "scripts/check.sh"} {
		files[bad] = "text"
		requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
		delete(files, bad)
	}
	delete(files, "SKILL.md")
	requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
}

func TestImportWorkflowBusinessServiceCanBeDeferred(t *testing.T) {
	h, s := newGenericTemplateServer(t)
	body := loopHubRequest()
	p := body["package"].(map[string]any)
	p["metadata"] = map[string]int{"schemaVersion": 1}
	requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
	p["MCPServers"] = []domain.MCPRequirement{{ID: "git", Name: "Reviews", Type: "business", Required: true, ServerID: "external",
		Tools: []domain.MCPToolRequirement{{Name: "review", Access: "write"}}}}
	w := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
	role, _ := s.Agent(w.Nodes[0].AgentID)
	if len(role.MCPRequirements) != 1 || role.MCPRequirements[0].ServerID != "" || len(role.MCPServers) != 0 {
		t.Fatal("unexpected MCP binding")
	}
	e := engine.New(s, runtime.NewManager(t.TempDir()))
	if _, err := e.PreflightSOPRun(context.Background(), w.ID, nil, domain.TelemetryContext{ProjectID: "alpha"}); err == nil || !strings.Contains(err.Error(), "Reviews") {
		t.Fatalf("expected missing service, got %v", err)
	}
	var service string
	for _, m := range s.MCPServers() {
		if m.ProjectID == "alpha" && m.Scope == "project" {
			service = m.ID
			break
		}
	}
	if service == "" {
		t.Fatal("missing project service")
	}
	role.MCPServers = []string{service}
	role.MCPRequirements[0].ServerID = service
	role.MCPRequirements[0].Required = false
	role = requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", role, http.StatusOK)
	if !role.MCPRequirements[0].Required || role.MCPRequirements[0].ServerID != service {
		t.Fatal("binding must preserve the original contract")
	}
	body["bindings"] = map[string]any{"mcpServers": map[string]string{"git": service}}
	requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
	body["confirmedWrites"] = true
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
}

func TestImportWorkflowDockerfileRequiresReview(t *testing.T) {
	h, s := newGenericTemplateServer(t)
	body := loopHubRequest()
	p := body["package"].(map[string]any)
	p["Sandbox"] = map[string]any{"name": "Review", "driver": "docker", "privileged": true, "environment": map[string]string{"X": "hidden"}, "dockerfile": map[string]string{"content": "FROM scratch"}}
	body["createSandbox"] = true
	requestJSON[map[string]string](t, h, http.MethodPost, importEndpoint, body, http.StatusBadRequest)
	body["reviewed"] = true
	w := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, importEndpoint, body, http.StatusCreated)
	box, ok := s.Sandbox(w.SandboxProfileID)
	if !ok || box.ProjectID != "alpha" || box.Privileged || len(box.Environment) != 0 || box.Dockerfile.Content != "FROM scratch" || w.AutoSelectSandbox {
		t.Fatalf("unexpected sandbox %+v", box)
	}
}

func TestMCPToolContracts(t *testing.T) {
	tools := []mcpclient.Tool{
		{Name: "lookup", InputSchema: []byte(`{"properties":{"id":{"type":"string"}},"required":["id"]}`)},
		{Name: "unknown"},
	}
	need := []domain.MCPToolRequirement{
		{Name: "lookup", Parameters: map[string]string{"id": "string"}},
		{Name: "lookup", Parameters: map[string]string{"id": "number"}},
		{Name: "unknown", Parameters: map[string]string{"id": "string"}},
		{Name: "lookup"}, {Name: "absent"},
	}
	if got := checkMCPToolContracts(need, tools); !slices.Equal(got, []string{"match", "parameters", "unknown", "name", "missing"}) {
		t.Fatal(got)
	}
}
