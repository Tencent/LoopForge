package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestAssistantRetryKeepsTerminalHTTPStatus(t *testing.T) {
	for _, tc := range []struct {
		message, code string
		status        int
	}{
		{"retry: HTTP 402 Payment Required; final status 401 Unauthorized", "AUTHENTICATION_FAILED", 401},
		{"retry: HTTP 401 Unauthorized; final status 402 Payment Required", "QUOTA_EXCEEDED", 402},
		{"HTTP/2 403 Forbidden", "PERMISSION_DENIED", 403},
		{"forbidden", "PERMISSION_DENIED", 0},
	} {
		got := classifyAssistantFailure(context.Background(), errors.New(tc.message))
		if got.Code != tc.code || got.StatusCode != tc.status {
			t.Errorf("%q: code=%s status=%d; want %s %d", tc.message, got.Code, got.StatusCode, tc.code, tc.status)
		}
	}
}

func TestAssistantFailureClassifiesErrorBeforeStderrNoise(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"auth error with earlier rate-limit warning in stderr", fmt.Errorf("unexpected status 401 Unauthorized: invalid api key; stderr=WARN rate limit reached, retrying | bubblewrap: forbidden"), "AUTHENTICATION_FAILED"},
		{"stderr only fallback", fmt.Errorf("%w; stderr=HTTP 503 service unavailable", errors.New("exit status 1")), "UPSTREAM_UNAVAILABLE"},
		{"openai model name in 404", errors.New("unexpected status 404 Not Found: The model `nope` does not exist"), "MODEL_UNAVAILABLE"},
		{"unexpected status 429 with a definition", errors.New("unexpected status 429 Too Many Requests: this means the account sent too many requests"), "RATE_LIMITED"},
		{"unexpected status 503 upstream", errors.New("unexpected status 503 Service Unavailable: upstream connect error"), "UPSTREAM_UNAVAILABLE"},
		{"quoted model name", errors.New(`The model "gpt-x" does not exist or you do not have access to it`), "MODEL_UNAVAILABLE"},
		{"plain exit", errors.New("exit status 1"), "CLI_EXIT_NONZERO"},
		// DeepSeek answers 402 "Insufficient Balance"; these are the texts DeepSeek Harness and Pi report.
		{"deepseek harness out of balance", errors.New("DeepSeek Harness 运行结束：error; stderr=[llm-deepseek-api-key] model listing from https://api.deepseek.com/models loaded 2 model(s), skipped 0 row(s) | dsh: QUOTA: Insufficient Balance (request_id: fd02037b)"), "QUOTA_EXCEEDED"},
		{"pi out of balance", errors.New(`402: {"message":"Insufficient Balance (request_id: 5a126a1d)","type":"insufficient_balance_error","param":null,"code":"invalid_request_error"}; stderr=Warning: No project session found with id '283f1d94'; creating a new session with that id.`), "QUOTA_EXCEEDED"},
		{"duration is not payment status", errors.New("connection status 4029ms"), "GENERATION_FAILED"},
		{"unrelated status suffix", errors.New("exit status 1; stderr=status 402ms"), "CLI_EXIT_NONZERO"},
		{"numeric provider status", errors.New("unexpected status code 402:"), "QUOTA_EXCEEDED"},
		{"auth after retry payment warning", errors.New("retry: HTTP 402 Payment Required; final status 401 Unauthorized"), "AUTHENTICATION_FAILED"},
		{"provider credit wording", errors.New("Insufficient credits"), "QUOTA_EXCEEDED"},
		{"provider account wording", errors.New("Insufficient account balance"), "QUOTA_EXCEEDED"},
		{"assigned provider status", errors.New("status=402"), "QUOTA_EXCEEDED"},
		{"http 402 payment required", errors.New("unexpected status 402 Payment Required"), "QUOTA_EXCEEDED"},
		// OpenAI reports an exhausted quota as HTTP 429 insufficient_quota:
		// the quota wording outranks the rate-limit status it arrives with.
		{"openai 429 insufficient quota", errors.New(`unexpected status 429 Too Many Requests: {"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota","code":"insufficient_quota"}}`), "QUOTA_EXCEEDED"},
		{"429 with quota code", errors.New("429 Too Many Requests: insufficient_quota"), "QUOTA_EXCEEDED"},
		{"429 quota in stderr", errors.New("exit status 1; stderr=429 Too Many Requests: insufficient_quota"), "QUOTA_EXCEEDED"},
		{"401 billing account", errors.New("401 Unauthorized: billing account disabled"), "QUOTA_EXCEEDED"},
		{"rate limit without quota wording", errors.New("unexpected status 429 Too Many Requests: rate limit reached"), "RATE_LIMITED"},
		{"payment status after auth", errors.New("HTTP 402; final status 401 Unauthorized"), "AUTHENTICATION_FAILED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyAssistantFailure(context.Background(), tc.err).Code; got != tc.want {
				t.Fatalf("code=%s want %s", got, tc.want)
			}
		})
	}
}

