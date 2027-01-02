package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

func TestAssistantEffortReachesNativeCLIAndPersists(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", assistantChatDefaultModel)
	h, user := workbenchFixture(t)
	_, calls := nativeCLIRecorder(t)
	// calls counts conversation turns; keep model discovery off the fake CLI.
	stubCLIModelDiscovery(t)
	messages := []assistantMessage{{Role: "user", Content: "回答一个简单问题"}}
	for _, effort := range []string{"max", "high", ""} {
		body, _ := json.Marshal(assistantRequest{SessionID: "effort-native", Model: assistantChatDefaultModel, Effort: effort, Messages: messages})
		c, rec := workbenchContext(user, "POST", "/api/assistant/chat", bytes.NewBuffer(body))
		h.chat(c)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		got := calls()
		if got[len(got)-1].flag("--effort") != effort {
			t.Fatalf("effort missing from native CLI: %#v", got[len(got)-1].args)
		}
		saved, ok := h.repo.AssistantSession(user.ID, "effort-native")
		if !ok || saved.Effort != effort {
			t.Fatalf("effort was not saved: %+v", saved)
		}
		messages = append(saved.Messages, assistantMessage{Role: "user", Content: "继续"})
	}
	if got := calls(); got[1].flag("--resume") == "" {
		t.Fatal("effort change lost conversation continuation")
	}
	// An unsupported effort must fail before any native invocation or persistence.
	body, _ := json.Marshal(assistantRequest{ProjectID: "workbench", SessionID: "effort-invalid", Model: "hy4-preview-ioa", Effort: "max", Messages: []assistantMessage{{Role: "user", Content: "你好"}}})
	c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
	h.startGeneration(c)
	if rec.Code != 400 || len(calls()) != 3 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if _, ok := h.repo.AssistantSession(user.ID, "effort-invalid"); ok {
		t.Fatal("invalid effort created a conversation")
	}
}

func TestAssistantMiniMaxM4Efforts(t *testing.T) {
	// TokenHub advertises all five levels for MiniMax M4; the picker and the
	// generation validation both read this fallback when no catalog entry exists.
	for _, model := range []string{"minimax-m4", "MiniMax-M4"} {
		if got := assistantModelEffortsIn(model, nil); strings.Join(got, ",") != "low,medium,high,xhigh,max" {
			t.Fatalf("efforts for %s = %v", model, got)
		}
	}
}

func TestAssistantEffortSessionPutPreservesAbsentValue(t *testing.T) {
	h, user := workbenchFixture(t)
	if err := h.repo.PutAssistantSession(user.ID, domain.AssistantSession{ID: "effort-put", Model: assistantChatDefaultModel, Effort: "max"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ body, effort string }{{`{"title":"renamed"}`, "max"}, {`{"effort":""}`, ""}} {
		c, rec := workbenchContext(user, "PUT", "/api/assistant/sessions/effort-put", bytes.NewBufferString(tc.body))
		c.Params = gin.Params{{Key: "id", Value: "effort-put"}}
		h.session(c)
		saved, ok := h.repo.AssistantSession(user.ID, "effort-put")
		if rec.Code != 200 || !ok || saved.Effort != tc.effort {
			t.Fatal(rec.Code, saved.Effort, rec.Body.String())
		}
	}
}

func TestAssistantEffortSessionRenameAfterCatalogChange(t *testing.T) {
	const sessionID = "effort-historical"
	const model = "deepseek-v4.1-flash"
	t.Setenv("AGENTFLOW_ASSISTANT_MODELS", model)
	h, user := workbenchFixture(t)
	nativeCLIRecorder(t)
	stubCLIModelDiscovery(t)
	if err := h.repo.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: sessionID, Title: "original", Executor: "codebuddy", Model: model, Effort: "low",
	}); err != nil {
		t.Fatal(err)
	}
	defaultOnly := []string{}
	models := []domain.CLIModel{{ID: model, ReasoningEfforts: &defaultOnly}}
	user, err := h.repo.UpdateUserCredentials(user.ID, repo.UserCredentialUpdate{CodeBuddyModels: &models})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		body   string
		status int
		title  string
	}{
		{"title only", `{"title":"renamed"}`, http.StatusOK, "renamed"},
		{"unchanged settings", `{"title":"new title","executor":"codebuddy","model":"deepseek-v4.1-flash","effort":"low"}`, http.StatusOK, "new title"},
		{"effort change", `{"effort":"high"}`, http.StatusBadRequest, "new title"},
		{"model change", `{"model":"hy4-preview-ioa"}`, http.StatusBadRequest, "new title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := workbenchContext(user, http.MethodPut, "/api/assistant/sessions/"+sessionID, bytes.NewBufferString(tc.body))
			c.Params = gin.Params{{Key: "id", Value: sessionID}}
			h.session(c)
			saved, ok := h.repo.AssistantSession(user.ID, sessionID)
			if rec.Code != tc.status || !ok || saved.Title != tc.title || saved.Model != model || saved.Effort != "low" {
				t.Fatalf("status %d, session %s %s/%s, body %s", rec.Code, saved.Title, saved.Model, saved.Effort, rec.Body)
			}
		})
	}

	body, _ := json.Marshal(assistantRequest{
		SessionID: sessionID, Model: model, Effort: "low",
		Messages: []assistantMessage{{Role: "user", Content: "继续"}},
	})
	c, rec := workbenchContext(user, http.MethodPost, "/api/assistant/generations", bytes.NewBuffer(body))
	h.startGeneration(c)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "仅支持默认思考强度") {
		t.Fatalf("generation with historical effort returned %d: %s", rec.Code, rec.Body)
	}
}

func TestAssistantReviewCommandHasNoToolsOrPersistentSession(t *testing.T) {
	command, err := prepareAssistantCommand(assistantCommandOpts{Bin: "codebuddy", Config: "/tmp/empty-review-mcp.json", Prompt: "review data", Model: assistantChatDefaultModel, Effort: "high", ReviewOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	call := nativeCLICall{args: command.Argv}
	if call.flag("--tools") != "" || call.flag("--max-turns") != "1" || call.flag("--effort") != "high" {
		t.Fatal(command.Argv)
	}
	for _, flag := range []string{"--tools", "--no-session-persistence", "--strict-mcp-config"} {
		if !strings.Contains(strings.Join(command.Argv, "\n"), flag) {
			t.Fatal("review isolation flag missing", flag)
		}
	}
	for _, binding := range command.CredentialBindings {
		if string(binding) != "codebuddy" {
			t.Fatal("reviewer inherited non-model credential", binding)
		}
	}
}
