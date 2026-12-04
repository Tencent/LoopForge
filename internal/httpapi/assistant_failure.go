package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

var errAssistantMissingResult = errors.New("CLI did not return a non-empty answer in type=result")
var errAssistantExecutionUnavailable = errors.New("conversation execution machine unavailable")
var errAssistantRunnerAccessRevoked = errors.New("当前无法使用会话绑定的执行机器，请新建对话或联系机器绑定人恢复共享")

func assistantCLIMaxTurns(text string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	return strings.HasPrefix(text, "max turns (") && strings.HasSuffix(text, ") exceeded")
}

// Some CLI failures are emitted as assistant text instead of type=result.
// Keep their terminal cause even when the process itself exits successfully.
func assistantCLIStreamFailure(line string) error {
	var event struct {
		Type    string          `json:"type"`
		Error   json.RawMessage `json:"error"`
		Message struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(line), &event) != nil {
		return nil
	}
	if event.Type == "assistant" {
		for _, block := range event.Message.Content {
			if assistantCLIMaxTurns(block.Text) {
				return runtime.ErrMaxTurns
			}
		}
	}
	if event.Type == "error" {
		var message string
		if json.Unmarshal(event.Error, &message) != nil {
			var detail struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(event.Error, &detail)
			message = detail.Message
		}
		if assistantCLIMaxTurns(message) {
			return runtime.ErrMaxTurns
		}
		if strings.TrimSpace(message) != "" {
			return errors.New(message)
		}
	}
	return nil
}

// Summaries use fixed wording; sanitized provider details are available in the
// diagnostic report instead of interpolating arbitrary stderr into the UI.
func assistantGenerationFailure(ctx context.Context, err error) (int, string) {
	failure := classifyAssistantFailure(ctx, err)
	status := http.StatusBadGateway
	switch failure.Code {
	case "EXECUTION_MACHINE_ACCESS_REVOKED":
		status = http.StatusForbidden
	case "SHARED_SESSION_BUSY":
		status = http.StatusConflict
	case "CONVERSATION_STATE_ERROR":
		status = http.StatusInternalServerError
	case "EXECUTION_MACHINE_UNAVAILABLE", "WORKSPACE_BOUND_ELSEWHERE", "WORKSPACE_REBOUND":
		status = http.StatusServiceUnavailable
	case "EXECUTION_CANCELLED", "EXECUTION_TIMEOUT":
		status = http.StatusGatewayTimeout
	}
	return status, failure.Message
}

