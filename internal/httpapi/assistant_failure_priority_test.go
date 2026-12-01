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

func TestAssistantFailureClassifiesErrorBeforeStderrNoise(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"auth error with earlier rate-limit warning in stderr", fmt.Errorf("unexpected status 401 Unauthorized: invalid api key; stderr=WARN rate limit reached, retrying | bubblewrap: forbidden"), "AUTHENTICATION_FAILED"},
		{"stderr only fallback", fmt.Errorf("%w; stderr=HTTP 503 service unavailable", errors.New("exit status 1")), "UPSTREAM_UNAVAILABLE"},
		{"openai model name in 404", errors.New("unexpected status 404 Not Found: The model `nope` does not exist"), "MODEL_UNAVAILABLE"},
		{"quoted model name", errors.New(`The model "gpt-x" does not exist or you do not have access to it`), "MODEL_UNAVAILABLE"},
		{"plain exit", errors.New("exit status 1"), "CLI_EXIT_NONZERO"},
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
			if got := classifyAssistantFailure(context.Background(), tc.err).Code; got != tc.want {
				t.Fatalf("code=%s want %s", got, tc.want)
			}
		})
	}
}
