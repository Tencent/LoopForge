package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestAssistantProjectCatalogUsesSharedLOOPAssets(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	h, _ := workbenchFixture(t)
	st := h.repo
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const source, target = "workbench", "catalog-target"
	check(st.PutUser(domain.User{LoginName: "catalog-target-owner"}))
	owner, _ := st.UserByLoginName("catalog-target-owner")
	check(st.PutProject(domain.Project{ID: target, Name: "Target", OwnerID: owner.ID}))
	recipe := &domain.SandboxDockerfile{
		Content: "FROM alpine\nCOPY build-marker /build-marker\n",
		Files:   map[string]string{"build-marker": "shared recipe"},
	}
	check(st.PutSandbox(domain.SandboxProfile{
		ID: "catalog-shared-box", Name: "Shared Docker", ProjectID: source,
		Shared: true, Driver: domain.SandboxDriverDocker, Dockerfile: recipe,
	}))
	check(st.PutSandbox(domain.SandboxProfile{
		ID: "catalog-private-box", Name: "Private Docker", ProjectID: source,
		Driver: domain.SandboxDriverDocker, Dockerfile: recipe,
	}))
	for _, skill := range []domain.SkillDefinition{
		{ID: "catalog-shared-skill", Name: "Shared skill", ProjectID: source, Shared: true, Content: "# Shared instructions"},
		{ID: "catalog-private-skill", Name: "Private skill", ProjectID: source},
		{ID: "catalog-target-skill", Name: "Target skill", ProjectID: target},
	} {
		check(st.PutSkill(skill))
	}
	check(st.PutSkillFiles("catalog-shared-skill", []repo.SkillFileInput{
		{Path: "assets/data.txt", Content: []byte("shared skill file"), Mode: 0o644},
	}))
	for _, workflow := range []domain.WorkflowDefinition{
		{ID: "catalog-shared-loop", Name: "Shared LOOP", ProjectID: source, Shared: true, SandboxProfileID: "catalog-shared-box",
			Nodes: []domain.WorkflowNode{{ID: "step", Name: "Step", Type: "approval"}}},
		{ID: "catalog-private-loop", Name: "Private LOOP", ProjectID: source},
		{ID: "catalog-target-loop", Name: "Target LOOP", ProjectID: target},
	} {
		check(st.PutWorkflow(workflow))
	}
	h.engine = engine.New(st, runtime.NewManager(t.TempDir()))
	h.engine.ConfigureExecution("test", "test", time.Second, false)
	h.api = New(st, h.engine, tracker.NewService(), "", "")
	ctx := context.Background()

	for _, tc := range []struct {
		tool, prefix string
		wantIDs      []string
	}{
		{"skills_list", "skill", []string{"catalog-shared-skill", "catalog-target-skill"}},
		{"workflows_list", "loop", []string{"catalog-shared-loop", "catalog-target-loop"}},
		{"sandboxes_list", "box", []string{"catalog-shared-box"}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			sharedID := "catalog-shared-" + tc.prefix
			query := map[string]any{"ids": strings.Join(append(slices.Clone(tc.wantIDs), "catalog-private-"+tc.prefix), ",")}
			result, err := h.callAssistantPlatform(ctx, owner, target, assistantMCPCall{Tool: tc.tool, Query: query})
			if err != nil {
				t.Fatal(err)
			}
			var items []struct {
				ID         string                    `json:"id"`
				Content    string                    `json:"content"`
				Dockerfile *domain.SandboxDockerfile `json:"dockerfile"`
			}
			if err := json.Unmarshal([]byte(result), &items); err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, item := range items {
				ids = append(ids, item.ID)
				if item.ID != sharedID {
					continue
				}
				if tc.prefix == "skill" && item.Content != "# Shared instructions" {
					t.Fatalf("shared skill definition lost its content: %+v", item)
				}
				if tc.prefix == "box" && (item.Dockerfile == nil || item.Dockerfile.Content != recipe.Content || item.Dockerfile.Files["build-marker"] != "shared recipe") {
					t.Fatalf("shared sandbox lost its Docker build context: %+v", item)
				}
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.wantIDs) {
				t.Errorf("listed %v, want %v", ids, tc.wantIDs)
			}
		})
	}

	t.Run("workflows_get", func(t *testing.T) {
		read := func(id string, user domain.User) (string, error) {
			return h.callAssistantPlatform(ctx, user, target, assistantMCPCall{
				Tool: "workflows_get", Path: map[string]any{"id": id},
			})
		}
		result, err := read("catalog-shared-loop", owner)
		if err != nil {
			t.Fatal(err)
		}
		var wf domain.WorkflowDefinition
		if err := json.Unmarshal([]byte(result), &wf); err != nil || wf.ProjectID != source || wf.SandboxProfileID != "catalog-shared-box" || len(wf.Nodes) != 1 {
			t.Fatalf("shared LOOP definition = %+v, %v", wf, err)
		}
		if _, err := read("catalog-private-loop", owner); err == nil {
			t.Fatal("target owner could read a private source LOOP")
		}
		// Even if the HTTP handler can authorize this editor in the source
		// project, the tool call is still scoped to the target project.
		sourceProject, _ := st.Project(source)
		sourceOwner, _ := st.User(sourceProject.OwnerID)
		if _, err := read("catalog-private-loop", sourceOwner); err == nil {
			t.Fatal("current-project tool boundary allowed a private foreign LOOP")
		}
	})

	t.Run("target_run", func(t *testing.T) {
		role := domain.AgentDefinition{ID: "catalog-target-role", Name: "Target role", ProjectID: target, ExecutorID: "mock", Skills: []string{"catalog-shared-skill"}}
		check(st.PutAgent(role))
		wf := domain.WorkflowDefinition{
			ID: "catalog-consumer-loop", Name: "Consumer", ProjectID: target, SandboxProfileID: "catalog-shared-box",
			Nodes: []domain.WorkflowNode{
				{ID: "role", Name: "Run role", Type: "agent", AgentID: role.ID},
				{ID: "child", Name: "Run shared LOOP", Type: "sop", SOPWorkflowID: "catalog-shared-loop"},
			},
			Edges: []domain.WorkflowEdge{{Source: "role", Target: "child", When: "success"}},
		}
		requestJSONAuthed[domain.WorkflowDefinition](t, h.api, owner, http.MethodPut, "/api/workflows", wf, http.StatusOK)
		run := requestJSONAuthed[domain.Run](t, h.api, owner, http.MethodPost, "/api/runs", map[string]any{
			"projectId": target, "workflowId": wf.ID,
		}, http.StatusCreated)
		stored, _ := st.RunState(run.ID)
		box := stored.WorkflowSnapshot.SandboxSnapshot
		if stored.ExecutionContext.ProjectID != target || box == nil || box.Profile.ID != wf.SandboxProfileID ||
			box.Dockerfile == nil || box.Dockerfile.Content != recipe.Content || box.Dockerfile.Files["build-marker"] != "shared recipe" {
			t.Fatalf("wrong sandbox for target run: %+v", box)
		}
		assets := h.engine.RoleAssets(role, target, owner.ID)
		if len(assets.Skills) != 1 || assets.Skills[0].ID != "catalog-shared-skill" ||
			string(assets.SkillFiles["catalog-shared-skill"]["assets/data.txt"]) != "shared skill file" {
			t.Fatalf("target role did not resolve the full shared skill: %+v", assets)
		}
	})
}
