package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"agentflow/internal/domain"
)

func TestAgentContentEditPreservesConfigurationAndHistory(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	role := domain.AgentDefinition{
		ID: "content-reviewer", ProjectID: "platform", Name: "Reviewer", Version: 3,
		Description: "Before", Prompt: "Old instructions", ExecutorID: "codebuddy", Model: "test-model",
		Rules: []string{"style"}, Skills: []string{"review"}, MCPServers: []string{"tools"},
		Loop: domain.AgentLoopPolicy{Enabled: true, MaxIterations: 2}, PlatformMCP: true,
	}
	if err := f.s.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	before, _ := f.s.Agent(role.ID)
	save := func(projectID string, changes map[string]string, want int) domain.AgentDefinition {
		t.Helper()
		res := cvBRequest(t, f, http.MethodPut, "/api/agents", map[string]any{
			"id": role.ID, "projectId": projectID, "updatedAt": before.UpdatedAt, "changes": changes,
		}, true)
		if res.Code != want {
			t.Fatalf("role edit: HTTP %d, want %d: %s", res.Code, want, res.Body)
		}
		var result domain.AgentDefinition
		if want == http.StatusOK {
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	save("other", map[string]string{"name": "Wrong project"}, http.StatusConflict)
	save(role.ProjectID, map[string]string{"executorId": "unreviewed"}, http.StatusBadRequest)
	saved := save(role.ProjectID, map[string]string{"description": "", "prompt": "Check rate limits"}, http.StatusOK)
	want := before
	want.Description, want.Prompt, want.UpdatedAt = "", "Check rate limits", saved.UpdatedAt
	want.Version++
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("partial edit changed role configuration: got %+v, want %+v", saved, want)
	}
	save(role.ProjectID, map[string]string{"name": "Stale edit"}, http.StatusConflict)
	revisions := f.s.Revisions("agent", role.ID)
	var prior domain.AgentDefinition
	if len(revisions) != 1 || json.Unmarshal(revisions[0].Payload, &prior) != nil || !reflect.DeepEqual(prior, before) {
		t.Fatalf("expected one revision with the original role: %+v", revisions)
	}
}

func TestAgentContentEditWithoutSignedInUser(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	role := domain.AgentDefinition{
		ID: "anon-reviewer", ProjectID: "platform", Name: "Reviewer", Version: 1,
		Prompt: "Old instructions", ExecutorID: "codebuddy", Model: "test-model",
	}
	if err := f.s.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	before, _ := f.s.Agent(role.ID)
	// With auth not required the catalog PUT arrives without a signed-in
	// user; the edit must still save and record the prompt change instead of
	// dereferencing a nil editor.
	res := cvBRequest(t, f, http.MethodPut, "/api/agents", map[string]any{
		"id": role.ID, "projectId": role.ProjectID, "updatedAt": before.UpdatedAt,
		"changes": map[string]any{"prompt": "Check rate limits"},
	}, false)
	if res.Code != http.StatusOK {
		t.Fatalf("anonymous role edit: HTTP %d: %s", res.Code, res.Body)
	}
	var saved domain.AgentDefinition
	if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Prompt != "Check rate limits" || saved.Version != before.Version+1 {
		t.Fatalf("anonymous role edit not saved: %+v", saved)
	}
}

func TestAgentContentEditUpdatesRoleBindings(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	role := domain.AgentDefinition{
		ID: "binding-reviewer", ProjectID: "platform", Name: "Reviewer", Version: 3,
		Shared: true, Prompt: "Review the change", ExecutorID: "codebuddy", Model: "test-model",
		Rules: []string{"legacy-rule"}, Skills: []string{"legacy-skill"}, PlatformMCP: true,
	}
	rule := domain.RuleDefinition{ID: "new-rule", ProjectID: role.ProjectID, Name: "Review checks", Content: "Check validation."}
	foreign := domain.SkillDefinition{ID: "foreign-skill", ProjectID: "other", Name: "Private skill"}
	mcp := domain.MCPServerDefinition{ID: "review-mcp", ProjectID: role.ProjectID, Name: "Review tools", Scope: "project", Transport: "http", URL: "https://example.invalid/mcp"}
	for _, err := range []error{f.s.PutAgent(role), f.s.PutRule(rule), f.s.PutSkill(foreign), f.s.PutMCPServer(mcp)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	before, _ := f.s.Agent(role.ID)
	save := func(changes map[string]any, want int) domain.AgentDefinition {
		t.Helper()
		res := cvBRequest(t, f, http.MethodPut, "/api/agents", map[string]any{
			"id": role.ID, "projectId": role.ProjectID, "updatedAt": before.UpdatedAt, "changes": changes,
		}, true)
		if res.Code != want {
			t.Fatalf("role binding edit: HTTP %d, want %d: %s", res.Code, want, res.Body)
		}
		var result domain.AgentDefinition
		if want == http.StatusOK {
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	save(map[string]any{"skills": []string{foreign.ID}}, http.StatusBadRequest)
	changes := map[string]any{"rules": []string{"legacy-rule", rule.ID}, "skills": []string{}, "mcpServers": []string{mcp.ID}}
	saved := save(changes, http.StatusOK)
	want := before
	want.Rules, want.Skills, want.MCPServers = []string{"legacy-rule", rule.ID}, []string{}, []string{mcp.ID}
	want.Version, want.UpdatedAt = before.Version+1, saved.UpdatedAt
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("role binding update got %+v, want %+v", saved, want)
	}
	if stored, _ := f.s.Rule(rule.ID); !stored.Shared || stored.Content != rule.Content {
		t.Fatalf("shared role did not share the newly bound rule as in the role editor: %+v", stored)
	}
	save(changes, http.StatusConflict)
}
