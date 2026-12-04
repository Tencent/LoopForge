package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
)

// An administrator can edit a Generic template. Adopting it in English must
// never translate an executable Rule body just because it equals UI copy.
func TestAdoptGenericWorkflowPreservesEditedRuleBytesInEnglish(t *testing.T) {
	h, store := newGenericTemplateServer(t)
	_ = h
	template, found := store.GenericTemplateByWorkflow(repo.GenericBackendDeliveryWorkflowID)
	if !found || len(template.Rules) == 0 {
		t.Fatal("expected backend Generic template with a Rule")
	}
	source := template.Rules[0]
	const raw = "SOP 运行" // This is an exact English platform dictionary key.
	template.Rules[0].Name = raw
	template.Rules[0].Description = raw
	template.Rules[0].Content = raw
	if err := store.PutGenericTemplate(template); err != nil {
		t.Fatal(err)
	}
	catalog := &catalogHandlers{deps: &deps{repo: store}}
	copied, err := catalog.adoptGenericWorkflow(template.Workflow, "alpha-rule-opaque", "Keep custom Rule", "owner", "alpha", locale.English)
	if err != nil {
		t.Fatal(err)
	}
	if copied.ID != "alpha-rule-opaque" {
		t.Fatalf("copied id %q", copied.ID)
	}
	rule, ok := findGenericProjectClone(source.ID, "alpha", store.Rule, func(v domain.RuleDefinition) string { return v.ProjectID })
	if !ok {
		t.Fatalf("cloned Rule %q not found", source.ID)
	}
	if rule.Name != raw || rule.Description != raw || rule.Content != raw {
		t.Fatalf("English adoption mutated editable Rule fields: name=%q description=%q content=%q", rule.Name, rule.Description, rule.Content)
	}
	// Re-adoption must reuse the project Rule, not overwrite later owner edits.
	rule.Content = "owner-controlled instructions; exact SOP 运行 must stay raw"
	rule.UpdatedAt = time.Now().UTC()
	if err := store.PutRule(rule); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.cloneGenericTemplateAgents(template.Workflow.ID, "alpha", locale.English); err != nil {
		t.Fatal(err)
	}
	again, ok := store.Rule(rule.ID)
	if !ok || again.Content != rule.Content {
		t.Fatalf("re-adoption overwrote user Rule: got=%q want=%q", again.Content, rule.Content)
	}
}

func TestEditableGenericRoleEnglishReadWritePreservesPromptAndCommands(t *testing.T) {
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "example-admin")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "wave4-generic-role-test-secret")
	handler, store := newGenericTemplateServer(t)
	if err := store.PutUser(domain.User{LoginName: "example-admin", ChineseName: "Administrator"}); err != nil {
		t.Fatal(err)
	}
	admin, ok := store.UserByLoginName("example-admin")
	if !ok || !store.IsPlatformAdmin(admin.LoginName) {
		t.Fatal("admin user setup failed")
	}
	template, ok := store.GenericTemplateByWorkflow(repo.GenericBackendDeliveryWorkflowID)
	if !ok || len(template.Agents) == 0 {
		t.Fatal("expected editable Generic roles")
	}
	const raw = "SOP 运行" // Exact platform dictionary key, but here authored executable data.
	roleID := template.Agents[0].ID
	template.Agents[0].Prompt = raw
	template.Agents[0].Verification = []domain.VerificationGate{{
		ID: "review", Name: raw, Mode: "command",
		ExecutionScope: domain.ExecutionScopeRun, Commands: []string{raw},
	}}
	if err := store.PutGenericTemplate(template); err != nil {
		t.Fatal(err)
	}
	path := "/api/workflows/" + template.Workflow.ID + "/agents"
	// The ordinary test helper sends no language header (legacy Chinese).
	// Exercise the actual English editor request, including its auth context.
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-LoopForge-Language", "en")
	req.Header.Set("Origin", "http://"+req.Host)
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{
		ID: admin.ID, LoginName: admin.LoginName, AuthTime: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("EN GET %s returned %d: %s", path, rec.Code, rec.Body.String())
	}
	var roles []domain.AgentDefinition
	if err := json.Unmarshal(rec.Body.Bytes(), &roles); err != nil {
		t.Fatal(err)
	}
	var selected domain.AgentDefinition
	for _, role := range roles {
		if role.ID == roleID {
			selected = role
			break
		}
	}
	if selected.ID == "" {
		t.Fatalf("role %q missing from EN editor response", roleID)
	}
	if selected.Prompt != raw || len(selected.Verification) != 1 ||
		selected.Verification[0].Commands[0] != raw || selected.Verification[0].Name != raw {
		t.Fatalf("EN GET mutated editable role: prompt=%q gates=%+v", selected.Prompt, selected.Verification)
	}
	payload, err := json.Marshal(selected)
	if err != nil {
		t.Fatal(err)
	}
	putReq := httptest.NewRequest(http.MethodPut, path, bytes.NewReader(payload))
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("X-LoopForge-Language", "en")
	putReq.Header.Set("Origin", "http://"+putReq.Host)
	putReq.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	putResponse := httptest.NewRecorder()
	handler.ServeHTTP(putResponse, putReq)
	if putResponse.Code != http.StatusOK {
		t.Fatalf("EN PUT %s returned %d: %s", path, putResponse.Code, putResponse.Body.String())
	}
	var saved domain.AgentDefinition
	if err := json.Unmarshal(putResponse.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Prompt != raw || saved.Verification[0].Commands[0] != raw {
		t.Fatalf("EN PUT returned mutated editor data: %+v", saved)
	}
	stored, ok := store.GenericTemplateByWorkflow(template.Workflow.ID)
	if !ok {
		t.Fatal("Generic template lost after saving unchanged")
	}
	for _, role := range stored.Agents {
		if role.ID == roleID {
			if role.Prompt != raw || role.Verification[0].Commands[0] != raw ||
				role.Verification[0].Name != raw {
				t.Fatalf("editor roundtrip overwrote authored role: prompt=%q gates=%+v", role.Prompt, role.Verification)
			}
			return
		}
	}
	t.Fatalf("persisted role %q missing", roleID)
}
