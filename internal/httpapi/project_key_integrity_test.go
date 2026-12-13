package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

// Two projects sharing a key render identical requirement references
// (<KEY>-<number>), and a blank key renders "-12", so neither can be told
// apart in lists, search or approvals. The web client already picks unique
// keys; the API has to reject duplicates and blank keys from other callers.
func TestProjectKeyRejectsDuplicatesAndBlanks(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-key-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	admin := domain.User{LoginName: "pk-admin", PlatformRole: domain.PlatformRoleAdmin}
	if err := s.PutUser(admin); err != nil {
		t.Fatal(err)
	}
	admin, _ = s.UserByLoginName("pk-admin")
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	created := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-dup-a", "key": "dup", "name": "A",
	}, 200)
	if created.Key != "DUP" {
		t.Fatalf("saved key = %q, want DUP", created.Key)
	}

	conflict := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-dup-b", "key": " DUP ", "name": "B",
	}, 409)
	if !strings.Contains(conflict["error"], "DUP") || !strings.Contains(conflict["error"], "A") {
		t.Fatalf("duplicate key error does not name key and project: %v", conflict)
	}

	blank := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-blank", "key": "   ", "name": "Blank",
	}, 200)
	if blank.Key != "KEY-BLANK" {
		t.Fatalf("blank key saved as %q, want the project id", blank.Key)
	}

	// An unrelated edit keeps its own key even though the stored payload
	// predates this check (legacy duplicates stay editable).
	renamed := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPut, "/api/projects", map[string]any{
		"id": "key-dup-a", "key": "dup", "name": "A renamed",
	}, 200)
	if renamed.Key != "DUP" {
		t.Fatalf("unchanged key = %q after rename, want DUP", renamed.Key)
	}

	// Moving onto another project's key is refused.
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPut, "/api/projects", map[string]any{
		"id": "key-blank", "key": "DUP", "name": "Blank",
	}, 409)

	// A deleted project keeps its id, and keeps its key too: restoring it
	// must not bring back a key someone else now uses.
	requestJSONAuthed[map[string]any](t, h, admin, http.MethodDelete, "/api/projects/key-dup-a", nil, 200)
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects", map[string]any{
		"id": "key-reused", "key": "DUP", "name": "Reused",
	}, 409)
}

// Concurrent callers that all pass the uniqueness read must not all write:
// the check-then-write window is serialized, so exactly one create wins and
// the rest see the conflict.
func TestConcurrentProjectKeyCreatesSerialize(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-key-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	admin := domain.User{LoginName: "pk-race-admin", PlatformRole: domain.PlatformRoleAdmin}
	if err := s.PutUser(admin); err != nil {
		t.Fatal(err)
	}
	admin, _ = s.UserByLoginName("pk-race-admin")
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: admin.ID, LoginName: admin.LoginName, AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}

	const callers = 8
	statuses := make(chan int, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{
				"id": fmt.Sprintf("race-%d", i), "key": "RACE", "name": fmt.Sprintf("Race %d", i),
			})
			req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://"+req.Host)
			req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			statuses <- rec.Code
		}(i)
	}
	wg.Wait()
	close(statuses)
	created, conflicted, other := 0, 0, 0
	for code := range statuses {
		switch code {
		case http.StatusOK:
			created++
		case http.StatusConflict:
			conflicted++
		default:
			other++
		}
	}
	if created != 1 || conflicted != callers-1 || other != 0 {
		t.Fatalf("concurrent creates: created=%d conflict=%d other=%d, want 1/%d/0", created, conflicted, other, callers-1)
	}
}
