package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// A LOOP save re-checks every bound role. Platform-level roles belong to no
// project and every project may use them (see the catalog comment on
// filterAgentsForProject), so saving a LOOP that uses one must not be refused.
// A role of another project that was never shared stays refused.
func TestValidateWorkflowAgentScopesAllowsPlatformRoles(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(st.PutAgent(domain.AgentDefinition{ID: "platform-role", Name: "平台角色"}))
	check(st.PutAgent(domain.AgentDefinition{ID: "own-role", Name: "本项目角色", ProjectID: "p"}))
	check(st.PutAgent(domain.AgentDefinition{ID: "shared-role", Name: "共享角色", ProjectID: "q", Shared: true}))
	check(st.PutAgent(domain.AgentDefinition{ID: "private-role", Name: "他项目私有角色", ProjectID: "q"}))
	workflow := func(agentIDs ...string) domain.WorkflowDefinition {
		wf := domain.WorkflowDefinition{ID: "sop", Name: "LOOP", ProjectID: "p"}
		for _, id := range agentIDs {
			wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: id, Name: id, Type: "agent", AgentID: id})
		}
		return wf
	}
	for _, id := range []string{"platform-role", "own-role", "shared-role"} {
		if err := st.ValidateWorkflowAgentScopes(workflow(id)); err != nil {
			t.Fatalf("role %q rejected: %v", id, err)
		}
	}
	err = st.ValidateWorkflowAgentScopes(workflow("private-role"))
	if err == nil || !strings.Contains(err.Error(), "不属于当前项目且尚未共享") || !strings.Contains(err.Error(), "他项目私有角色") {
		t.Fatalf("private role error = %v", err)
	}
	// A platform-level LOOP is validated by the platform admin path, not here.
	if err := st.ValidateWorkflowAgentScopes(domain.WorkflowDefinition{ID: "platform-sop", Nodes: []domain.WorkflowNode{{ID: "n", Type: "agent", AgentID: "private-role"}}}); err != nil {
		t.Fatalf("projectless LOOP rejected: %v", err)
	}
}
