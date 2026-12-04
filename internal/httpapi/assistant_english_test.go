package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func TestEnglishAssistantPromptModesAndScheduledTurn(t *testing.T) {
	for _, mode := range []string{AssistantApprovalConfirm, AssistantApprovalAssisted, AssistantApprovalAuto} {
		req := assistantRequest{ProjectID: "example", ApprovalMode: mode, language: locale.English}
		for _, workspace := range []bool{false, true} {
			req.workspaceMode = workspace
			system := assistantSystemPromptForRequest(req, mode)
			turn := assistantEnglishTurnContext(req, []byte("{}"))
			if locale.ContainsHan(system) || locale.ContainsHan(turn) {
				t.Fatalf("English prompt contains Chinese for mode=%s workspace=%v", mode, workspace)
			}
			if !strings.Contains(system, "English") || !strings.Contains(turn, "English") {
				t.Fatal("the output language must be explicit")
			}
		}
	}
	task := assistantTask{Name: "English audit", ProjectID: "example", Prompt: "Report the ticket count."}
	if prompt := scheduledAssistantPrompt(task, assistantExecMode{AutoWrite: true}, locale.English); locale.ContainsHan(prompt) || !strings.Contains(prompt, task.Prompt) {
		t.Fatalf("scheduled prompt did not preserve English instructions: %s", prompt)
	}
}

func TestEnglishDispatchInputPreservesIssueData(t *testing.T) {
	issue := domain.Issue{ID: "issue-1", Title: "Improve account setup", Description: "Keep the provider label 保存 as entered."}
	input, _ := issueRunInput(issue, "The target is two steps.", locale.English)
	if !strings.Contains(input, issue.Description) || !issue.HasIdentityBlock(input) || !strings.Contains(input, "Platform work item: issue-1") {
		t.Fatalf("lost the issue data or localized identity: %q", input)
	}
	if locale.ContainsHan(strings.ReplaceAll(input, issue.Description, "")) {
		t.Fatalf("platform-owned run input contains Chinese: %q", input)
	}
}

func TestEnglishAPIErrorPreservesCodeAndPayload(t *testing.T) {
	r := gin.New()
	r.Use(requestLanguage())
	r.GET("/api/error", func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "项目不存在", "code": "project_missing", "label": "示例项目"})
	})
	req := httptest.NewRequest(http.MethodGet, "/api/error", nil)
	req.Header.Set("Accept-Language", "en-US")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || w.Header().Get("Content-Language") != "en" {
		t.Fatalf("status=%d, language=%s", w.Code, w.Header().Get("Content-Language"))
	}
	body := w.Body.String()
	if strings.Contains(body, "项目不存在") || !strings.Contains(body, "project_missing") || !strings.Contains(body, "示例项目") {
		t.Fatalf("translation did not preserve the response contract: %s", body)
	}
}

func TestEnglishTitleKeepsModelTitleWithinEnglishLimit(t *testing.T) {
	const expected = "Report pending support tickets"
	title, err := decodeAssistantTitleSummary(`{"title":"Report pending support tickets"}`, locale.English)
	if err != nil || title != expected {
		t.Fatalf("title=%q, error=%v", title, err)
	}
}
