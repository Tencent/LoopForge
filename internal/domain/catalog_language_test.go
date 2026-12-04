package domain

import (
	"reflect"
	"testing"

	"agentflow/internal/locale"
)

// A Generic template is mutable admin/project data; the Generic bit does not
// authenticate every name, prompt, verification command or node instruction.
func TestEditableGenericCatalogAssetsPreserveRawDictionaryKeyAcrossLanguages(t *testing.T) {
	workflow := WorkflowDefinition{
		ID: "edited-generic", Generic: true, Name: "SOP 运行", Description: "SOP 运行",
		Nodes: []WorkflowNode{{ID: "node", Name: "Agent 浏览器", TaskPrompt: "SOP 运行", NodePrompt: "补充信息，重跑当前节点"}},
	}
	role := AgentDefinition{
		ID: "edited-role", Name: "Agent 浏览器", Description: "AI 助手任务", Prompt: "SOP 运行",
		Verification: []VerificationGate{{ID: "verify", Name: "SOP 运行", Commands: []string{"SOP 运行", "git status --short"}}},
	}
	for _, lang := range []locale.Language{locale.Chinese, locale.English, locale.Language("vi")} {
		if got := workflow.LocalizedTemplate(lang); !reflect.DeepEqual(got, workflow) {
			t.Fatalf("%s changed custom generic workflow fields: %+v", lang, got)
		}
		if got := role.LocalizedTemplateRole(lang); !reflect.DeepEqual(got, role) {
			t.Fatalf("%s changed custom role or executable gate: %+v", lang, got)
		}
	}
}

func TestLocalizedCatalogWorkflowKeepsStoredDefinition(t *testing.T) {
	const originalPrompt = "补充信息，重跑当前节点"
	const userPrompt = "检查「退款」需求的原文"
	workflow := WorkflowDefinition{
		ID: "built-in", Name: "SOP 运行", Description: "AI 助手任务", Generic: true,
		Nodes: []WorkflowNode{{ID: "browser", Name: "Agent 浏览器", TaskPrompt: originalPrompt, NodePrompt: userPrompt}},
	}
	english := workflow.LocalizedTemplate(locale.English)
	if !reflect.DeepEqual(english, workflow) {
		t.Fatalf("editable template text was rewritten: %+v", english)
	}
	english.Nodes[0].Name = "edited projection only"
	if workflow.Nodes[0].Name != "Agent 浏览器" ||
		workflow.Nodes[0].TaskPrompt != originalPrompt || workflow.LocalizedTemplate(locale.Chinese).Name != workflow.Name {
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
	if !reflect.DeepEqual(english, role) {
		t.Fatalf("editable role or gate was rewritten: %+v", english)
	}
	english.Verification[0].Commands[0] = "another command"
	original := role.LocalizedTemplateRole(locale.Chinese)
	if original.Verification[0].Name != "SOP 运行" || original.Verification[0].Commands[0] != command {
		t.Fatalf("the English projection modified the stored verification: %+v", original.Verification)
	}
	// The immutable platform message catalog can still translate UI chrome.
	if got := locale.English.Message("SOP 运行"); got != "SOP run" {
		t.Fatalf("platform-owned static label translation regressed: %q", got)
	}
}
