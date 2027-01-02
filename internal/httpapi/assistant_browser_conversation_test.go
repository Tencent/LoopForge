package httpapi

import (
	"errors"
	"strings"
	"testing"

	"agentflow/internal/locale"
)

// The browser runs on the machine that holds the workspace: the task run of a
// task conversation, or the temporary workspace of an ordinary conversation.
func TestMainBotBrowserUsesConversationWorkspace(t *testing.T) {
	chat := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "p", UserID: 1, ChatSessionID: "chat", ChatOwnerID: 1}
	if runID, err := mainBotBrowserRun(chat); runID != "" || !errors.Is(err, errMainBotBrowserNoWorkspace) {
		t.Fatalf("conversation without a workspace: run=%q err=%v", runID, err)
	}
	chat.workspaceRunID = "conv-workspace"
	if runID, err := mainBotBrowserRun(chat); err != nil || runID != "conv-workspace" {
		t.Fatalf("conversation workspace must host the browser: run=%q err=%v", runID, err)
	}
	task := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "p", UserID: 1, RunID: "task-run", workspaceRunID: "stale-conversation"}
	if runID, err := mainBotBrowserRun(task); err != nil || runID != "task-run" {
		t.Fatalf("task conversation must keep its task run: run=%q err=%v", runID, err)
	}
	peer := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "p", UserID: 1, ChatSessionID: "chat", ChatOwnerID: 2, workspaceRunID: "conv-workspace"}
	if runID, err := mainBotBrowserRun(peer); err != nil || runID != "conv-workspace" {
		t.Fatalf("project participant lost the shared browser: run=%q err=%v", runID, err)
	}
}

// An ordinary conversation that has not opened a workspace yet must learn what
// to do, not be told the tool does not exist.
func TestMainBotBrowserWithoutWorkspacePointsToWorkspaceOpen(t *testing.T) {
	h, owner := workbenchFixture(t)
	gateway := &agentToolGateway{deps: h.deps}
	s := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "workbench", UserID: owner.ID, User: owner, ChatSessionID: "chat-no-workspace", ChatOwnerID: owner.ID}
	for _, tc := range []struct {
		lang locale.Language
		want string
	}{
		{locale.English, "This conversation has no workspace"},
		{locale.Chinese, "本对话还没有工作区"},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			result, err := gateway.callMainBotBrowser(locale.WithContext(t.Context(), tc.lang), s, mainBotBrowserPrefix+"snapshot", nil)
			if err != nil {
				t.Fatalf("missing workspace must be a readable tool result, got %v", err)
			}
			content, _ := result["content"].([]map[string]any)
			if result["isError"] != true || len(content) == 0 {
				t.Fatalf("result = %+v", result)
			}
			text, _ := content[0]["text"].(string)
			if !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "workbench_workspace_open") || !strings.Contains(text, "workbench_browser_navigate") {
				t.Fatalf("browser without a workspace must give localized recovery steps: %q", text)
			}
		})
	}
}