func TestAssistantDiagnosticPrefersNewestStructuredErrorOverStderrText(t *testing.T) {
	g := domain.AssistantGeneration{ID: "structured-turn", SessionID: "s", Status: "running", StartedAt: time.Now().UTC()}
	d := newAssistantDiagnosticsCollector(g)
	a := d.begin("codex", "model", false, domain.User{})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "rate limit reached, retrying", StatusCode: 429})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "invalid api key", StatusCode: 401})
	err := fmt.Errorf("%w; stderr=WARN rate limit reached, retrying", errors.New("exit status 1"))
	if f := d.fail(context.Background(), err, domain.User{}); f.Code != "AUTHENTICATION_FAILED" {
		t.Fatalf("stderr retry warning outranked the final 401: %+v", f)
	}

	d = newAssistantDiagnosticsCollector(g)
	a = d.begin("codex", "model", false, domain.User{})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "Not Found", StatusCode: 404})
	if f := d.fail(context.Background(), errors.New("exit status 1"), domain.User{}); f.Code != "MODEL_UNAVAILABLE" {
		t.Fatalf("provider 404 not mapped: %+v", f)
	}

	d = newAssistantDiagnosticsCollector(g)
	a = d.begin("pi", "model", false, domain.User{})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "Unknown", StatusCode: 402})
	if f := d.fail(context.Background(), errors.New("exit status 1"), domain.User{}); f.Code != "QUOTA_EXCEEDED" {
		t.Fatalf("provider 402 not mapped: %+v", f)
	}

	d = newAssistantDiagnosticsCollector(g)
	a = d.begin("codex", "model", false, domain.User{})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "Too Many Requests: insufficient_quota", StatusCode: 429})
	if f := d.fail(context.Background(), errors.New("exit status 1"), domain.User{}); f.Code != "QUOTA_EXCEEDED" {
		t.Fatalf("provider 429 insufficient_quota not mapped to quota: %+v", f)
	}

	// A cause named by the error itself stays authoritative.
	d = newAssistantDiagnosticsCollector(g)
	a = d.begin("codex", "model", false, domain.User{})
	a.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", Message: "rate limit", StatusCode: 429})
	if f := d.fail(context.Background(), errors.New("prompt is too long"), domain.User{}); f.Code != "CONTEXT_LIMIT_EXCEEDED" {
		t.Fatalf("explicit error overridden: %+v", f)
	}
}

func TestCodexProviderFailureSurvivesCLITranslation(t *testing.T) {
	for _, tc := range []struct {
		status       int
		reason, code string
	}{
		{401, "Unauthorized", "AUTHENTICATION_FAILED"},
		{403, "Forbidden", "PERMISSION_DENIED"},
		{402, "Insufficient Balance", "QUOTA_EXCEEDED"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			d := newAssistantDiagnosticsCollector(domain.AssistantGeneration{ID: "turn", Status: "running"})
			ctx := context.WithValue(t.Context(), assistantDiagnosticsKey{}, d)
			user := domain.User{ID: 1, CodexAPIKey: "private-test-value"}
			message := fmt.Sprintf("unexpected status %d %s: %s", tc.status, tc.reason, user.CodexAPIKey)
			_, _, err := runAssistantCLI(ctx, assistantCLIRequest{
				Executor: "codex", Model: "codex:flash", Native: true, RemoteBinary: true,
				SessionRoot: t.TempDir(), Prompt: "test",
				Execute: func(_ context.Context, _ string, _ runtime.CommandSpec, _ runtime.RunCredentials, sink runtime.EventSink) (string, error) {
					sink(domain.TelemetryEvent{Name: "process.stdout", Message: fmt.Sprintf(`{"method":"turn/completed","params":{"turn":{"status":"failed","error":{"message":%q,"codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":%d}}}}}}`, message, tc.status)})
					return "", nil
				},
			}, user, nil)
			if err == nil {
				t.Fatal("failed turn produced no error")
			}
			f := d.fail(ctx, err, user)
			if f.Code != tc.code || f.StatusCode != tc.status || !strings.Contains(f.Message, fmt.Sprint(tc.status)) || strings.Contains(f.Message, user.CodexAPIKey) {
				t.Fatalf("failure = %+v", f)
			}
		})
	}
}

