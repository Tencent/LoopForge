package domain

import (
	"testing"

	"agentflow/internal/locale"
)

func TestLocalizedCatalogWorkflowKeepsStoredDefinition(t *testing.T) {
	const originalPrompt = "补充信息，重跑当前节点"
	const userPrompt = "检查「退款」需求的原文"
	workflow := WorkflowDefinition{
		ID: "built-in", Name: "SOP 运行", Description: "AI 助手任务", Generic: true,
		Nodes: []WorkflowNode{{ID: "browser", Name: "Agent 浏览器", TaskPrompt: originalPrompt, NodePrompt: userPrompt}},
	}
	english := workflow.LocalizedTemplate(locale.English)
	if english.ID != workflow.ID || english.Name != "SOP run" || english.Description != "AI assistant task" ||
		english.Nodes[0].ID != "browser" || english.Nodes[0].Name != "Agent browser" ||
		english.Nodes[0].TaskPrompt != "Add context and rerun this step" || english.Nodes[0].NodePrompt != userPrompt {
		t.Fatalf("wrong localized template: %+v", english)
	}
	if workflow.Nodes[0].TaskPrompt != originalPrompt || workflow.LocalizedTemplate(locale.Chinese).Name != workflow.Name {
		t.Fatalf("the English projection modified the original workflow: %+v", workflow)
	}
	workflow.Generic = false
	if got := workflow.LocalizedTemplate(locale.English); got.Name != workflow.Name || got.Nodes[0].TaskPrompt != originalPrompt {
		t.Fatalf("a project workflow was translated: %+v", got)
	}
}

func TestLocalizedCatalogRoleKeepsVerificationAndCommand(t *testing.T) {
	const command = "git status --short"
	role := AgentDefinition{
		ID: "browser-role", Name: "Agent 浏览器", Description: "AI 助手任务", Prompt: "补充信息，重跑当前节点",
		Verification: []VerificationGate{{ID: "verify", Name: "SOP 运行", Commands: []string{command}}},
	}
	english := role.LocalizedTemplateRole(locale.English)
	if english.ID != role.ID || english.Name != "Agent browser" || english.Description != "AI assistant task" ||
		english.Prompt != "Add context and rerun this step" || english.Verification[0].ID != "verify" ||
		english.Verification[0].Name != "SOP run" || english.Verification[0].Commands[0] != command {
		t.Fatalf("wrong localized role: %+v", english)
	}
	english.Verification[0].Commands[0] = "another command"
	original := role.LocalizedTemplateRole(locale.Chinese)
	if original.Verification[0].Name != "SOP 运行" || original.Verification[0].Commands[0] != command {
		t.Fatalf("the English projection modified the stored verification: %+v", original.Verification)
	}
}
