package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"agentflow/internal/domain"
)

func TestPrivateTranscriptRejectsStaleWritesAndKeepsNewMessages(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const path = "/api/assistant/sessions/concurrent-tabs"
	create := cvBRequest(t, f, http.MethodPut, path, map[string]any{
		"messages": []assistantMessage{{Role: "user", Content: "整理本周验收安排"}},
	}, true)
	if create.Code != http.StatusOK {
		t.Fatalf("create session: %d %s", create.Code, create.Body.String())
	}
	read := func() domain.AssistantSession {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodGet, path+"?view=transcript", nil, true)
		var session domain.AssistantSession
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &session) != nil {
			t.Fatalf("read session: %d %s", rec.Code, rec.Body.String())
		}
		return session
	}
	a, b := read(), read()
	b.Messages = append(b.Messages, assistantMessage{Role: "user", Content: "另一个标签页补充：周三上午十点"})
	if res := cvBRequest(t, f, http.MethodPut, path, b, true); res.Code != http.StatusOK {
		t.Fatalf("second tab: %d %s", res.Code, res.Body.String())
	}
	a.Messages = append(a.Messages, assistantMessage{Role: "user", Content: "第一个标签页补充：准备会议室"})
	if res := cvBRequest(t, f, http.MethodPut, path, a, true); res.Code != http.StatusConflict {
		t.Errorf("stale write returned %d, want 409", res.Code)
	}
	if res := cvBRequest(t, f, http.MethodPut, path, map[string]any{"messages": a.Messages}, true); res.Code != http.StatusConflict {
		t.Errorf("unversioned replacement returned %d, want 409", res.Code)
	}
	// A legacy metadata-only update and an append to the exact current
	// history both remain valid without a timestamp.
	if res := cvBRequest(t, f, http.MethodPut, path, map[string]any{"title": "本周验收"}, true); res.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", res.Code, res.Body.String())
	}
	latest := read()
	if len(latest.Messages) != 2 || latest.Messages[1].Content != b.Messages[1].Content || latest.Title != "本周验收" {
		t.Fatalf("stored session after stale writes: title=%q messages=%+v", latest.Title, latest.Messages)
	}
	messages := append(latest.Messages, a.Messages[1])
	if res := cvBRequest(t, f, http.MethodPut, path, map[string]any{"messages": messages}, true); res.Code != http.StatusOK {
		t.Fatalf("append: %d %s", res.Code, res.Body.String())
	}
	if got := read(); len(got.Messages) != 3 || got.Messages[2].Content != a.Messages[1].Content {
		t.Fatalf("stored session after append: %+v", got.Messages)
	}
}
