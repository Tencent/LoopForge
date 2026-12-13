package httpapi

import (
	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// A name made only of spaces rendered as a blank project card, and a name over
// 255 characters leaked the raw MySQL 1406 error. Both are rejected up front;
// surrounding spaces are trimmed instead of stored.
func TestProjectNameIsTrimmedAndBounded(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "project-name-test-secret")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutUser(domain.User{LoginName: "pn-admin", PlatformRole: domain.PlatformRoleAdmin}); err != nil {
		t.Fatal(err)
	}
	admin, _ := s.UserByLoginName("pn-admin")
	h := New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")

	// Plain whitespace, a non-breaking space and invisible format characters
	// all render as a blank card, so each is rejected.
	for i, blankName := range []string{"   ", "\t\n", "\u00a0", "\u200b", "\ufeff\u200b\u3000"} {
		blank := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects",
			map[string]any{"id": fmt.Sprintf("pn-blank-%d", i), "name": blankName}, 400)
		if blank["error"] == "" {
			t.Fatalf("blank name %q was accepted: %v", blankName, blank)
		}
	}
	// Readable text that merely contains an invisible character is preserved.
	if kept := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-zwsp", "name": "版本\u200b说明"}, 200); kept.Name != "版本\u200b说明" {
		t.Fatalf("inner zero-width space was stripped: %q", kept.Name)
	}
	long := requestJSONAuthed[map[string]string](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-long", "name": strings.Repeat("项", 256)}, 400)
	if !strings.Contains(long["error"], "255") || strings.Contains(long["error"], "1406") {
		t.Fatalf("long name error = %q, want a localized length error", long["error"])
	}
	// The limit counts characters, the way varchar(255) does: a 255-rune
	// Chinese name fits, and the English UI gets the same actionable message
	// instead of the generic "request could not be accepted" fallback.
	fits := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-255", "name": strings.Repeat("项", 255)}, 200)
	if utf8.RuneCountInString(fits.Name) != 255 {
		t.Fatalf("255-rune name was altered: %d runes", utf8.RuneCountInString(fits.Name))
	}
	longEN := requestJSONAuthedLang[map[string]string](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-long-en", "name": strings.Repeat("项", 256)}, 400)
	if !strings.Contains(longEN["error"], "255") || strings.Contains(longEN["error"], "request could not be accepted") {
		t.Fatalf("english long name error = %q, want the length guidance", longEN["error"])
	}
	created := requestJSONAuthed[domain.Project](t, h, admin, http.MethodPost, "/api/projects",
		map[string]any{"id": "pn-trim", "name": "  支付网关  "}, 200)
	if created.Name != "支付网关" {
		t.Fatalf("stored name = %q, want it trimmed", created.Name)
	}
	requestJSONAuthed[map[string]string](t, h, admin, http.MethodPut, "/api/projects",
		map[string]any{"id": "pn-trim", "name": " \t "}, 400)
	if latest, ok := s.Project("pn-trim"); !ok || latest.Name != "支付网关" {
		t.Fatalf("rejected update changed the project: %+v", latest)
	}
}

// requestJSONAuthedLang mirrors requestJSONAuthed but asks for English so the
// localized error path (including the English rewrite middleware) is covered.
func requestJSONAuthedLang[T any](t *testing.T, h http.Handler, user domain.User, method, path string, body any, wantStatus int) T {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{ID: user.ID, LoginName: user.LoginName, AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
	req.Header.Set("Origin", "http://"+req.Host)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status %d, body %s", method, path, rec.Code, rec.Body.String())
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
