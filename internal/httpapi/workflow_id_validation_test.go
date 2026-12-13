package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// A LOOP id is a segment of /api/workflows/:id. Saving or cloning a new LOOP
// with an id the router cannot address back used to succeed, leaving a LOOP
// that could never be opened, published or deleted again.
func TestNewWorkflowIDMustBeAddressable(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "wfid", Key: "WFID", Name: "WFID"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{ID: "wfid-native", Name: "native", ProjectID: "wfid", Driver: "native"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	loop := func(id string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: id, Name: "LOOP " + id, ProjectID: "wfid", Status: "draft", SandboxProfileID: "wfid-native",
			Nodes: []domain.WorkflowNode{{ID: "s", Name: "s", Type: "script", Script: "echo ok"}},
		}
	}
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", loop("wfid-source"), http.StatusOK)

	bad := map[string]string{
		"empty":    "",
		"slash":    "team/login-check",
		"space":    "login check",
		"percent":  "a%2Fb",
		"question": "a?b",
		"hash":     "a#b",
		"tooLong":  strings.Repeat("x", domain.MaxResourceIDLength+1),
	}
	for name, id := range bad {
		t.Run("put/"+name, func(t *testing.T) {
			got := requestJSON[map[string]string](t, h, http.MethodPut, "/api/workflows", loop(id), http.StatusBadRequest)
			if !strings.HasPrefix(got["error"], "LOOP 标识") {
				t.Fatalf("error = %q", got["error"])
			}
			if id != "" {
				if _, saved := s.Workflow(id); saved {
					t.Fatalf("LOOP %q was saved", id)
				}
			}
		})
		t.Run("clone/"+name, func(t *testing.T) {
			got := requestJSON[map[string]string](t, h, http.MethodPost, "/api/workflows/wfid-source/clone", map[string]string{"id": id, "name": "copy"}, http.StatusBadRequest)
			if got["error"] == "" {
				t.Fatalf("clone %q accepted", id)
			}
			if id != "" {
				if _, saved := s.Workflow(id); saved {
					t.Fatalf("clone %q was saved", id)
				}
			}
		})
	}

	// Valid ids still round-trip through every :id route the UI uses.
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", loop("登录检查-v2"), http.StatusOK)
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, "/api/workflows/wfid-source/clone", map[string]string{"id": "wfid-copy", "name": "copy"}, http.StatusCreated)
	for _, id := range []string{"登录检查-v2", "wfid-copy"} {
		path := "/api/workflows/" + url.PathEscape(id)
		requestJSON[domain.WorkflowDefinition](t, h, http.MethodGet, path, nil, http.StatusOK)
		requestJSON[domain.WorkflowDefinition](t, h, http.MethodPost, path+"/publish", map[string]any{}, http.StatusOK)
	}
}

// Ids saved before the check existed stay editable: only new LOOPs are validated.
func TestExistingWorkflowWithLegacyIDStaysEditable(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "wfid", Key: "WFID", Name: "WFID"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{ID: "wfid-native", Name: "native", ProjectID: "wfid", Driver: "native"}); err != nil {
		t.Fatal(err)
	}
	legacy := domain.WorkflowDefinition{
		ID: "legacy loop", Name: "Legacy", ProjectID: "wfid", Status: "draft", SandboxProfileID: "wfid-native",
		Nodes: []domain.WorkflowNode{{ID: "s", Name: "s", Type: "script", Script: "echo ok"}},
	}
	if err := s.PutWorkflow(legacy); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.Workflow(legacy.ID)
	stored.Name = "Legacy renamed"
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	saved := requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", stored, http.StatusOK)
	if saved.Name != "Legacy renamed" {
		t.Fatalf("legacy LOOP not updated: %+v", saved)
	}
}

// API and MCP clients that work in English need to know which part of the id
// was rejected, not the generic "request could not be accepted" fallback.
func TestNewWorkflowIDErrorsAreTranslated(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutProject(domain.Project{ID: "wfid", Key: "WFID", Name: "WFID"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{ID: "wfid-native", Name: "native", ProjectID: "wfid", Driver: "native"}); err != nil {
		t.Fatal(err)
	}
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	loop := func(id string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: id, Name: "LOOP " + id, ProjectID: "wfid", Status: "draft", SandboxProfileID: "wfid-native",
			Nodes: []domain.WorkflowNode{{ID: "s", Name: "s", Type: "script", Script: "echo ok"}},
		}
	}
	requestJSON[domain.WorkflowDefinition](t, h, http.MethodPut, "/api/workflows", loop("wfid-source"), http.StatusOK)
	english := func(method, path string, body any) string {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Language", "en-US")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var got map[string]string
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return got["error"]
	}
	for id, want := range map[string]string{
		"":                 "LOOP ID is required.",
		"team/login-check": `LOOP ID cannot contain spaces or / \ ? # % characters.`,
		strings.Repeat("x", domain.MaxResourceIDLength+1): "LOOP ID cannot exceed 64 characters.",
	} {
		if got := english(http.MethodPut, "/api/workflows", loop(id)); got != want {
			t.Fatalf("PUT id %q: %q, want %q", id, got, want)
		}
		if id == "" {
			continue // clone reports a missing id with its own required-field message
		}
		if got := english(http.MethodPost, "/api/workflows/wfid-source/clone", map[string]string{"id": id, "name": "copy"}); got != want {
			t.Fatalf("clone id %q: %q, want %q", id, got, want)
		}
	}
}
