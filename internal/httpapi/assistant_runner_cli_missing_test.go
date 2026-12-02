package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// A platform-mode conversation pinned to a runner that does not have the
// session's CLI must say so instead of the generic "see diagnostics" failure.
func TestAssistantRunnerWithoutConversationCLIReportsSetupFailure(t *testing.T) {
	h, user, target, _ := workspaceStartupFixture(t, "")
	const chatID = "runner-missing-cli"
	conversation := domain.AssistantSession{ID: chatID, ProjectID: "workbench", ExecutionTarget: &target}
	if err := h.repo.PutAssistantSession(user.ID, conversation); err != nil {
		t.Fatal(err)
	}
	starts := 0
	fakeRunnerConnection(t, h.runnerControls, target.RunnerID, func(envelope domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
		var req runtime.ConversationProcessRequest
		if err := json.Unmarshal(envelope.Conversation, &req); err != nil {
			return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: err.Error()}
		}
		if req.Operation == "start" {
			starts++
			// Same response internal/runner returns when the CLI is absent.
			return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "执行机器未安装 CLI opencode", Code: domain.WorkspaceErrorConversationProcess}
		}
		payload, _ := json.Marshal(runtime.ConversationProcessResult{ID: req.ID, Root: req.SourceRoot})
		return domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: payload}
	})
	body, _ := json.Marshal(assistantRequest{
		ProjectID: conversation.ProjectID, SessionID: chatID,
		Messages: []assistantMessage{{Role: "user", Content: "请查询当前项目的需求"}},
	})
	c, response := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
	h.startGeneration(c)
	if response.Code != http.StatusAccepted {
		t.Fatalf("start generation: %d %s", response.Code, response.Body.String())
	}
	g := waitGeneration(t, h, user.ID, chatID, func(g domain.AssistantGeneration) bool {
		return g.Status != "" && g.Status != "running"
	}, 30*time.Second)
	if g.Status != "failed" || g.Failure == nil {
		t.Fatalf("generation = %+v, want a failure", g)
	}
	if g.Failure.Code != "EXECUTION_MACHINE_CLI_MISSING" || g.Failure.Phase != "setup" ||
		!strings.Contains(g.Failure.Message, "执行机器未安装") || !strings.Contains(g.Failure.Suggestion, "执行机器上安装") {
		t.Fatalf("failure = %+v, want the missing-CLI setup failure", g.Failure)
	}
	if strings.Contains(g.Failure.Message, "服务器") {
		t.Fatalf("runner failure must not point at the platform server: %q", g.Failure.Message)
	}
	if starts == 0 {
		t.Fatal("runner was not asked to start the conversation CLI")
	}
}