func classifyAssistantFailure(ctx context.Context, err error) domain.AssistantFailure {
	f := domain.AssistantFailure{Code: "GENERATION_FAILED", Phase: "execution", Message: "AI 助手生成失败，具体原因见诊断信息", Suggestion: "下载诊断信息交给管理员排查；重试前请检查已执行的操作。"}
	if err == nil {
		return f
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		f.Code, f.Message = "EXECUTION_TIMEOUT", "生成已取消或超时，请重试"
		return f
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		f.Code, f.Message = "EXECUTION_CANCELLED", "生成已取消或超时，请重试"
		return f
	}
	if errors.Is(err, runtime.ErrMaxTurns) || assistantCLIMaxTurns(err.Error()) {
		f.Code, f.Message = "EXECUTION_LIMIT", "AI 助手已达到执行轮数上限，未能完成回答，请重试"
		return f
	}
	if errors.Is(err, errAssistantNativeBusy) {
		f.Code, f.Phase, f.Message, f.Suggestion = "SHARED_SESSION_BUSY", "setup", errAssistantNativeBusy.Error(), "等待正在执行的请求结束后再发送消息。"
		return f
	}
	var stateErr *runtime.ConversationStateError
	if errors.As(err, &stateErr) {
		f.Code, f.Phase, f.Message, f.Suggestion = "CONVERSATION_STATE_ERROR", "setup", stateErr.Error(), "请联系管理员检查提示中的会话路径。"
		return f
	}
	if errors.Is(err, errAssistantRunnerAccessRevoked) {
		f.Code, f.Phase, f.Message, f.Suggestion = "EXECUTION_MACHINE_ACCESS_REVOKED", "setup", errAssistantRunnerAccessRevoked.Error(), ""
		return f
	}
	if errors.Is(err, errAssistantExecutionUnavailable) {
		f.Code, f.Phase, f.Message, f.Suggestion = "EXECUTION_MACHINE_UNAVAILABLE", "setup", "会话绑定的执行机器暂不可用，请等待原机器恢复后重试", "会话已固定在原执行机器上，请确认该 Runner 在线后再重试。"
		return f
	}
	if errors.Is(err, engine.ErrConversationWorkspaceBound) {
		f.Code, f.Phase, f.Message, f.Suggestion = "WORKSPACE_BOUND_ELSEWHERE", "setup", "工作区仍绑定在其他 LoopForge 实例，请等待该实例恢复后重试", "请确认持有该工作区的实例仍在线；实例已下线时重试会由当前实例接管。"
		return f
	}
	if errors.Is(err, engine.ErrConversationWorkspaceLost) {
		f.Code, f.Phase, f.Message, f.Suggestion = "WORKSPACE_REBOUND", "setup", engine.ErrConversationWorkspaceLost.Error(), "请重新发送上一条消息。"
		return f
	}
	var missing assistantCLIMissingError
	if errors.As(err, &missing) {
		f.Code, f.Phase, f.Message = "CLI_NOT_INSTALLED", "setup", locale.FromContext(ctx).Text(missing.Error(), missing.english())
		if runtime.OnDemandInstallable(missing.engine) {
			f.Suggestion = locale.FromContext(ctx).Text("可在对话中安装此执行器，安装后重新发送。", "Install this executor from the conversation, then resend your message.")
		}
		return f
	}
	// The process error usually carries the CLI's stderr tail. Classify the
	// error itself first so unrelated stderr words (an earlier retry warning,
	// sandbox notices) cannot outrank the real cause; stderr is the fallback.
	f, _ = classifyAssistantFailureParts(f, err)
	var credential assistantCredentialError
	if lang := locale.FromContext(ctx); lang == locale.English && errors.As(err, &credential) && (f.Code == "AUTHENTICATION_FAILED" || f.Code == "PERMISSION_DENIED") {
		f.Message = credential.english()
		f.Suggestion = "Check the CLI's authentication settings and provider access."
	}
	var compacted assistantContextCompactedError
	if f.Code == "CONTEXT_LIMIT_EXCEEDED" && errors.As(err, &compacted) {
		f.Suggestion = "系统已尝试压缩早期历史但仍超出上限，请缩短本轮输入、切换上下文更大的模型，或开启新对话。"
	}
	return f
}

// assistantFailureGeneric reports codes that only say "the CLI failed" and
// leave room for a more specific cause from stderr or structured events.
func assistantFailureGeneric(code string) bool {
	return code == "GENERATION_FAILED" || code == "CLI_EXIT_NONZERO" || code == "MISSING_RESULT"
}

// classifyAssistantFailureParts classifies the error text before its stderr
// tail first; specific reports whether that part alone named the cause.
func classifyAssistantFailureParts(f domain.AssistantFailure, err error) (domain.AssistantFailure, bool) {
	head, tail, _ := strings.Cut(err.Error(), "; stderr=")
	c := classifyAssistantFailureText(f, err, head)
	if !assistantFailureGeneric(c.Code) || tail == "" {
		return c, !assistantFailureGeneric(c.Code)
	}
	if t := classifyAssistantFailureText(f, err, tail); !assistantFailureGeneric(t.Code) {
		return t, false
	}
	return c, false
}

// assistantQuotaWording names an exhausted balance or quota in the
// provider's own words.
var assistantQuotaWording = []string{"insufficient_quota", "insufficient quota", "配额不足", "quota exceeded", "credit balance", "insufficient balance", "insufficient credits", "insufficient account balance", "insufficient_balance", "billing", "额度不足", "余额不足"}

func assistantQuotaExceeded(f domain.AssistantFailure) domain.AssistantFailure {
	f.Code, f.Phase, f.Message, f.Suggestion = "QUOTA_EXCEEDED", "provider", "模型服务额度不足，无法继续生成", "请检查模型服务的余额或额度。"
	return f
}

// Short Chinese wordings such as 服务不可用 or 连接超时 also appear in platform
// and tool errors, so they only name a model-service failure right after the
// provider's HTTP status (`502 服务暂时不可用`, `504 连接超时`).
var (
	assistantProviderUpstreamStatusRe = regexp.MustCompile(`(?:^|[\s=])5[0-9]{2}\s+(?:服务暂时不可用|服务不可用|服务繁忙)`)
	assistantProviderNetworkStatusRe  = regexp.MustCompile(`(?:^|[\s=])[45][0-9]{2}\s+(?:连接超时|连接失败)`)
)

// CodeBuddy reports an unknown model as `400 model [id] service info not found`
// and OpenAI-compatible providers as `The model `x` does not exist ...`, so the
// pattern accepts a bracketed, quoted or bare ID plus the provider's wording.
var assistantModelMissingRe = regexp.MustCompile("(?i)\\bmodel\\s*[`'\"]?(?:\\[[^\\]]+\\]|[^\\s`'\"]*)[`'\"]?\\s*(?:does not exist|not found|is not available|service info not found)")

