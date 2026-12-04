package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A generic workflow flag is NOT proof that its individual rules and roles are
// platform-authored. An uploaded/shared rule matching the catalog dictionary
// must be byte-for-byte preserved in the execution workspace.
func TestMaterializeGenericFlagPreservesCustomRuleAndAgentBytes(t *testing.T) {
	workspace := t.TempDir()
	const original = "SOP 运行"
	role := domain.AgentDefinition{ID: "customer-role", Name: "Agent 浏览器", Prompt: original}
	bundle := domain.AgentAssetBundle{Rules: []domain.RuleDefinition{{
		ID: "customer-rule", Name: original, ProjectID: "customer-project",
		Shared: true, Global: true, Content: original,
	}}}
	_, err := materializeInvocation(workspace, "custom-generic", domain.ExecutorDefinition{Kind: "codex"}, role, bundle,
		InvocationOptions{Language: "en", LocalizeBuiltinAssets: true})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(workspace, ".agentflow", "rules", "customer-rule.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != original {
		t.Fatalf("custom rule changed by generic workflow translation: got %q want %q", raw, original)
	}
	system, err := os.ReadFile(filepath.Join(workspace, ".agentflow", "customer-role", "agent-system.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(system), "# Agent 浏览器") || !strings.Contains(string(system), "### SOP 运行") {
		t.Fatalf("custom rule/role labels changed in execution instructions: %q", system)
	}
}
