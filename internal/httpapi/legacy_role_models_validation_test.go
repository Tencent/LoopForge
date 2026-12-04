package httpapi

import (
	"net/http"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Legacy fixed-CLI roles existed before an explicit model was required. An
// unrelated metadata edit must preserve their exact executor/model/prompt,
// while changing an executor or creating a role must satisfy the new rule.
func TestWave3LegacyRoleMetadataEditPreservesDefaultModel(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	const projectID = "wave3-legacy-project"
	if err := s.PutProject(domain.Project{ID: projectID, Name: "Legacy roles"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	for _, kind := range []string{"pi", "opencode", "kimi"} {
		t.Run(kind, func(t *testing.T) {
			role := domain.AgentDefinition{
				ID: "legacy-" + kind, Name: "自定义角色 · Dữ liệu riêng", ProjectID: projectID,
				Version: 1, ExecutorID: kind, Model: "default", Prompt: "原始用户指令 giữ nguyên",
			}
			if err := s.PutAgentWithSharing(role); err != nil {
				t.Fatal(err)
			}
			edited := role
			edited.Version = 2
			edited.Description = "Chỉ sửa mô tả · user metadata"
			saved := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", edited, http.StatusOK)
			if saved.ID != role.ID || saved.Name != role.Name || saved.Prompt != role.Prompt ||
				saved.ExecutorID != kind || saved.Model != "default" || saved.Description != edited.Description {
				t.Fatalf("metadata-only edit changed legacy identity, prompt or model: %+v", saved)
			}

			// Switching away from a grandfathered executor/model pair is not
			// a metadata-only edit; an explicit model is then required.
			switched := edited
			if kind == "pi" {
				switched.ExecutorID = "opencode"
			} else {
				switched.ExecutorID = "pi"
			}
			requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", switched, http.StatusBadRequest)
			unchanged, ok := s.Agent(role.ID)
			if !ok || unchanged.ExecutorID != kind || unchanged.Model != "default" ||
				unchanged.Name != role.Name || unchanged.Prompt != role.Prompt {
				t.Fatalf("rejected executor switch mutated legacy role: %+v", unchanged)
			}
			cleared := edited
			cleared.Model = ""
			requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", cleared, http.StatusBadRequest)
			unchanged, ok = s.Agent(role.ID)
			if !ok || unchanged.ExecutorID != kind || unchanged.Model != "default" {
				t.Fatalf("rejected model clear mutated legacy role: %+v", unchanged)
			}

			// An explicit model is a valid deliberate migration away from legacy.
			upgraded := edited
			upgraded.Model = "explicit-provider-model"
			upgradedRole := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", upgraded, http.StatusOK)
			if upgradedRole.ExecutorID != kind || upgradedRole.Model != upgraded.Model ||
				upgradedRole.Name != role.Name || upgradedRole.Prompt != role.Prompt {
				t.Fatalf("explicit upgrade corrupted role identity or content: %+v", upgradedRole)
			}

			// A new fixed-CLI role cannot silently inherit an unspecified model.
			fresh := domain.AgentDefinition{
				ID: "new-" + kind, Name: "New fixed CLI role", ProjectID: projectID,
				Version: 1, ExecutorID: kind, Model: "default",
			}
			requestJSON[map[string]string](t, h, http.MethodPut, "/api/agents", fresh, http.StatusBadRequest)
			if _, exists := s.Agent(fresh.ID); exists {
				t.Fatal("invalid new fixed-CLI role was persisted")
			}
			fresh.Model = "provider-specific-model"
			accepted := requestJSON[domain.AgentDefinition](t, h, http.MethodPut, "/api/agents", fresh, http.StatusOK)
			if accepted.ExecutorID != kind || accepted.Model != fresh.Model {
				t.Fatalf("explicit model was not preserved: %+v", accepted)
			}
		})
	}
}
