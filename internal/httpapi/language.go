package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func requestLanguage() gin.HandlerFunc {
	return func(c *gin.Context) {
		lang := locale.Request(c.Request)
		c.Request = c.Request.WithContext(locale.WithContext(c.Request.Context(), lang))
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Content-Language", lang.Text("zh-CN", "en"))
			for _, header := range []string{"Accept-Language", "Cookie", "X-LoopForge-Language"} {
				c.Writer.Header().Add("Vary", header)
			}
			if lang == locale.English {
				c.Writer = englishErrorWriter{ResponseWriter: c.Writer}
			}
		}
		c.Next()
	}
}

// Keep JSON error codes and extra fields intact. The middleware never inspects
// successful responses, streamed events, files, or proxy response bodies.
type englishErrorWriter struct{ gin.ResponseWriter }

func (w englishErrorWriter) Write(p []byte) (int, error) {
	status := w.Status()
	if status < 400 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		return w.ResponseWriter.Write(p)
	}
	var body map[string]json.RawMessage
	var message string
	if json.Unmarshal(p, &body) != nil || json.Unmarshal(body["error"], &message) != nil || !locale.ContainsHan(message) {
		return w.ResponseWriter.Write(p)
	}
	body["error"], _ = json.Marshal(englishErrorMessage(message, status))
	out, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	w.Header().Del("Content-Length")
	_, err = w.ResponseWriter.Write(out)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

var missingCredentialMessage = regexp.MustCompile(`^请先在个人配置中配置 (.+?) API Key 后再使用 .+ 模型$`)

// The LOOP scope errors carry the LOOP and playbook names as user data, so no
// dictionary key can match them; translate them by shape instead, keeping the
// names as written. Only the built-in 默认流程 playbook name is translated.
var loopNotInProjectMessage = regexp.MustCompile(`^LOOP「(.+?)」不属于当前项目且未共享$`)
var playbookLoopNotInProjectMessage = regexp.MustCompile(`^流程「(.+?)」里的 LOOP「(.+?)」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP$`)

func englishPlaybookName(name string) string {
	if name == "默认流程" {
		if text, ok := locale.EnglishMessage(name); ok {
			return text
		}
	}
	return name
}

func englishErrorMessage(message string, status int) string {
	if message != "" && !locale.ContainsHan(message) {
		return message
	}
	if match := missingCredentialMessage.FindStringSubmatch(message); match != nil {
		return "Configure your " + match[1] + " API Key in personal settings to use this model."
	}
	if match := playbookLoopNotInProjectMessage.FindStringSubmatch(message); match != nil {
		return "LOOP \"" + match[2] + "\" in the flow \"" + englishPlaybookName(match[1]) + "\" isn't in this project and isn't shared. Adjust the flow in project settings, or choose a LOOP for the requirement"
	}
	if match := loopNotInProjectMessage.FindStringSubmatch(message); match != nil {
		return "LOOP \"" + match[1] + "\" isn't in this project and isn't shared"
	}
	if translated, ok := locale.EnglishMessage(message); ok {
		return translated
	}
	// Errors formatted from a dictionary template (for example a run id inside
	// the workspace-binding refusal) carry runtime values, so the exact lookup
	// cannot match them; rewrite them through the same template instead.
	if translated, ok := locale.EnglishMessageTemplate(message); ok {
		return translated
	}
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "The request could not be accepted. Check the form and try again."
	case http.StatusUnauthorized:
		return "Sign in to continue."
	case http.StatusForbidden:
		return "You do not have permission to perform this action."
	case http.StatusNotFound:
		return "The requested item could not be found."
	case http.StatusConflict:
		return "The item or its dependencies have changed. Refresh and try again."
	case http.StatusTooManyRequests:
		return "Too many requests. Try again in a moment."
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return "The required service is unavailable. Try again in a moment."
	default:
		return "The operation could not be completed. Try again or contact your administrator."
	}
}

func localizeAssistantFailure(lang locale.Language, failure domain.AssistantFailure) domain.AssistantFailure {
	if lang != locale.English {
		return failure
	}
	if locale.ContainsHan(failure.Message) {
		if text, ok := locale.EnglishMessage(failure.Message); ok {
			failure.Message = text
		} else if text := assistantFailureEnglishMessages[failure.Code]; text != "" {
			failure.Message = text
		} else {
			failure.Message = "The assistant could not complete this reply. See the diagnostic report for details."
		}
	}
	if locale.ContainsHan(failure.Suggestion) {
		if text, ok := locale.EnglishMessage(failure.Suggestion); ok {
			failure.Suggestion = text
		} else {
			failure.Suggestion = "Check any operations already completed before retrying. Download the diagnostics if the problem persists."
		}
	}
	return failure
}

var assistantFailureEnglishMessages = map[string]string{
	"CLI_EXIT_NONZERO":                 "The CLI exited before completing this reply.",
	"CLI_NOT_INSTALLED":                "The selected CLI is not installed on the execution machine.",
	"EXECUTION_TIMEOUT":                "The assistant timed out.",
	"EXECUTION_CANCELLED":              "The assistant was stopped.",
	"EXECUTION_LIMIT":                  "The assistant reached its execution limit before completing this reply.",
	"AUTHENTICATION_FAILED":            "The provider rejected the configured credentials.",
	"PERMISSION_DENIED":                "The provider denied permission for this operation.",
	"QUOTA_EXCEEDED":                   "The provider quota or balance was exceeded.",
	"CONTEXT_LIMIT_EXCEEDED":           "The conversation is too long for the selected model.",
	"SHARED_SESSION_BUSY":              "Another request is running in this shared conversation.",
	"CONVERSATION_STATE_ERROR":         "The assistant could not load the native conversation state.",
	"WORKSPACE_BOUND_ELSEWHERE":        "The workspace is still bound to another platform instance.",
	"WORKSPACE_REBOUND":                "The workspace was reassigned. Resend your last message.",
	"EXECUTION_MACHINE_UNAVAILABLE":    "The execution machine for this conversation is unavailable.",
	"EXECUTION_MACHINE_ACCESS_REVOKED": "The execution machine is no longer available to this account.",
}