func classifyAssistantFailureText(f domain.AssistantFailure, err error, text string) domain.AssistantFailure {
	var credential assistantCredentialError
	if errors.As(err, &credential) {
		f.Code, f.Phase, f.Message = "AUTHENTICATION_FAILED", "provider", credential.Error()
		f.StatusCode = credential.status
		f.Suggestion = "请检查所用 CLI 的 API Key 和 Base URL。"
		if credential.status == http.StatusForbidden {
			f.Code = "PERMISSION_DENIED"
			f.Suggestion = "请向模型服务管理员确认该账号的项目和模型授权。"
		}
		return f
	}
	status := assistantHTTPStatus(text)
	var credentialFailure assistantCredentialError
	codeBuddyCredential := errors.As(err, &credentialFailure) && credentialFailure.engine == assistantEngineCodeBuddy
	message := strings.ToLower(text)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(message, p) {
				return true
			}
		}
		return false
	}
	switch {
	case status == http.StatusPaymentRequired:
		f.Code, f.Phase, f.Message, f.Suggestion = "QUOTA_EXCEEDED", "provider", "模型服务要求付款（HTTP 402）", "请检查模型服务账户的余额和计费状态。"
		if has("insufficient balance", "insufficient_balance", "余额不足") {
			f.Message = "模型服务账户余额不足（HTTP 402）"
		}
	case has("本机登录态"):
		f.Code, f.Phase, f.Message, f.Suggestion = "RUNNER_LOGIN_REQUIRED", "setup", "执行机器上的 CLI 本机登录态不可用，请检查执行机器上的 CLI 登录", "请在运行 Runner 的系统账户下检查 CLI 登录，或切换到个人凭证。"
	case has("执行机器需升级至"):
		f.Code, f.Phase, f.Message, f.Suggestion = "EXECUTION_MACHINE_UPDATE_REQUIRED", "setup", "执行机器版本过低，请升级 Runner 后重试", "请升级执行机器上的 Runner 后重试。"
	case has("执行机器未安装 cli"):
		// Reported by the runner (internal/runner, internal/runtime) when the
		// session's CLI is not on that machine; installing it on the platform
		// server would not help, so this is not CLI_NOT_INSTALLED.
		f.Code, f.Phase, f.Message, f.Suggestion = "EXECUTION_MACHINE_CLI_MISSING", "setup", "执行机器未安装当前对话所选的 CLI", "请在执行机器上安装该 CLI 并重启 Runner，或切换到这台机器已安装的执行器，或改用其他执行机器。"
	case has(assistantQuotaWording...):
		// Quota wording outranks the status it arrives with: OpenAI reports
		// an exhausted quota as HTTP 429 insufficient_quota.
		f = assistantQuotaExceeded(f)
	case has("rate limit", "rate_limit", "too many requests", "http 429", "status 429", "status code 429", "status=429", "请求过于频繁", "请求太频繁", "频率超限", "触发限流"):
		f.Code, f.Phase, f.Message, f.Suggestion = "RATE_LIMITED", "provider", "模型服务请求过于频繁（429）", "请稍后再试，或检查模型服务的限流配置。"
	case status == http.StatusForbidden:
		f.Code, f.Phase, f.Message, f.Suggestion = "PERMISSION_DENIED", "provider", "模型服务拒绝访问（HTTP 403）", "请检查 API Key 的权限及模型访问范围。"
		if codeBuddyCredential {
			f.Message = credentialFailure.Error()
		}
	case errors.Is(err, errAssistantCredentialRejected), status == http.StatusUnauthorized, has("unauthorized", "invalid api key", "invalid_api_key", "invalid token", "api key expired", "invalid credential", "authentication_error"):
		f.Code, f.Phase, f.Message, f.Suggestion = "AUTHENTICATION_FAILED", "provider", "模型服务凭据无效或已过期，请检查个人配置后重试", "请检查所用 CLI 的 API Key 和 Base URL。"
		if err == errAssistantCredentialRejected || codeBuddyCredential {
			f.Message = err.Error()
		}
	case has("payment required"):
		f = assistantQuotaExceeded(f)
	case has("forbidden"):
		f.Code, f.Phase, f.Message, f.Suggestion = "PERMISSION_DENIED", "provider", "模型服务拒绝访问", "请检查 API Key 的权限及模型访问范围。"
	case has("context_length", "context window", "context_window_exceeded", "maximum context", "prompt is too long", "prompt exceeds max length", "too many tokens"):
		f.Code, f.Phase, f.Message, f.Suggestion = "CONTEXT_LIMIT_EXCEEDED", "provider", "对话内容超过模型的上下文上限", "请缩短输入、开启新对话，或使用上下文更大的模型。"
	case has("model_not_found", "model not found", "unknown model", "model does not exist") || assistantModelMissingRe.MatchString(text):
		f.Code, f.Phase, f.Message, f.Suggestion = "MODEL_UNAVAILABLE", "provider", "所选模型不存在或当前账号无权使用", "请检查模型名称和访问权限，或切换模型。"
	case has("upstream unavailable", "service unavailable", "bad gateway", "gateway timeout", "http 502", "http 503", "http 504", "status 502", "status 503", "status 504", "status code 502", "status code 503", "status code 504", "overloaded", "servers are currently busy", "at capacity", "capacity exceeded", "服务器繁忙", "网关超时", "网关错误") || assistantProviderUpstreamStatusRe.MatchString(text):
		f.Code, f.Phase, f.Message, f.Suggestion = "UPSTREAM_UNAVAILABLE", "provider", "模型服务暂时不可用", "请稍后再试，或切换模型服务。"
	case has("connection refused", "connection reset", "connection closed", "network interrupted", "network error", "network_error", "no such host", "dial tcp", "tls handshake", "tls: ", "i/o timeout", "broken pipe", "stream disconnected", "econnreset", "econnrefused", "etimedout", "enotfound", "eai_again", "getaddrinfo", "unexpected eof", "连接被拒绝") || assistantProviderNetworkStatusRe.MatchString(text):
		f.Code, f.Phase, f.Message, f.Suggestion = "NETWORK_ERROR", "connection", "CLI 与模型服务连接失败或连接中断", "请检查模型服务地址、网络与代理配置。"
	default:
		var exit *exec.ExitError
		var path *os.PathError
		switch {
		case errors.As(err, &path), errors.Is(err, exec.ErrNotFound):
			f.Code, f.Phase, f.Message, f.Suggestion = "CLI_START_FAILED", "setup", "CLI 启动或初始化失败", "请管理员检查 CLI 的安装、目录与文件权限。"
		case errors.Is(err, errAssistantMissingResult):
			f.Code, f.Phase, f.Message = "MISSING_RESULT", "protocol", "AI 助手生成中断，未返回完整回答，请重试"
		case errors.As(err, &exit), has("exit status"):
			f.Code, f.Message = "CLI_EXIT_NONZERO", "CLI 异常退出，未完成本轮回复"
		}
	}
	if f.Phase == "provider" && status >= 400 && status <= 599 {
		f.StatusCode = status
	}
	return f
}

