package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// TestWorkflowSaveRequiresExistingSandboxProfile 校验 LOOP 保存路径上的沙箱档案检查：
// 标识缺失与档案不存在都由 requireWorkflowSandbox 统一回 400，且文案保持不变。
func TestWorkflowSaveRequiresExistingSandboxProfile(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	// FR-002 R3: missing/blank sandboxProfileId never falls back to the default
	// sandbox and shares one non-leaking message/code with unknown IDs.
	missingID := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha",
	}, http.StatusBadRequest)
	if missingID["code"] != domain.SandboxReferenceUnavailableCode || strings.TrimSpace(missingID["error"]) == "" {
		t.Fatalf("missing sandboxProfileId response = %v", missingID)
	}

	unknownID := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", domain.WorkflowDefinition{
		ID: "alpha-flow", Name: "Alpha flow", ProjectID: "alpha", SandboxProfileID: "ghost-sandbox",
	}, http.StatusBadRequest)
	if unknownID["code"] != domain.SandboxReferenceUnavailableCode || unknownID["error"] != missingID["error"] {
		t.Fatalf("unknown sandboxProfileId response = %v, want same non-leaking error %v", unknownID, missingID)
	}

	if _, exists := s.Workflow("alpha-flow"); exists {
		t.Fatal("rejected workflow must not be stored")
	}
}

func TestSandboxDeleteAndUnshareCheckWorkflowReferencesCaseInsensitively(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "alpha", Key: "ALPHA", Name: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{
		ID: "team-box", Name: "Team Box", ProjectID: "alpha", Shared: true, Driver: domain.SandboxDriverNative,
	}); err != nil {
		t.Fatal(err)
	}
	// Simulate a workflow whose stored sandboxProfileId differs in casing from the
	// sandbox row id (possible under MySQL utf8mb4_unicode_ci).
	payload := `{"id":"alpha-case-wf","name":"Case Workflow","projectId":"alpha","shared":true,"version":1,"revision":1,"status":"published","sandboxProfileId":"TEAM-BOX","nodes":[],"edges":[]}`
	if err := s.DB.Table("workflows").Create(map[string]any{
		"id": "alpha-case-wf", "name": "Case Workflow", "version": 1, "revision": 1, "status": "published", "payload": payload,
	}).Error; err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	// Unsharing the sandbox must be blocked even when the shared workflow differs in casing.
	requestJSON[map[string]string](t, h, http.MethodPut, "/api/sandboxes", domain.SandboxProfile{
		ID: "team-box", Name: "Team Box", ProjectID: "alpha", Shared: false, Driver: domain.SandboxDriverNative,
	}, http.StatusConflict)

	// Clear the shared flag directly so deletion reaches the workflow reference check.
	if err := s.DB.Table("workflows").Where("id = ?", "alpha-case-wf").
		Update("payload", `{"id":"alpha-case-wf","name":"Case Workflow","projectId":"alpha","shared":false,"version":1,"revision":1,"status":"published","sandboxProfileId":"TEAM-BOX","nodes":[],"edges":[]}`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{
		ID: "team-box", Name: "Team Box", ProjectID: "alpha", Shared: false, Driver: domain.SandboxDriverNative,
	}); err != nil {
		t.Fatal(err)
	}
	requestJSON[map[string]string](t, h, http.MethodDelete, "/api/sandboxes?id=team-box", nil, http.StatusConflict)
	if _, ok := s.Sandbox("team-box"); !ok {
		t.Fatal("referenced sandbox was deleted despite case-differing workflow reference")
	}

	// Built-in generic-docker cannot be deleted regardless of casing.
	requestJSON[map[string]string](t, h, http.MethodDelete, "/api/sandboxes?id=GENERIC-DOCKER", nil, http.StatusConflict)
}
