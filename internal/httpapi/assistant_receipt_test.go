package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

const (
	receiptDraft = `{"drafts":[{"tool":"issues_save"}]}`
	receiptSaved = `{"drafts":[{"tool":"issues_save","saved":true,"savedResult":{"id":"created"}}]}`
)

func putReceiptSession(t *testing.T, h *assistantHandlers, user domain.User, id string, body any, want int) domain.AssistantSession {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := callSession(h, user, "PUT", id, data)
	if code != want || (want == 409 && !strings.Contains(raw, `"code":"session_version_conflict"`)) {
		t.Fatalf("PUT %s: got %d %s, want %d", id, code, raw, want)
	}
	var session domain.AssistantSession
	if code == 200 {
		if err := json.Unmarshal([]byte(raw), &session); err != nil {
			t.Fatal(err)
		}
	}
	return session
}

func TestLegacyAssistantReceiptRequiresOriginalHistory(t *testing.T) {
	h, u := workbenchFixture(t)
	const id = "legacy-receipt"
	put := func(question, answer string, want int) domain.AssistantSession {
		t.Helper()
		return putReceiptSession(t, h, u, id, map[string]any{"messages": []assistantMessage{
			{Role: "user", Content: question}, {Role: "assistant", Content: answer},
		}}, want)
	}
	// Ordinary legacy writes (including an equal-length edit) are still legal.
	initial := put("original", receiptDraft, 200)
	put("edited", receiptDraft, 200)
	put("original", receiptSaved, 409)
	put("edited", strings.Replace(receiptSaved, "issues_save", "projects_save", 1), 409)
	if s, _ := h.repo.AssistantSession(u.ID, id); len(s.Messages) != 2 || s.Messages[0].Content != "edited" || s.Messages[1].Content != receiptDraft {
		t.Fatalf("old receipt replaced a concurrent edit: %+v", s.Messages)
	}
	put("edited", receiptSaved, 200)
	put("edited", strings.Replace(receiptSaved, "created", "different", 1), 409)
	// A previously saved receipt in unchanged history is not a new receipt.
	put("later edit", receiptSaved, 200)
	bound := putReceiptSession(t, h, u, id, map[string]any{"projectId": "workbench", "updatedAt": initial.UpdatedAt}, 200)
	if bound.ProjectID != "workbench" || len(bound.Messages) != 2 || bound.Messages[0].Content != "later edit" || bound.Messages[1].Content != receiptSaved {
		t.Fatalf("metadata-only bind replaced the transcript: %+v", bound.Messages)
	}
}

func TestDeletedAssistantSessionRejectsOldWrites(t *testing.T) {
	h, u := workbenchFixture(t)
	for _, kind := range []string{"binding", "legacy-receipt"} {
		t.Run(kind, func(t *testing.T) {
			id := "deleted-" + kind
			stored := putReceiptSession(t, h, u, id, map[string]any{"messages": []assistantMessage{
				{Role: "assistant", Content: receiptDraft},
			}}, 200)
			if err := h.repo.DeleteAssistantSession(u.ID, id); err != nil {
				t.Fatal(err)
			}
			body := map[string]any{"projectId": "workbench", "updatedAt": stored.UpdatedAt}
			if kind == "legacy-receipt" {
				stored.Messages[0].Content = receiptSaved
				body = map[string]any{"messages": stored.Messages}
			}
			putReceiptSession(t, h, u, id, body, 409)
			if _, ok := h.repo.AssistantSession(u.ID, id); ok {
				t.Fatal("old write recreated a deleted session")
			}
		})
	}
}

func TestAssistantReceiptContinuationVersion(t *testing.T) {
	stubCLIModelDiscovery(t)
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", assistantChatDefaultModel)
	h, u := workbenchFixture(t)
	h.generate = func(context.Context, string, domain.User) (string, error) {
		return `{"message":"done","drafts":[]}`, nil
	}
	for _, change := range []string{"deleted", "appended", "renamed", "summarized"} {
		t.Run(change, func(t *testing.T) {
			id := "continuation-" + change
			s := putReceiptSession(t, h, u, id, map[string]any{"messages": []assistantMessage{
				{Role: "user", Content: "original"}, {Role: "assistant", Content: receiptDraft},
			}}, 200)
			s.Messages[1].Content = receiptSaved
			s = putReceiptSession(t, h, u, id, s, 200)
			expected := s.UpdatedAt
			var err error
			want := 409
			switch change {
			case "deleted":
				err = h.repo.DeleteAssistantSession(u.ID, id)
			case "appended":
				// Even a request with a valid prefix must not resume a newer turn.
				s.Messages = append(s.Messages, assistantMessage{Role: "user", Content: "other client"})
				s = putReceiptSession(t, h, u, id, s, 200)
			case "renamed":
				err = h.repo.SetAssistantSessionTitle(u.ID, id, "", "new title")
				want = 202
			case "summarized":
				err = h.repo.SetAssistantSessionGeneratedTitle(u.ID, id, "new title")
				want = 202
			}
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(map[string]any{
				"sessionId": id, "expectedSessionUpdatedAt": expected,
				"messages": append(s.Messages, assistantMessage{Role: "user", Content: "continue"}),
			})
			if err != nil {
				t.Fatal(err)
			}
			c, rec := workbenchContext(u, "POST", "/api/assistant/generations", bytes.NewBuffer(data))
			h.startGeneration(c)
			if rec.Code == 202 {
				waitForCompletedGeneration(t, h, u.ID, id)
			}
			if rec.Code != want {
				t.Fatalf("continuation: got %d %s, want %d", rec.Code, rec.Body, want)
			}
			after, ok := h.repo.AssistantSession(u.ID, id)
			if change == "deleted" && ok || change == "appended" && (!ok || len(after.Messages) != 3 || after.Messages[2].Content != "other client") {
				t.Fatalf("stale continuation changed the session: %+v", after.Messages)
			}
			if want == 202 && (after.Title != "new title" || len(after.Messages) != 4) {
				t.Fatalf("title-only update blocked or lost: title=%q, messages=%d", after.Title, len(after.Messages))
			}
		})
	}
}