// assistantGenerationFailedMessage is the generic generation failure. A CLI
// that was missing is reported separately, and a finished install replaces
// both that report and this generic text.
const assistantGenerationFailedMessage = "AI 助手生成失败，请稍后重试"

// assistantProviderStatusRe matches the HTTP status CodeBuddy puts in front of
// a failed model request, e.g. `400 model [x] service info not found` or
// `502 连接被拒绝 … (connect ECONNREFUSED …)` when the network or proxy is down.
var assistantProviderStatusRe = regexp.MustCompile(`^[45][0-9]{2}\s`)

// A status prefix alone does not tell a failed request from an answer that
// explains one ("502 Bad Gateway 通常表示…", "429 次请求里…"). Beyond the
// 400/403 rejections, a provider failure names the failing socket call
// (`connect ECONNREFUSED 127.0.0.1:9`) or its first line is a status line: an
// HTTP reason phrase or a provider's own failure wording (`rate limit
// exceeded`, `overloaded`, `连接被拒绝`, `请求过于频繁`) that ends the line or
// is followed by a separator (`429 rate limit exceeded, please retry later`,
// `503 Service Unavailable: upstream overloaded`). Prose that runs on after
// the phrase stays narration.
var (
	assistantStatusExplanationRe   = regexp.MustCompile(`(?i)^(?:也就是|即是|即(?:[^将]|$)|意思是|就是|表示|指的?是|说明|通常|一般|往往|多半|因为|这(?:意味|表示|说明)|(?:which|that|this) (?:means|indicates|is)\b|meaning\b|because\b|usually\b|typically\b|i\.e\.)`)
	assistantProviderSocketErrorRe = regexp.MustCompile(`\b(?:connect|getaddrinfo|read|write|socket)\s+E[A-Z]{3,}\b`)
	assistantProviderStatusLineRe  = regexp.MustCompile(`(?i)^[45][0-9]{2}\s+(?:` +
		`bad gateway|service unavailable|service temporarily unavailable|temporarily unavailable|gateway time-?out|internal server error|` +
		`too many requests|request time-?out|not found|unauthorized|forbidden|payload too large|unprocessable entity|` +
		`rate[ _-]?limit(?:ed|[ _]exceeded|[ _]reached)?|quota[ _]exceeded|insufficient[ _]quota|` +
		`(?:server|service|model|engine|upstream)?\s*overloaded|(?:model |server |service )?at capacity|capacity exceeded|` +
		`upstream (?:error|unavailable|time-?out|connect error)|connection (?:refused|reset|timed out)|network error|` +
		`连接被拒绝|连接超时|连接失败|请求过于频繁|请求太频繁|频率超限|触发限流|服务暂时不可用|服务不可用|服务器?繁忙|网关超时|网关错误|额度不足|余额不足|配额不足` +
		`)\s*(?:[:：,，;；(（]|$)`)
)

