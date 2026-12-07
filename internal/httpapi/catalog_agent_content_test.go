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