func TestAssistantFailureUsesOnlyObservedProviderStatus(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   string
		err    error
	}{
		{403, "PERMISSION_DENIED", assistantCredentialError{engine: "codex"}},
		{422, "PROVIDER_HTTP_ERROR", errors.New("exit status 1")},
	} {
		d := newAssistantDiagnosticsCollector(domain.AssistantGeneration{ID: "turn", Status: "running"})
		attempt := d.begin("codex", "flash", false, domain.User{})
		attempt.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", StatusCode: tc.status, Message: "private provider detail"})
		f := d.fail(t.Context(), tc.err, domain.User{})
		if f.Code != tc.want || f.StatusCode != tc.status || strings.Contains(f.Message, "private") {
			t.Fatalf("failure = %+v", f)
		}
	}
	if assistantAuthFailureText("invalid invoice (request ID req-403)") {
		t.Fatal("an unrelated request ID became an HTTP failure")
	}
	d := newAssistantDiagnosticsCollector(domain.AssistantGeneration{ID: "retried"})
	first := d.begin("codex", "flash", false, domain.User{})
	first.recordEvent(domain.AssistantDiagnosticEvent{Kind: "provider.error", StatusCode: 403})
	d.begin("codex", "flash", false, domain.User{})
	if f := d.fail(t.Context(), assistantCredentialError{engine: "codex"}, domain.User{}); f.StatusCode != 0 {
		t.Fatalf("previous attempt supplied a status for a later failure: %+v", f)
	}
	runner := assistantAuthFailure("codex", true, "status 403 Forbidden")
	if f := classifyAssistantFailure(t.Context(), runner); f.Code != "PERMISSION_DENIED" || !strings.Contains(f.Message, "执行机器") || strings.Contains(f.Message, "API Key") {
		t.Fatalf("runner guidance = %+v", f)
	}
}

func TestAssistantDiagnosticEndpointKeepsOnlySchemeAndHost(t *testing.T) {
	g := domain.AssistantGeneration{ID: "endpoint-turn", SessionID: "s", Status: "running", StartedAt: time.Now().UTC()}
	d := newAssistantDiagnosticsCollector(g)
	user := domain.User{CodexBaseURL: "https://user:pw@gateway.example.com/v1/path-secret-value/openai?key=q#f"}
	a := d.begin("codex", "model", false, user)
	a.configure("/nonexistent/codex", assistantCLIRequest{Model: "codex:model"})
	report := d.snapshot(g)
	if len(report.Attempts) != 1 || report.Attempts[0].Endpoint != "https://gateway.example.com" {
		t.Fatalf("endpoint kept path or credentials: %+v", report.Attempts)
	}
}

func TestAssistantDiagnosticCheckpointSkipsUnchangedEvidence(t *testing.T) {
	g := domain.AssistantGeneration{ID: "checkpoint-turn", SessionID: "s", Status: "running", StartedAt: time.Now().UTC()}
	d := newAssistantDiagnosticsCollector(g)
	if _, write := d.checkpointSnapshot(g); !write {
		t.Fatal("first checkpoint was skipped")
	}
	if _, write := d.checkpointSnapshot(g); write {
		t.Fatal("unchanged evidence rewritten")
	}
	d.platform("cli.preparing", "preparing", domain.User{})
	if _, write := d.checkpointSnapshot(g); !write {
		t.Fatal("changed evidence skipped")
	}
	d.mu.Lock()
	d.persistedAt = time.Now().Add(-assistantDiagnosticsRewriteInterval)
	d.mu.Unlock()
	if _, write := d.checkpointSnapshot(g); !write {
		t.Fatal("rewrite interval not honored")
	}
	g.Status = "failed"
	if _, write := d.checkpointSnapshot(g); !write {
		t.Fatal("final checkpoint skipped")
	}
}

// Only the platform's own "Base URL not filled in" errors mean the CLI setup is
// incomplete; a configured Base URL that is malformed or unreachable keeps its
// own classification.
func TestAssistantFailureMissingBaseURL(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"runtime missing base url", errors.New("OpenCode 需要在个人配置中填写 Base URL"), "MODEL_CONFIG_INCOMPLETE"},
		{"model probe missing base url", errors.New("请先在个人配置中填写模型服务的 Base URL"), "MODEL_CONFIG_INCOMPLETE"},
		{"missing base url in stderr", fmt.Errorf("%w; stderr=Error: missing base URL for provider", errors.New("exit status 1")), "MODEL_CONFIG_INCOMPLETE"},
		{"unreachable configured base url", errors.New("request to base url https://llm.example/v1 failed: dial tcp 10.0.0.1:443: connection refused"), "NETWORK_ERROR"},
		{"base_url in stderr of a network failure", fmt.Errorf("%w; stderr=provider base_url=https://llm.example/v1: tls handshake timeout", errors.New("exit status 1")), "NETWORK_ERROR"},
		{"malformed base url", errors.New("Base URL 必须以 http:// 或 https:// 开头"), "GENERATION_FAILED"},
		{"other personal config hint", errors.New("项目共享执行机器需要当前责任人的 Codex API Key，请在个人配置中填写"), "GENERATION_FAILED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := classifyAssistantFailure(context.Background(), tc.err)
			if got := f.Code; got != tc.want {
				t.Fatalf("code=%s want %s", got, tc.want)
			}
			// The missing-Base-URL hint must stay specific instead of
			// falling back to the generic diagnostics suggestion; a
			// main-merge conflict resolution once dropped it silently.
			if tc.want == "MODEL_CONFIG_INCOMPLETE" && !strings.Contains(f.Suggestion, "Base URL") {
				t.Fatalf("%s: suggestion = %q, want the Base URL hint", tc.name, f.Suggestion)
			}
		})
	}
}
