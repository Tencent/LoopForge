package httpapi

import (
	"agentflow/internal/domain"
	"encoding/json"
	"net/http"
	"testing"
)

func TestMemoryHTTP(t *testing.T) {
	s, client, owner, other := platformSettingsFixture(t)
	user, _ := s.UserByLoginName("member")
	if err := s.PutProject(domain.Project{ID: "secret", Name: "secret", OwnerID: user.ID}); err != nil {
		t.Fatal(err)
	}
	const root = "/api/assistant/memories"
	const origin = "http://localhost"
	const manual = `{"kind":"preference","content":"private","confirmed":true}`
	call := func(cookie *http.Cookie, method, path, body string, code int) []byte {
		t.Helper()
		w := client.call(cookie, method, root+path, origin, body)
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("cache control missing %v", w.Header())
		}
		return w.Body.Bytes()
	}
	if w := client.call(owner, "POST", root, "https://other.invalid", manual); w.Code != 403 {
		t.Fatal("cross-origin save", w.Code)
	}
	call(owner, "POST", "", `{"kind":"decision","content":"secret"}`, 400)
	call(owner, "POST", "", `{"kind":"decision","content":"secret","source":"assistant","confirmed":true}`, 400)
	var saved domain.AssistantMemory
	if err := json.Unmarshal(call(other, "POST", "", manual, 200), &saved); err != nil || saved.ID == "" {
		t.Fatal("create", err)
	}
	var lib domain.MemoryLibrary
	if err := json.Unmarshal(call(owner, "GET", "", "", 200), &lib); err != nil || len(lib.Items) != 0 {
		t.Fatal("private record for another user", err)
	}
	call(owner, "GET", "?projectId=secret", "", 403)
	call(other, "POST", "", `{"kind":"convention","projectId":"secret","confirmed":true,"content":"project"}`, 200)
	call(owner, "DELETE", "/"+saved.ID+"?revision=1", "", 409)
	update := `{"kind":"decision","content":"updated","confirmed":true,"revision":1}`
	call(other, "PUT", "/"+saved.ID, update, 200)
	call(other, "PUT", "/"+saved.ID, update, 409)
	call(other, "DELETE", "/"+saved.ID+"?revision=2", "", 200)
	call(other, "DELETE", "/"+saved.ID+"?revision=2", "", 409)
}
