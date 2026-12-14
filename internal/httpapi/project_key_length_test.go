package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// A project key wider than projects.project_key (varchar(64)) used to reach
// MySQL and answer "Error 1406 ... Data too long for column 'project_key'".
// The write path now rejects it with a localized message and stores nothing.
func TestProjectKeyLengthRejectedBeforeStorage(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	longKey := strings.Repeat("K", domain.MaxProjectKeyLength+1)
	rejected := requestJSON[map[string]string](t, h, http.MethodPost, "/api/projects", domain.Project{
		ID: "key-too-long", Key: longKey, Name: "长代号",
	}, http.StatusBadRequest)
	if !strings.Contains(rejected["error"], "项目 Key 不能超过 64 个字符") {
		t.Fatalf("unexpected error: %q", rejected["error"])
	}
	if _, exists := s.Project("key-too-long"); exists {
		t.Fatal("an oversized project key must not be stored")
	}

	// The longest storable key still saves, and the update path enforces the
	// same bound.
	boundary := strings.Repeat("K", domain.MaxProjectKeyLength)
	created := requestJSON[domain.Project](t, h, http.MethodPost, "/api/projects", domain.Project{
		ID: "key-boundary", Key: boundary, Name: "边界代号",
	}, http.StatusOK)
	if created.Key != boundary {
		t.Fatalf("boundary key stored as %q", created.Key)
	}
	updated := requestJSON[map[string]string](t, h, http.MethodPut, "/api/projects", domain.Project{
		ID: created.ID, Key: longKey, Name: created.Name,
	}, http.StatusBadRequest)
	if !strings.Contains(updated["error"], "项目 Key 不能超过 64 个字符") {
		t.Fatalf("unexpected update error: %q", updated["error"])
	}
	stored, ok := s.Project(created.ID)
	if !ok || stored.Key != boundary {
		t.Fatalf("a rejected update must keep the stored key, got %q", stored.Key)
	}

	// English clients get the translated message, not the MySQL error.
	raw, _ := json.Marshal(domain.Project{ID: "key-english", Key: longKey, Name: "English"})
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("english request: status %d, body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Project key must be 64 characters or fewer.") {
		t.Fatalf("english message missing: %s", rec.Body.String())
	}
}
