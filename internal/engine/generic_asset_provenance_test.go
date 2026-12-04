package engine

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestGenericWorkflowEditedTemplateRoleKeepsUserInstructions(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	workflow := domain.WorkflowDefinition{ID: "generic-user-edited", Generic: true, Status: "published",
		Nodes: []domain.WorkflowNode{{ID: "step", Type: "agent", AgentID: "role", Name: "Agent 浏览器", NodePrompt: "SOP 运行"}}}
	source := repo.GenericTemplate{Workflow: workflow, Agents: []domain.AgentDefinition{{
		ID: "role", Version: 1, Name: "Agent 浏览器", Prompt: "Original template",
		Verification: []domain.VerificationGate{{ID: "review", Name: "SOP 运行", Commands: []string{"git status --short"}}},
	}}}
	if err := st.PutGenericTemplate(source); err != nil {
		t.Fatal(err)
	}
	edited := source.Agents[0]
	edited.Prompt = "SOP 运行" // User-selected string coincides with the translation dictionary.
	edited.Verification[0].Commands = []string{"SOP 运行"}
	saved, err := st.UpdateGenericAgent(workflow.ID, edited)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version <= edited.Version {
		t.Fatalf("edit revision not recorded: %+v", saved)
	}
	got := renderPromptWithStore(st, workflow, workflow.Nodes[0], domain.Run{
		Input: "Input from customer", ExecutionContext: domain.TelemetryContext{Language: "en"},
	})
	if !strings.Contains(got, edited.Prompt) || !strings.Contains(got, edited.Name) ||
		!strings.Contains(got, "SOP 运行") || strings.Contains(got, "SOP run") ||
		!strings.Contains(got, "Input from customer") {
		t.Fatalf("generic workflow mutated user-edited role/step text: %q", got)
	}
}

func TestGenericWorkflowCustomRoleAndNodeStayRaw(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	custom := domain.AgentDefinition{ID: "custom-role", Name: "Agent 浏览器", ProjectID: "project-user",
		Prompt: "SOP 运行", Verification: []domain.VerificationGate{{ID: "review", Name: "SOP 运行"}}}
	if err := st.PutAgent(custom); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ID: "work", Type: "agent", AgentID: custom.ID, Name: "Agent 浏览器",
		NodePrompt: "补充信息，重跑当前节点"}
	workflow := domain.WorkflowDefinition{ID: "generic-with-custom-node", ProjectID: "project-user",
		Generic: true, Nodes: []domain.WorkflowNode{node}}
	got := renderPromptWithStore(st, workflow, node, domain.Run{
		Input: "User input", ExecutionContext: domain.TelemetryContext{Language: "en", ProjectID: "project-user"},
	})
	for _, literal := range []string{"SOP 运行", "Agent 浏览器", "补充信息，重跑当前节点"} {
		if !strings.Contains(got, literal) {
			t.Fatalf("generic workflow rewrote custom instructions %q: %q", literal, got)
		}
	}
	for _, rewritten := range []string{"SOP run", "Agent browser", "Add context and rerun this step"} {
		if strings.Contains(got, rewritten) {
			t.Fatalf("dictionary translation applied to user text %q: %q", rewritten, got)
		}
	}
}
