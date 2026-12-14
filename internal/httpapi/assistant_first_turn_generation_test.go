package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// The first turn of a brand-new project conversation must claim the turn
// generation: native external writes (git push, gh pr create) in the default
// approval mode wait for the speaker's approval card, and the card needs the
// generation. Before the claim reached first turns, such a write was denied
// with 缺少审批上下文或调用标识 and the speaker never saw a card.
func TestFirstProjectTurnNativeApprovalWaitsForSpeaker(t *testing.T) {
	h, actor := workbenchFixture(t)
	const sessionID = "first-turn-approval"
	var verdict nativeToolApprovalResult
	var pendingCards []domain.AssistantNativeApproval
	h.generate = func(ctx context.Context, _ string, _ domain.User) (string, error) {
		agentToolSessions.mu.Lock()
		var session *AgentToolSession
		for _, candidate := range agentToolSessions.sessions {
			if candidate.ctx == ctx {
				session = candidate
				break
			}
		}
		agentToolSessions.mu.Unlock()
		if session == nil {
			t.Fatal("turn has no gateway bound to its execution context")
		}
		if session.ChatSessionID != sessionID || session.ChatOwnerID != actor.ID {
			t.Fatalf("turn gateway is not bound to the conversation: chat=%s owner=%d", session.ChatSessionID, session.ChatOwnerID)
		}
		if err := session.rotateMode(domain.AssistantModeWorkspace); err != nil {
			t.Fatalf("rotate to workspace mode: %v", err)
		}
		gateway := &agentToolGateway{deps: h.deps}
		raw, err := json.Marshal(map[string]any{
			"id": "push", "name": "Bash", "input": map[string]any{"command": "git push -u origin fix"},
		})
		if err != nil {
			t.Fatal(err)
		}
		verdict = gateway.approveNativeTool(ctx, session, raw)
		pendingCards = h.repo.PendingNativeApprovals(actor.ID, sessionID)
		return "已推送", nil
	}
	c, w := workbenchContext(actor, "POST", "/api/assistant/chat",
		bytes.NewBufferString(`{"sessionId":"`+sessionID+`","projectId":"workbench","messages":[{"role":"user","content":"帮我推送分支并开 PR"}]}`))
	h.chat(c)
	if w.Code != 200 {
		t.Fatalf("first turn chat: status=%d body=%s", w.Code, w.Body.String())
	}
	if verdict.Allow || !verdict.Pending || verdict.Reason != "" {
		t.Fatalf("first-turn external write did not wait for the speaker's card: %+v", verdict)
	}
	if len(pendingCards) != 1 || pendingCards[0].Summary != "git push" {
		t.Fatalf("speaker has no approval card to decide: %+v", pendingCards)
	}
	// The turn completes with its reply, and the approval the speaker never
	// decided is released with the generation instead of leaking.
	stored, ok := h.repo.AssistantSession(actor.ID, sessionID)
	if !ok || len(stored.Messages) != 2 || stored.Messages[1].Role != "assistant" {
		t.Fatalf("first turn reply was not stored: ok=%v messages=%d", ok, len(stored.Messages))
	}
	if items := h.repo.PendingNativeApprovals(actor.ID, sessionID); len(items) != 0 {
		t.Fatalf("undecided approval outlived the turn: %+v", items)
	}
}

// A brand-new conversation outside any project stays private: nothing claims
// a generation for it, matching every later turn of that conversation.
func TestFirstPersonalTurnStaysPrivate(t *testing.T) {
	h, actor := workbenchFixture(t)
	h.generate = func(context.Context, string, domain.User) (string, error) {
		return "done", nil
	}
	c, w := workbenchContext(actor, "POST", "/api/assistant/chat",
		bytes.NewBufferString(`{"sessionId":"first-personal","messages":[{"role":"user","content":"你好"}]}`))
	h.chat(c)
	if w.Code != 200 {
		t.Fatalf("first personal turn: status=%d body=%s", w.Code, w.Body.String())
	}
	if job, ok := h.readGeneration(actor.ID, "first-personal"); ok {
		t.Fatalf("personal conversation claimed a generation: %+v", job)
	}
	stored, ok := h.repo.AssistantSession(actor.ID, "first-personal")
	if !ok || len(stored.Messages) != 2 {
		t.Fatalf("personal reply was not stored: ok=%v messages=%d", ok, len(stored.Messages))
	}
}

// The second turn of the same project conversation keeps working: the reply
// is saved through the claimed generation like before.
func TestSecondProjectTurnSavesThroughGeneration(t *testing.T) {
	h, actor := workbenchFixture(t)
	const sessionID = "second-turn-approval"
	turns := 0
	h.generate = func(context.Context, string, domain.User) (string, error) {
		turns++
		return "第 " + strings.Repeat("好", 1) + " 轮", nil
	}
	body := `{"sessionId":"` + sessionID + `","projectId":"workbench","messages":[{"role":"user","content":"第一问"}]}`
	c, w := workbenchContext(actor, "POST", "/api/assistant/chat", bytes.NewBufferString(body))
	h.chat(c)
	if w.Code != 200 {
		t.Fatalf("first turn: status=%d body=%s", w.Code, w.Body.String())
	}
	first, ok := h.repo.AssistantSession(actor.ID, sessionID)
	if !ok || len(first.Messages) != 2 {
		t.Fatalf("first reply missing: ok=%v messages=%d", ok, len(first.Messages))
	}
	raw, err := json.Marshal(first.Messages)
	if err != nil {
		t.Fatal(err)
	}
	second := `{"sessionId":"` + sessionID + `","projectId":"workbench","messages":` + string(raw) + `,"lastMessage":{"role":"user","content":"第二问"}}`
	_ = second
	// Continue with the stored transcript plus the next user message.
	messages := append(first.Messages, domain.AssistantMessage{Role: "user", Content: "第二问"})
	payload, err := json.Marshal(map[string]any{"sessionId": sessionID, "projectId": "workbench", "messages": messages})
	if err != nil {
		t.Fatal(err)
	}
	c, w = workbenchContext(actor, "POST", "/api/assistant/chat", bytes.NewBuffer(payload))
	h.chat(c)
	if w.Code != 200 {
		t.Fatalf("second turn: status=%d body=%s", w.Code, w.Body.String())
	}
	stored, ok := h.repo.AssistantSession(actor.ID, sessionID)
	if !ok || len(stored.Messages) != 4 {
		t.Fatalf("second reply missing: ok=%v messages=%d", ok, len(stored.Messages))
	}
	if turns != 2 {
		t.Fatalf("generation ran %d times", turns)
	}
}
