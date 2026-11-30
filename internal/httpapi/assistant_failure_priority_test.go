package httpapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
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
