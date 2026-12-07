package httpapi

import (
	"context"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// A chat in auto-approval mode calls save tools directly instead of through a
// draft. A LOOP the model saves without projectId must still land in the
// chat's project, or it never shows up in that project's LOOP templates.
func TestAssistantDirectSaveKeepsTheChatProject(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	user, ok := st.UserByLoginName("demo-owner")
	if !ok {
		t.Fatal("seed user")
	}
	api := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	h := &assistantHandlers{deps: &deps{repo: st}, api: api}
	ctx := withAssistantExecMode(context.Background(), assistantExecMode{AutoWrite: true})
	save := func(call assistantMCPCall) {
		t.Helper()
		if _, err := h.callAssistantPlatform(ctx, user, "platform", call); err != nil {
			t.Fatalf("%s: %v", call.Tool, err)
		}
	}
	listed := func(id string) bool {
		got := requestEmptyJSON[[]domain.WorkflowDefinition](t, api, "GET", "/api/workflows?projectId=platform", 200)
		for _, wf := range got {
			if wf.ID == id {
				return true
			}
		}
		return false
	}

	save(assistantMCPCall{Tool: "workflows_save", Arguments: map[string]any{"body": map[string]any{
		"id": "wf-chat", "name": "对话里聊出的 LOOP", "sandboxProfileId": repo.TestNativeSandboxID,
	}}})
	wf, ok := st.Workflow("wf-chat")
	if !ok || wf.ProjectID != "platform" {
		t.Fatalf("LOOP saved from the chat lost its project: %+v", wf)
	}
	if !listed("wf-chat") {
		t.Fatal("LOOP saved from the chat is missing from the project's templates")
	}

	// Editing it again without projectId keeps it in the project.
	save(assistantMCPCall{Tool: "workflows_save", Body: map[string]any{
		"id": "wf-chat", "name": "改过的 LOOP", "sandboxProfileId": repo.TestNativeSandboxID, "revision": wf.Revision,
	}})
	if wf, _ = st.Workflow("wf-chat"); wf.ProjectID != "platform" || wf.Name != "改过的 LOOP" || !listed("wf-chat") {
		t.Fatalf("edited LOOP left the project: %+v", wf)
	}

	// Other project resources saved directly get the chat's project too.
	save(assistantMCPCall{Tool: "rules_save", Arguments: map[string]any{"body": map[string]any{
		"id": "rule-chat", "name": "对话规则", "content": "保持简洁",
	}}})
	if rule, ok := st.Rule("rule-chat"); !ok || rule.ProjectID != "platform" {
		t.Fatalf("rule saved from the chat lost its project: %+v", rule)
	}

	// Only projectId is filled in: the repository handler still derives the
	// display name from the URL instead of reusing the id.
	save(assistantMCPCall{Tool: "repositories_save", Arguments: map[string]any{"body": map[string]any{
		"id": "repo-custom-id", "repoUrl": "https://github.com/acme/widgets",
	}}})
	if r, ok := st.Repository("repo-custom-id"); !ok || r.ProjectID != "platform" || r.Name != "widgets" {
		t.Fatalf("repository saved from the chat = %+v", r)
	}
}

// Editing an asset that already exists from a chat in another project keeps
// the asset's own project; the chat's project only applies to new assets.
func TestAssistantDirectSaveKeepsExistingAssetProject(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	user, ok := st.UserByLoginName("demo-owner")
	if !ok {
		t.Fatal("seed user")
	}
	if err := st.PutProject(domain.Project{ID: "proj-b", Key: "PB", Name: "项目 B", OwnerID: user.ID, Members: []domain.ProjectMember{{UserID: user.ID, Role: "maintainer"}}}); err != nil {
		t.Fatal(err)
	}
	api := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	h := &assistantHandlers{deps: &deps{repo: st}, api: api}
	ctx := withAssistantExecMode(context.Background(), assistantExecMode{AutoWrite: true})
	// The foreign-project check still hides a result owned by another
	// project from the model; what matters here is that the write itself
	// kept the owner.
	save := func(call assistantMCPCall) {
		t.Helper()
		if _, err := h.callAssistantPlatform(ctx, user, "proj-b", call); err != nil && err.Error() != "该资源不属于当前项目" {
			t.Fatalf("%s: %v", call.Tool, err)
		}
	}

	if err := st.PutWorkflow(domain.WorkflowDefinition{ID: "wf-shared-a", Name: "项目 A 的共享 LOOP", ProjectID: "platform", Shared: true, SandboxProfileID: repo.TestNativeSandboxID}); err != nil {
		t.Fatal(err)
	}
	wf, _ := st.Workflow("wf-shared-a")
	save(assistantMCPCall{Tool: "workflows_save", Body: map[string]any{
		"id": "wf-shared-a", "name": "在项目 B 里改过", "shared": true, "sandboxProfileId": repo.TestNativeSandboxID, "revision": wf.Revision,
	}})
	if wf, _ = st.Workflow("wf-shared-a"); wf.ProjectID != "platform" || wf.Name != "在项目 B 里改过" {
		t.Fatalf("shared LOOP edited from another project changed owner: %+v", wf)
	}

	box, ok := st.Sandbox(repo.GenericDockerSandboxID)
	if !ok {
		t.Fatal("platform default sandbox")
	}
	save(assistantMCPCall{Tool: "sandboxes_save", Body: map[string]any{
		"id": box.ID, "name": box.Name, "shared": box.Shared, "driver": box.Driver, "dockerfile": box.Dockerfile, "toolchain": "改过的工具链",
	}})
	if box, _ = st.Sandbox(repo.GenericDockerSandboxID); box.ProjectID != "platform" || box.Toolchain != "改过的工具链" {
		t.Fatalf("platform default sandbox saved from a project chat = %+v", box)
	}

	// A new asset still lands in the chat's project.
	save(assistantMCPCall{Tool: "workflows_save", Body: map[string]any{
		"id": "wf-new-b", "name": "项目 B 新建", "sandboxProfileId": repo.TestNativeSandboxID,
	}})
	if wf, ok := st.Workflow("wf-new-b"); !ok || wf.ProjectID != "proj-b" {
		t.Fatalf("new LOOP from project B chat = %+v", wf)
	}

	// A path.id alongside body.id does not make a new LOOP an update: the
	// save handler goes by body.id, so the target is looked up the same way.
	save(assistantMCPCall{Tool: "workflows_save", Arguments: map[string]any{
		"path": map[string]any{"id": "wf-new-path"},
		"body": map[string]any{"id": "wf-new-path", "name": "带 path.id 新建", "sandboxProfileId": repo.TestNativeSandboxID},
	}})
	if wf, ok := st.Workflow("wf-new-path"); !ok || wf.ProjectID != "proj-b" {
		t.Fatalf("new LOOP saved with path.id = %+v", wf)
	}
	wf, _ = st.Workflow("wf-shared-a")
	save(assistantMCPCall{Tool: "workflows_save", Arguments: map[string]any{
		"path": map[string]any{"id": "wf-shared-a"},
		"body": map[string]any{"id": "wf-shared-a", "name": "带 path.id 再改", "shared": true, "sandboxProfileId": repo.TestNativeSandboxID, "revision": wf.Revision},
	}})
	if wf, _ = st.Workflow("wf-shared-a"); wf.ProjectID != "platform" || wf.Name != "带 path.id 再改" {
		t.Fatalf("existing LOOP edited with path.id changed owner: %+v", wf)
	}
}
