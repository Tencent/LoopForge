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
}
