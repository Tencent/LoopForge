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
			c.Header("Content-Language", lang.Text("zh-CN", "en", "vi"))
			for _, header := range []string{"Accept-Language", "Cookie", "X-LoopForge-Language"} {
				c.Writer.Header().Add("Vary", header)
			}
			switch lang {
			case locale.English:
				c.Writer = englishErrorWriter{ResponseWriter: c.Writer}
			case locale.Vietnamese:
				c.Writer = vietnameseErrorWriter{ResponseWriter: c.Writer}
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

// Only a recognized platform error is localized. Unknown Chinese text may be
// a provider diagnostic or user-supplied value and must remain unchanged.
type vietnameseErrorWriter struct{ gin.ResponseWriter }

func (w vietnameseErrorWriter) Write(p []byte) (int, error) {
	status := w.Status()
	if status < 400 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		return w.ResponseWriter.Write(p)
	}
	var body map[string]json.RawMessage
	var message string
	if json.Unmarshal(p, &body) != nil || json.Unmarshal(body["error"], &message) != nil {
		return w.ResponseWriter.Write(p)
	}
	localized := locale.Vietnamese.Message(message)
	if match := missingVietnameseCredentialMessage.FindStringSubmatch(message); match != nil {
		localized = "Hãy cấu hình API Key " + match[1] + " trong cài đặt cá nhân trước khi dùng mô hình " + match[2] + "."
	}
	if localized == message {
		return w.ResponseWriter.Write(p)
	}
	body["error"], _ = json.Marshal(localized)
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

var missingVietnameseCredentialMessage = regexp.MustCompile(`^请先在个人配置中配置 (.+?) API Key 后再使用 (.+?) 模型$`)
var missingCredentialMessage = regexp.MustCompile(`^请先在个人配置中配置 (.+?) API Key 后再使用 .+ 模型$`)

func englishErrorMessage(message string, status int) string {
	if message != "" && !locale.ContainsHan(message) {
		return message
	}
	if match := missingCredentialMessage.FindStringSubmatch(message); match != nil {
		return "Configure your " + match[1] + " API Key in personal settings to use this model."
	}
	if translated, ok := locale.EnglishMessage(message); ok {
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
	if lang == locale.Vietnamese {
		failure.Message = lang.Message(failure.Message)
		failure.Suggestion = lang.Message(failure.Suggestion)
		return failure
	}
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
