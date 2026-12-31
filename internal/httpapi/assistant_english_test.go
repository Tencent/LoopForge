package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"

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

func TestEnglishAPIErrorKeepsUsefulRecoveryInstructions(t *testing.T) {
	const unknown = "上游操作返回了未识别的问题"
	tests := []struct {
		status  int
		message string
		want    string
	}{
		{http.StatusBadRequest, unknown, "Check the form"},
		{http.StatusUnauthorized, unknown, "Sign in"},
		{http.StatusForbidden, unknown, "do not have permission"},
		{http.StatusNotFound, unknown, "could not be found"},
		{http.StatusConflict, unknown, "Refresh and try again"},
		{http.StatusTooManyRequests, unknown, "Too many requests"},
		{http.StatusBadGateway, unknown, "service is unavailable"},
		{http.StatusInternalServerError, unknown, "contact your administrator"},
		{http.StatusBadRequest, "请先在个人配置中配置 DeepSeek API Key 后再使用 deepseek-flash 模型", "Configure your DeepSeek API Key in personal settings"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			router := gin.New()
			router.Use(requestLanguage())
			router.GET("/api/error", func(c *gin.Context) {
				c.Header("Content-Length", "500")
				c.JSON(tt.status, gin.H{"error": tt.message, "code": "test_code"})
			})
			req := httptest.NewRequest(http.MethodGet, "/api/error", nil)
			req.Header.Set("Accept-Language", "en-US")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			var result map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != tt.status || recorder.Header().Get("Content-Length") == "500" ||
				result["code"] != "test_code" || !strings.Contains(result["error"], tt.want) || locale.ContainsHan(result["error"]) {
				t.Fatalf("HTTP %d with headers %v and payload %v", recorder.Code, recorder.Header(), result)
			}
		})
	}
}

func TestLocaleLeavesUserDataAndNonJSONBodiesIntact(t *testing.T) {
	const userText = "保留这段正文"
	router := gin.New()
	router.Use(requestLanguage())
	router.GET("/api/document", func(c *gin.Context) { c.String(http.StatusConflict, userText) })
	router.GET("/api/document-metadata", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"error": userText}) })
	for _, path := range []string{"/api/document", "/api/document-metadata"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Language", "en-US")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if !strings.Contains(recorder.Body.String(), userText) {
			t.Fatalf("changed original data at %s: %s", path, recorder.Body)
		}
	}
}

func TestEnglishAssistantFailurePreservesDiagnostics(t *testing.T) {
	const known = "当前没有进行中的回复"
	const unknown = "模型服务返回未识别的错误"
	tests := []struct {
		code, message, suggestion, wantMessage, wantSuggestion string
	}{
		{"EXECUTION_TIMEOUT", unknown, known, "The assistant timed out.", "There is no reply in progress."},
		{"CLI_EXIT_NONZERO", "CLI 异常退出，未完成本轮回复", unknown, "The CLI exited before completing the reply.", "Download the diagnostics"},
		{"UNRECOGNIZED", unknown, "Retry later.", "See the diagnostic report for details.", "Retry later."},
		{"DELIVERY_FAILED", "Delivery failed.", "", "Delivery failed.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			input := domain.AssistantFailure{Code: tt.code, Phase: "execution", StatusCode: 503, Message: tt.message, Suggestion: tt.suggestion}
			got := localizeAssistantFailure(locale.English, input)
			if got.Code != input.Code || got.Phase != input.Phase || got.StatusCode != input.StatusCode ||
				!strings.Contains(got.Message, tt.wantMessage) || !strings.Contains(got.Suggestion, tt.wantSuggestion) ||
				locale.ContainsHan(got.Message+got.Suggestion) {
				t.Fatalf("English failure lost diagnostic fields or recovery guidance: %+v", got)
			}
			if original := localizeAssistantFailure(locale.Chinese, input); original != input {
				t.Fatalf("Chinese response changed: %+v", original)
			}
		})
	}
}

func TestEnglishAssistantCLIFailureDistinguishesRecoveryPaths(t *testing.T) {
	missing := []struct {
		failure assistantCLIMissingError
		want    string
	}{
		{assistantCLIMissingError{engine: runtime.AgentCLIOpenCode, binary: "opencode"}, "Install it to use it in this conversation."},
		{assistantCLIMissingError{engine: runtime.AgentCLIZCode, binary: "zcode"}, "in any Docker workspace image"},
		{assistantCLIMissingError{engine: "local-cli", binary: "local-cli"}, "Ask an administrator to install it."},
	}
	for _, tc := range missing {
		if message := tc.failure.english(); !strings.Contains(message, tc.want) || locale.ContainsHan(message) {
			t.Errorf("%s: %q", tc.failure.engine, message)
		}
	}
	auth := []struct {
		status      int
		runnerLogin bool
		want        string
	}{
		{http.StatusForbidden, true, "credentials on the execution machine"},
		{http.StatusForbidden, false, "project and model permissions"},
		{http.StatusUnauthorized, false, "Check the key and Base URL"},
		{0, false, "Base URL in personal settings"},
	}
	for _, tc := range auth {
		failure := assistantCredentialError{engine: assistantEngineClaude, status: tc.status, runnerLogin: tc.runnerLogin}
		if message := failure.english(); !strings.Contains(message, tc.want) || locale.ContainsHan(message) {
			t.Errorf("HTTP %d, runner login %v: %q", tc.status, tc.runnerLogin, message)
		}
	}
}

func TestEnglishTitleKeepsModelTitleWithinEnglishLimit(t *testing.T) {
	const expected = "Report pending support tickets"
	title, err := decodeAssistantTitleSummary(`{"title":"Report pending support tickets"}`, locale.English)
	if err != nil || title != expected {
		t.Fatalf("title=%q, error=%v", title, err)
	}
}
