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
	lang := locale.FromContext(ctx)
	f := domain.AssistantFailure{
		Code:       "GENERATION_FAILED",
		Phase:      "execution",
		Message:    lang.Text("AI 助手生成失败，具体原因见诊断信息", "AI assistant generation failed. Check the diagnostics for details."),
		Suggestion: lang.Text("下载诊断信息交给管理员排查；重试前请检查已执行的操作。", "Download the diagnostics for an administrator to review, and check completed actions before retrying."),
	}
	if err == nil {
		return f
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		f.Code, f.Message = "EXECUTION_TIMEOUT", lang.Text("生成已取消或超时，请重试", "Generation was canceled or timed out. Try again.")
		return f
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		f.Code, f.Message = "EXECUTION_CANCELLED", lang.Text("生成已取消或超时，请重试", "Generation was canceled or timed out. Try again.")
		return f
	}
	if errors.Is(err, runtime.ErrMaxTurns) || assistantCLIMaxTurns(err.Error()) {
		f.Code, f.Message = "EXECUTION_LIMIT", lang.Text("AI 助手已达到执行轮数上限，未能完成回答，请重试", "The AI assistant reached the maximum number of turns without completing the answer. Try again.")
		return f
	}
	if errors.Is(err, errAssistantNativeBusy) {
		f.Code, f.Phase = "SHARED_SESSION_BUSY", "setup"
		f.Message = lang.Text(errAssistantNativeBusy.Error(), "Another request is already running in this conversation.")
		f.Suggestion = lang.Text("等待正在执行的请求结束后再发送消息。", "Wait for the active request to finish before sending another message.")
		return f
	}
	var stateErr *runtime.ConversationStateError
	if errors.As(err, &stateErr) {
		f.Code, f.Phase, f.Message = "CONVERSATION_STATE_ERROR", "setup", stateErr.Error()
		f.Suggestion = lang.Text("请联系管理员检查提示中的会话路径。", "Ask an administrator to check the conversation path reported in the error.")
		return f
	}
	if errors.Is(err, errAssistantRunnerAccessRevoked) {
		f.Code, f.Phase, f.Suggestion = "EXECUTION_MACHINE_ACCESS_REVOKED", "setup", ""
		f.Message = lang.Text(errAssistantRunnerAccessRevoked.Error(), "The runner bound to this conversation is no longer accessible. Start a new conversation or ask its owner to restore sharing.")
		return f
	}
	if errors.Is(err, errAssistantExecutionUnavailable) {
		f.Code, f.Phase = "EXECUTION_MACHINE_UNAVAILABLE", "setup"
		f.Message = lang.Text("会话绑定的执行机器暂不可用，请等待原机器恢复后重试", "The runner bound to this conversation is temporarily unavailable. Wait for it to come back online and retry.")
		f.Suggestion = lang.Text("会话已固定在原执行机器上，请确认该 Runner 在线后再重试。", "This conversation is pinned to its original runner. Make sure the runner is online before retrying.")
		return f
	}
	if errors.Is(err, engine.ErrConversationWorkspaceBound) {
		f.Code, f.Phase = "WORKSPACE_BOUND_ELSEWHERE", "setup"
		f.Message = lang.Text("工作区仍绑定在其他 LoopForge 实例，请等待该实例恢复后重试", "This workspace is still bound to another LoopForge instance. Wait for that instance to recover and retry.")
		f.Suggestion = lang.Text("请确认持有该工作区的实例仍在线；实例已下线时重试会由当前实例接管。", "Verify the instance holding this workspace is online; if it is offline, retrying lets the current instance take over.")
		return f
	}
	if errors.Is(err, engine.ErrConversationWorkspaceLost) {
		f.Code, f.Phase = "WORKSPACE_REBOUND", "setup"
		f.Message = lang.Text(engine.ErrConversationWorkspaceLost.Error(), "The conversation workspace changed and needs to be reinitialized.")
		f.Suggestion = lang.Text("请重新发送上一条消息。", "Send your last message again.")
		return f
	}
	var missing assistantCLIMissingError
	if errors.As(err, &missing) {
		f.Code, f.Phase, f.Message = "CLI_NOT_INSTALLED", "setup", lang.Text(missing.Error(), missing.english())
		if runtime.OnDemandInstallable(missing.engine) {
			f.Suggestion = lang.Text("可在对话中安装此执行器，安装后重新发送。", "Install this executor from the conversation, then resend your message.")
		}
		return f
	}
	// The process error usually carries the CLI's stderr tail. Classify the
	// error itself first so unrelated stderr words (an earlier retry warning,
	// sandbox notices) cannot outrank the real cause; stderr is the fallback.
	f, _ = classifyAssistantFailureParts(f, err, lang)
	var credential assistantCredentialError
	if lang == locale.English && errors.As(err, &credential) && (f.Code == "AUTHENTICATION_FAILED" || f.Code == "PERMISSION_DENIED") {
		f.Message = credential.english()
		f.Suggestion = "Check the CLI's authentication settings and provider access."
	}
	var compacted assistantContextCompactedError
	if f.Code == "CONTEXT_LIMIT_EXCEEDED" && errors.As(err, &compacted) {
		f.Suggestion = lang.Text("系统已尝试压缩早期历史但仍超出上限，请缩短本轮输入、切换上下文更大的模型，或开启新对话。", "Earlier conversation history was compacted, but the context limit was still exceeded. Shorten your message, choose a model with a larger context window, or start a new conversation.")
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
func classifyAssistantFailureParts(f domain.AssistantFailure, err error, languages ...locale.Language) (domain.AssistantFailure, bool) {
	head, tail, _ := strings.Cut(err.Error(), "; stderr=")
	c := classifyAssistantFailureText(f, err, head, languages...)
	if !assistantFailureGeneric(c.Code) || tail == "" {
		return c, !assistantFailureGeneric(c.Code)
	}
	if t := classifyAssistantFailureText(f, err, tail, languages...); !assistantFailureGeneric(t.Code) {
		return t, false
	}
	return c, false
}

// assistantQuotaWording names an exhausted balance or quota in the
// provider's own words.
var assistantQuotaWording = []string{"insufficient_quota", "insufficient quota", "配额不足", "quota exceeded", "credit balance", "insufficient balance", "insufficient credits", "insufficient account balance", "insufficient_balance", "billing", "额度不足", "余额不足"}

func assistantQuotaExceeded(f domain.AssistantFailure, lang locale.Language) domain.AssistantFailure {
	f.Code, f.Phase = "QUOTA_EXCEEDED", "provider"
	f.Message = lang.Text("模型服务额度不足，无法继续生成", "Model provider quota is exhausted; generation cannot continue.")
	f.Suggestion = lang.Text("请检查模型服务的余额或额度。", "Check your model provider balance or quota.")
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

func classifyAssistantFailureText(f domain.AssistantFailure, err error, text string, languages ...locale.Language) domain.AssistantFailure {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	var credential assistantCredentialError
	if errors.As(err, &credential) {
		f.Code, f.Phase, f.Message = "AUTHENTICATION_FAILED", "provider", lang.Text(credential.Error(), credential.english())
		f.StatusCode = credential.status
		f.Suggestion = lang.Text("请检查所用 CLI 的 API Key 和 Base URL。", "Check the CLI's API key and Base URL.")
		if credential.status == http.StatusForbidden {
			f.Code = "PERMISSION_DENIED"
			f.Suggestion = lang.Text("请向模型服务管理员确认该账号的项目和模型授权。", "Confirm project and model permissions for this account with your model provider administrator.")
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
		f.Code, f.Phase = "QUOTA_EXCEEDED", "provider"
		f.Message = lang.Text("模型服务要求付款（HTTP 402）", "Model provider requires payment (HTTP 402).")
		f.Suggestion = lang.Text("请检查模型服务账户的余额和计费状态。", "Check your model provider account balance and billing status.")
		if has("insufficient balance", "insufficient_balance", "余额不足") {
			f.Message = lang.Text("模型服务账户余额不足（HTTP 402）", "Model provider account balance is insufficient (HTTP 402).")
		}
	case has("本机登录态"):
		f.Code, f.Phase = "RUNNER_LOGIN_REQUIRED", "setup"
		f.Message = lang.Text("执行机器上的 CLI 本机登录态不可用，请检查执行机器上的 CLI 登录", "The CLI sign-in on the runner is unavailable. Check the CLI sign-in on that runner.")
		f.Suggestion = lang.Text("请在运行 Runner 的系统账户下检查 CLI 登录，或切换到个人凭证。", "Check the CLI sign-in under the runner's system user, or switch to personal credentials.")
	case has("执行机器需升级至"):
		f.Code, f.Phase = "EXECUTION_MACHINE_UPDATE_REQUIRED", "setup"
		f.Message = lang.Text("执行机器版本过低，请升级 Runner 后重试", "The runner version is too old. Upgrade the runner and retry.")
		f.Suggestion = lang.Text("请升级执行机器上的 Runner 后重试。", "Upgrade the runner on the machine and retry.")
	case has("执行机器未安装 cli"):
		// Reported by the runner (internal/runner, internal/runtime) when the
		// session's CLI is not on that machine; installing it on the platform
		// server would not help, so this is not CLI_NOT_INSTALLED.
		f.Code, f.Phase = "EXECUTION_MACHINE_CLI_MISSING", "setup"
		f.Message = lang.Text("执行机器未安装当前对话所选的 CLI", "The runner does not have the selected CLI installed.")
		f.Suggestion = lang.Text("请在执行机器上安装该 CLI 并重启 Runner，或切换到这台机器已安装的执行器，或改用其他执行机器。", "Install the CLI on the runner and restart it, switch to an executor installed on that machine, or pick another runner.")
	case has(assistantQuotaWording...):
		// Quota wording outranks the status it arrives with: OpenAI reports
		// an exhausted quota as HTTP 429 insufficient_quota.
		f = assistantQuotaExceeded(f, lang)
	case has("rate limit", "rate_limit", "too many requests", "http 429", "status 429", "status code 429", "status=429", "请求过于频繁", "请求太频繁", "频率超限", "触发限流"):
		f.Code, f.Phase = "RATE_LIMITED", "provider"
		f.Message = lang.Text("模型服务请求过于频繁（429）", "Model provider rate limit reached (HTTP 429).")
		f.Suggestion = lang.Text("请稍后再试，或检查模型服务的限流配置。", "Try again later or check your model provider's rate limits.")
	case status == http.StatusForbidden:
		f.Code, f.Phase = "PERMISSION_DENIED", "provider"
		f.Message = lang.Text("模型服务拒绝访问（HTTP 403）", "Model provider denied access (HTTP 403).")
		f.Suggestion = lang.Text("请检查 API Key 的权限及模型访问范围。", "Check the API key's permissions and allowed models.")
		if codeBuddyCredential {
			f.Message = lang.Text(credentialFailure.Error(), credentialFailure.english())
		}
	case errors.Is(err, errAssistantCredentialRejected), status == http.StatusUnauthorized, has("unauthorized", "invalid api key", "invalid_api_key", "invalid token", "api key expired", "invalid credential", "authentication_error"):
		f.Code, f.Phase = "AUTHENTICATION_FAILED", "provider"
		f.Message = lang.Text("模型服务凭据无效或已过期，请检查个人配置后重试", "Model provider credentials are invalid or expired. Check your settings and retry.")
		f.Suggestion = lang.Text("请检查所用 CLI 的 API Key 和 Base URL。", "Check the CLI's API key and Base URL.")
		if err == errAssistantCredentialRejected {
			f.Message = lang.Text(err.Error(), "Model provider rejected the credentials. Check your settings and retry.")
		} else if codeBuddyCredential {
			f.Message = lang.Text(credentialFailure.Error(), credentialFailure.english())
		}
	case has("payment required"):
		f = assistantQuotaExceeded(f, lang)
	case has("forbidden"):
		f.Code, f.Phase = "PERMISSION_DENIED", "provider"
		f.Message = lang.Text("模型服务拒绝访问", "Model provider denied access.")
		f.Suggestion = lang.Text("请检查 API Key 的权限及模型访问范围。", "Check the API key's permissions and allowed models.")
	case has("context_length", "context window", "context_window_exceeded", "maximum context", "prompt is too long", "prompt exceeds max length", "too many tokens"):
		f.Code, f.Phase = "CONTEXT_LIMIT_EXCEEDED", "provider"
		f.Message = lang.Text("对话内容超过模型的上下文上限", "The conversation exceeded the model's context window.")
		f.Suggestion = lang.Text("请缩短输入、开启新对话，或使用上下文更大的模型。", "Shorten your message, start a new conversation, or switch to a model with a larger context window.")
	case has("model_not_found", "model not found", "unknown model", "model does not exist") || assistantModelMissingRe.MatchString(text):
		f.Code, f.Phase = "MODEL_UNAVAILABLE", "provider"
		f.Message = lang.Text("所选模型不存在或当前账号无权使用", "The selected model does not exist or this account cannot access it.")
		f.Suggestion = lang.Text("请检查模型名称和访问权限，或切换模型。", "Verify the model name and permissions, or switch to another model.")
	case has("upstream unavailable", "service unavailable", "bad gateway", "gateway timeout", "http 502", "http 503", "http 504", "status 502", "status 503", "status 504", "status code 502", "status code 503", "status code 504", "overloaded", "servers are currently busy", "at capacity", "capacity exceeded", "服务器繁忙", "网关超时", "网关错误") || assistantProviderUpstreamStatusRe.MatchString(text):
		f.Code, f.Phase = "UPSTREAM_UNAVAILABLE", "provider"
		f.Message = lang.Text("模型服务暂时不可用", "The model provider is temporarily unavailable.")
		f.Suggestion = lang.Text("请稍后再试，或切换模型服务。", "Try again later or switch to another model provider.")
	// Only the platform's own "Base URL not filled in" errors (internal/runtime/agent_cli.go,
	// cli_models_probe.go). A configured-but-unreachable or malformed Base URL must keep its
	// network / validation classification, so a bare "base url" mention is not enough.
	case has("需要在个人配置中填写 base url", "请先在个人配置中填写模型服务的 base url", "fill in the base url", "missing base url", "base url is required", "base_url is required"):
		f.Code, f.Phase = "MODEL_CONFIG_INCOMPLETE", "setup"
		f.Message = lang.Text("所选 CLI 还没有配置模型服务地址（Base URL）", "The selected CLI has no model service Base URL yet.")
		f.Suggestion = lang.Text("请到「个人配置 → 模型与 API Key」为这个 CLI 填写 Base URL 后重试。", "Fill in the Base URL for this CLI under My settings → Models and API keys, then try again.")
	case has("connection refused", "connection reset", "connection closed", "network interrupted", "network error", "network_error", "no such host", "dial tcp", "tls handshake", "tls: ", "i/o timeout", "broken pipe", "stream disconnected", "econnreset", "econnrefused", "etimedout", "enotfound", "eai_again", "getaddrinfo", "unexpected eof", "连接被拒绝") || assistantProviderNetworkStatusRe.MatchString(text):
		f.Code, f.Phase = "NETWORK_ERROR", "connection"
		f.Message = lang.Text("CLI 与模型服务连接失败或连接中断", "The CLI could not connect to the model provider or the connection dropped.")
		f.Suggestion = lang.Text("请检查模型服务地址、网络与代理配置。", "Check the provider endpoint URL, network, and proxy settings.")
	default:
		var exit *exec.ExitError
		var path *os.PathError
		switch {
		case errors.As(err, &path), errors.Is(err, exec.ErrNotFound):
			f.Code, f.Phase = "CLI_START_FAILED", "setup"
			f.Message = lang.Text("CLI 启动或初始化失败", "Could not start or initialize the CLI.")
			f.Suggestion = lang.Text("请管理员检查 CLI 的安装、目录与文件权限。", "Ask an administrator to check the CLI installation, directory, and file permissions.")
		case errors.Is(err, errAssistantMissingResult):
			f.Code, f.Phase = "MISSING_RESULT", "protocol"
			f.Message = lang.Text("AI 助手生成中断，未返回完整回答，请重试", "AI assistant generation was interrupted before returning a complete response. Try again.")
		case errors.As(err, &exit), has("exit status"):
			f.Code = "CLI_EXIT_NONZERO"
			f.Message = lang.Text("CLI 异常退出，未完成本轮回复", "The CLI exited unexpectedly before finishing the reply.")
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
