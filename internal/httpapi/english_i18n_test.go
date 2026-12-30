package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"unicode"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestEnglishBootstrapCatalogAndPreflightLocalizeBuiltIns(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := repo.SeedTestGenericTemplates(store); err != nil {
		t.Fatal(err)
	}
	execution := engine.New(store, runtime.NewManager(t.TempDir()))
	execution.ConfigureExecution("", "", 0, false)
	handler := New(store, execution, tracker.NewService(), "", "")

	// 1. /api/bootstrap in English localizes built-in platform agent while preserving
	// persisted editable sandbox names (display localization happens at render time).
	originalSandbox, ok := store.Sandbox(repo.GenericDockerSandboxID)
	if !ok {
		t.Fatal("missing generic-docker sandbox")
	}
	bootReq := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	bootReq.Header.Set("X-LoopForge-Language", "en")
	bootRec := httptest.NewRecorder()
	handler.ServeHTTP(bootRec, bootReq)
	if bootRec.Code != http.StatusOK {
		t.Fatalf("bootstrap status %d: %s", bootRec.Code, bootRec.Body)
	}
	var boot struct {
		Agents    []domain.AgentDefinition `json:"agents"`
		Sandboxes []domain.SandboxProfile  `json:"sandboxes"`
	}
	if err := json.Unmarshal(bootRec.Body.Bytes(), &boot); err != nil {
		t.Fatal(err)
	}
	foundAgent, foundSandbox := false, false
	for _, a := range boot.Agents {
		if a.ID == engine.BaselineAlignAgentID {
			foundAgent = true
			if containsHan(a.Name) {
				t.Fatalf("expected English built-in agent name, got %q", a.Name)
			}
		}
	}
	for _, sb := range boot.Sandboxes {
		if sb.ID == repo.GenericDockerSandboxID {
			foundSandbox = true
			if sb.Name != originalSandbox.Name {
				t.Fatalf("expected persisted sandbox name %q in bootstrap, got %q", originalSandbox.Name, sb.Name)
			}
		}
	}
	if !foundAgent || !foundSandbox {
		t.Fatalf("expected built-in agent (%v) and generic-docker sandbox (%v) in bootstrap", foundAgent, foundSandbox)
	}

	// 1b. Admin English GET /api/sandboxes -> edit memory -> PUT /api/sandboxes must keep original DB name.
	sbGetReq := httptest.NewRequest(http.MethodGet, "/api/sandboxes", nil)
	sbGetReq.Header.Set("X-LoopForge-Language", "en")
	sbGetRec := httptest.NewRecorder()
	handler.ServeHTTP(sbGetRec, sbGetReq)
	if sbGetRec.Code != http.StatusOK {
		t.Fatalf("GET /api/sandboxes status %d: %s", sbGetRec.Code, sbGetRec.Body)
	}
	var fetchedSandboxes []domain.SandboxProfile
	if err := json.Unmarshal(sbGetRec.Body.Bytes(), &fetchedSandboxes); err != nil {
		t.Fatal(err)
	}
	var edited domain.SandboxProfile
	for _, sb := range fetchedSandboxes {
		if sb.ID == repo.GenericDockerSandboxID {
			edited = sb
			break
		}
	}
	if edited.Name != originalSandbox.Name {
		t.Fatalf("expected English GET /api/sandboxes to preserve persisted name %q, got %q", originalSandbox.Name, edited.Name)
	}
	edited.MemoryMiB = 4096
	// The default sandbox is referenced by the generic LOOPs: a quota change
	// is an impact field, so the save carries the impact acknowledgment.
	sbPutMap := map[string]any{"acknowledgeReferences": true}
	sbRaw, _ := json.Marshal(edited)
	if json.Unmarshal(sbRaw, &sbPutMap) != nil {
		t.Fatal("marshal sandbox for the impact acknowledgment")
	}
	sbPutBody, _ := json.Marshal(sbPutMap)
	sbPutReq := httptest.NewRequest(http.MethodPut, "/api/sandboxes", bytes.NewReader(sbPutBody))
	sbPutReq.Header.Set("Content-Type", "application/json")
	sbPutReq.Header.Set("X-LoopForge-Language", "en")
	sbPutRec := httptest.NewRecorder()
	handler.ServeHTTP(sbPutRec, sbPutReq)
	if sbPutRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/sandboxes status %d: %s", sbPutRec.Code, sbPutRec.Body)
	}
	savedSandbox, _ := store.Sandbox(repo.GenericDockerSandboxID)
	if savedSandbox.Name != originalSandbox.Name || savedSandbox.MemoryMiB != 4096 {
		t.Fatalf("expected persisted sandbox name %q with memory 4096, got name=%q memory=%d", originalSandbox.Name, savedSandbox.Name, savedSandbox.MemoryMiB)
	}

	// 1c. A user project role whose ID starts with "generic-" must NEVER be translated by /api/agents or /api/bootstrap.
	if err := store.PutProject(domain.Project{ID: "myproj", Name: "My Project"}); err != nil {
		t.Fatal(err)
	}
	customRole := domain.AgentDefinition{
		ID:        "generic-project-review",
		ProjectID: "myproj",
		Name:      "需求定型",
		Prompt:    "需求定型",
	}
	rolePutBody, _ := json.Marshal(customRole)
	rolePutReq := httptest.NewRequest(http.MethodPut, "/api/agents", bytes.NewReader(rolePutBody))
	rolePutReq.Header.Set("Content-Type", "application/json")
	rolePutRec := httptest.NewRecorder()
	handler.ServeHTTP(rolePutRec, rolePutReq)
	if rolePutRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/agents status %d: %s", rolePutRec.Code, rolePutRec.Body)
	}
	agentsReq := httptest.NewRequest(http.MethodGet, "/api/agents?projectId=myproj", nil)
	agentsReq.Header.Set("X-LoopForge-Language", "en")
	agentsRec := httptest.NewRecorder()
	handler.ServeHTTP(agentsRec, agentsReq)
	if agentsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/agents status %d: %s", agentsRec.Code, agentsRec.Body)
	}
	var projectAgents []domain.AgentDefinition
	if err := json.Unmarshal(agentsRec.Body.Bytes(), &projectAgents); err != nil {
		t.Fatal(err)
	}
	foundCustom := false
	for _, a := range projectAgents {
		if a.ID == "generic-project-review" {
			foundCustom = true
			if a.Name != "需求定型" || a.Prompt != "需求定型" {
				t.Fatalf("expected user project role with generic- prefix to preserve Name and Prompt, got name=%q prompt=%q", a.Name, a.Prompt)
			}
		}
	}
	if !foundCustom {
		t.Fatal("expected generic-project-review in GET /api/agents?projectId=myproj")
	}

	// Add a built-in approval node named "人工验收" to match production generic templates.
	tpl, ok := store.GenericTemplateByWorkflow(repo.GenericBackendDeliveryWorkflowID)
	if !ok {
		t.Fatal("missing generic-backend-delivery template")
	}
	tpl.Workflow.Nodes = append(tpl.Workflow.Nodes, domain.WorkflowNode{
		ID: "human-accept", Name: "人工验收", Type: "approval",
	})
	if err := store.PutGenericTemplate(tpl); err != nil {
		t.Fatal(err)
	}

	// 2. /api/runs/preflight on generic-backend-delivery localizes steps, roles, and sandbox.
	body, _ := json.Marshal(map[string]any{
		"workflowId": "generic-backend-delivery",
		"projectId":  "platform",
	})
	preReq := httptest.NewRequest(http.MethodPost, "/api/runs/preflight", bytes.NewReader(body))
	preReq.Header.Set("Content-Type", "application/json")
	preReq.Header.Set("X-LoopForge-Language", "en")
	preRec := httptest.NewRecorder()
	handler.ServeHTTP(preRec, preReq)
	if preRec.Code != http.StatusOK {
		t.Fatalf("preflight status %d: %s", preRec.Code, preRec.Body)
	}
	var check engine.SOPRunPreflight
	if err := json.Unmarshal(preRec.Body.Bytes(), &check); err != nil {
		t.Fatal(err)
	}
	if check.Sandbox != "Docker sandbox" {
		t.Fatalf("expected localized generic preflight sandbox, got %q", check.Sandbox)
	}
	byID := map[string]engine.SOPPreflightStep{}
	for _, step := range check.Steps {
		byID[step.ID] = step
	}
	if got := byID["human-accept"].Name; got != "Human acceptance" {
		t.Fatalf("expected localized approval step name, got %q", got)
	}
	if got := byID["requirement"]; got.Name != "Clarify requirements" || got.Role != "Clarify requirements" {
		t.Fatalf("expected localized requirement step/role, got %+v", got)
	}

	// 3. Built-in sandbox delete error in English has no Chinese.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/sandboxes?id="+repo.GenericDockerSandboxID, nil)
	delReq.Header.Set("X-LoopForge-Language", "en")
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting built-in sandbox, got %d: %s", delRec.Code, delRec.Body)
	}
	if containsHan(delRec.Body.String()) {
		t.Fatalf("expected English error for built-in sandbox delete, got %s", delRec.Body)
	}
}

func TestClassifyAssistantFailureHonorsLanguageContext(t *testing.T) {
	enCtx := locale.WithContext(context.Background(), locale.English)
	enFailure := classifyAssistantFailure(enCtx, context.DeadlineExceeded)
	if enFailure.Message == "" || enFailure.Suggestion == "" || containsHan(enFailure.Message) || containsHan(enFailure.Suggestion) {
		t.Fatalf("expected English assistant failure, got %+v", enFailure)
	}
	zhFailure := classifyAssistantFailure(context.Background(), context.DeadlineExceeded)
	if !containsHan(zhFailure.Message) || !containsHan(zhFailure.Suggestion) {
		t.Fatalf("expected Chinese default assistant failure, got %+v", zhFailure)
	}
}
