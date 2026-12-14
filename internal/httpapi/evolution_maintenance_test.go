package httpapi

import (
	"agentflow/internal/domain"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestMaintenanceIsScopedStaleSafeAndPreservesGate(t *testing.T) {
	env := newEvoTestEnv(t)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	s, h := env.store, env.router
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const path = "/api/evolution/maintenance"
	const query = "?projectId=evo-p"
	type response struct {
		Items   []maintenanceSummary
		Checked int
		CanSave bool
	}
	list := func() response { return requestJSON[response](t, h, "GET", path+query, nil, 200) }
	if got := list(); len(got.Items) != 0 || got.Checked == 0 {
		t.Fatalf("unexpected baseline %+v", got)
	}
	wf := env.wf
	wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: "accept", Name: "验收", Type: "approval", Approvers: &domain.NodeApprovers{Roles: []string{"owner"}}, RejectTo: "code", MaxReworks: 2})
	wf.Edges = []domain.WorkflowEdge{{ID: "accept-code", Source: "code", Target: "accept", When: "success"}}
	must(s.PutWorkflow(wf))
	wf, _ = s.Workflow(wf.ID)
	env.wf = wf
	frozen := env.seedRun(t, "started", "running", "running", "")
	rule := domain.RuleDefinition{ID: "rule", Name: "测试规则", ProjectID: wf.ProjectID, Content: "private rule content"}
	must(s.PutRule(rule))
	must(s.PutSkill(domain.SkillDefinition{ID: "skill", ProjectID: wf.ProjectID, Name: "技能", Content: "private file content"}))
	must(s.PutMCPServer(domain.MCPServerDefinition{ID: "tool", Name: "校验器", Scope: "project", ProjectID: wf.ProjectID, Transport: "http", URL: "https://example.invalid/mcp", Headers: map[string]string{"x-private": "private secret"}}))
	if got := list(); len(got.Items) != 0 {
		t.Fatal("unrelated assets must not affect the LOOP")
	}
	agent := env.agent
	agent.Rules = []string{"rule"}
	agent.Skills = []string{"skill"}
	agent.MCPServers = []string{"tool"}
	agent.Verification = []domain.VerificationGate{{ID: "tests", Mode: "command", Commands: []string{"private test command"}}}
	must(s.PutAgent(agent))
	index := list()
	if !index.CanSave || len(index.Items) != 1 || len(index.Items[0].Impacts) != 4 || index.Items[0].Blocker != "" || index.Items[0].ExistingGates != 1 || index.Items[0].NewEdges != 1 {
		t.Fatalf("wrong impact %+v", index)
	}
	raw, _ := json.Marshal(index)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), agent.Prompt) {
		t.Fatal("sensitive assets in impact list")
	}
	item := index.Items[0]
	req := map[string]any{"digest": item.Digest, "workflowId": item.WorkflowID}
	requestJSON[map[string]any](t, h, "POST", path+"/draft"+query, req, 400)
	req["confirmed"] = true
	rule.Content = "changed"
	must(s.PutRule(rule))
	requestJSON[map[string]any](t, h, "POST", path+"/draft"+query, req, 409)
	req["digest"] = list().Items[0].Digest
	draft := requestJSON[struct{ Draft domain.WorkflowDefinition }](t, h, "POST", path+"/draft"+query, req, 200).Draft
	if draft.ID == wf.ID || draft.Shared || draft.Status != "draft" || draft.Revision != 0 || len(draft.Nodes) != 3 || !slices.Equal(draft.Nodes[2].Approvers.Roles, []string{"owner"}) || draft.Nodes[2].RejectTo != "code" || draft.Nodes[0].Type != "approval" || draft.Edges[0].ID != "accept-code" || !strings.Contains(draft.Nodes[1].NodePrompt, "验证") {
		t.Fatalf("candidate violated source constraints %+v", draft)
	}
	if _, exists := s.Workflow(draft.ID); exists {
		t.Fatal("draft endpoint must not write to catalog directly")
	}
	must(s.PutWorkflow(draft))
	if item := list().Items[0]; item.ExistingID != draft.ID {
		t.Fatalf("existing candidate not recognized %+v", item)
	}
	requestJSON[map[string]any](t, h, "POST", path+"/draft"+query, req, 409)
	old, _ := s.Workflow(wf.ID)
	run, _ := s.RunProgress(frozen.ID)
	if old.Revision != wf.Revision || len(old.Nodes) != 2 || len(run.WorkflowSnapshot.Nodes) != 2 || run.WorkflowSnapshot.Revision != frozen.WorkflowSnapshot.Revision {
		t.Fatal("modified live catalog or active run")
	}
	rule.Global = true
	rule.WorkflowIDs = []string{wf.ID}
	must(s.PutRule(rule))
	for _, row := range list().Items {
		if row.WorkflowID == wf.ID && !strings.Contains(row.Blocker, "全局规则") {
			t.Fatalf("lost global bindings: %+v", row)
		}
	}
}