// assistantStatusRetryHintRe is the retry instruction a provider appends to a
// failure (`please retry later`, `, try again in a minute`, `请稍后重试`,
// `Retry-After: 30`). Narration does not tell the reader to retry, so such an
// instruction keeps the line a failure even when the detail opens like an
// explanation (`this is a rate limit error, please retry later`,
// `因为当前账号并发已达上限，请稍后重试`). Only the imperative counts: a bare
// `please` (`please check its logs`) or a retry mentioned inside a sentence
// (`稍后重试就好`, `you should retry later`) is part of an explanation, and the
// 请 of a noun (`请求太多…再试`, `申请`, `邀请`) is not an instruction.
var assistantStatusRetryHintRe = regexp.MustCompile(`(?i)` +
	`请(?:稍后|稍等|等待)|(?:^|[^申邀])请(?:[^求，。；,;.!！?？][^，。；,;.!！?？]{0,15}?)?(?:重试|再试)|` +
	`\bplease\s+(?:retry|try\s+(?:it\s+)?again|wait)\b|` +
	`(?:^|[,;:.!?，。；：！？]\s*)(?:retry|try\s+(?:it\s+)?again|wait)\b|` +
	`\bretry[- ]after\s*[:=]?\s*\d`)

// assistantStatusDefinitionRe is an opening that defines the status rather
// than detailing it (`也就是…`, `this means …`, `usually means …`). Unlike the
// broader explanation openers it also reads as narration after a colon or
// bracket, where a provider puts its own detail (`429 quota exceeded: usually
// resets at 00:00 UTC`, `503 Service Unavailable (usually temporary)`).
var assistantStatusDefinitionRe = regexp.MustCompile(`(?i)^(?:也就是|即是|意思是|意味着|指的?是|换句话说|简单(?:来)?说|这(?:意味着?|表示|说明)|(?:this|that|which|it) (?:means|indicates)\b|(?:usually|typically|generally|often|basically|normally) means\b|meaning\b|in other words\b|i\.e\.)`)

// assistantStatusLineFailure decides a status line whose reason phrase ends at
// head. A retry instruction marks a failure. A colon or bracket introduces the
// provider's own detail unless what follows defines the status; after a comma,
// any explanation opening is narration (`429 Too Many Requests，通常是因为请求太快。`).
func assistantStatusLineFailure(head, rest string) bool {
	if rest == "" || assistantStatusRetryHintRe.MatchString(rest) {
		return true
	}
	if assistantStatusDefinitionRe.MatchString(rest) {
		return false
	}
	sep, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(head))
	switch sep {
	case ':', '：', '(', '（':
		return true
	}
	return !assistantStatusExplanationRe.MatchString(rest)
}

// assistantProviderRejectionText reports whether an assistant text block is a
// provider rejection or transport failure rather than narration, so only those
// are carried into the missing-result error.
func assistantProviderRejectionText(text string) bool {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "400 ") || strings.HasPrefix(text, "403 ") {
		return true
	}
	if assistantProviderStatusRe.MatchString(text) {
		firstLine, _, _ := strings.Cut(text, "\n")
		if assistantProviderSocketErrorRe.MatchString(text) {
			return true
		}
		line := strings.TrimSpace(firstLine)
		if end := assistantProviderStatusLineRe.FindStringIndex(line); end != nil {
			return assistantStatusLineFailure(line[:end[1]], strings.TrimSpace(line[end[1]:]))
		}
	}
	return assistantModelMissingRe.MatchString(text) || assistantAuthFailureText(text)
}
