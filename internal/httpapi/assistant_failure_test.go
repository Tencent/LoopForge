package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
	"github.com/gin-gonic/gin"
)

func TestAssistantCLIReportsTerminalFailuresWithoutResult(t *testing.T) {
	const rejectedCodeBuddyKey = "CodeBuddy 拒绝了你的 API Key"
	for _, tc := range []struct {
		name, output, want string
	}{
		{"max turns in assistant text", `{"type":"assistant","message":{"content":[{"type":"text","text":"Max turns (30) exceeded"}]}}`, "执行轮数上限"},
		{"max turns result", `{"type":"result","is_error":true,"result":"Max turns (30) exceeded"}`, "执行轮数上限"},
		{"auth event", `{"type":"error","error":"Unauthorized: test-private-key"}`, rejectedCodeBuddyKey},
		{"structured auth event", `{"type":"error","error":{"message":"Invalid API key: test-private-key"}}`, rejectedCodeBuddyKey},
		{"auth result", `{"type":"result","is_error":true,"result":"Unauthorized: test-private-key"}`, rejectedCodeBuddyKey},
		{"missing result", `{"type":"assistant","message":{"content":[{"type":"text","text":"正在检查代码"}]}}`, "未返回完整回答"},
		{"other event", `{"type":"error","error":"upstream unavailable: test-private-key"}`, "模型服务暂时不可用"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "codebuddy")
			script := "#!/bin/sh\ncat <<'RESULT'\n" + tc.output + "\nRESULT\n"
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
			raw, _, err := runAssistantCLI(context.Background(), assistantCLIRequest{Prompt: "检查实现", SessionRoot: dir}, domain.User{ID: 1, CodeBuddyAPIKey: "test-private-key"}, nil)
			if err == nil || raw != "" {
				t.Fatalf("failed CLI was accepted as a reply: raw=%q err=%v", raw, err)
			}
			status, message := assistantGenerationFailure(context.Background(), err)
			if status != http.StatusBadGateway || !strings.Contains(message, tc.want) || strings.Contains(message, "test-private-key") {
				t.Fatalf("status=%d message=%q, want %q", status, message, tc.want)
			}
		})
	}
}

func TestAssistantClaudeRecoversReplyFromEmptySuccessfulResult(t *testing.T) {
	const reply = "请在 Claude Code 中手动调用该技能。"
	const answer = `{"type":"assistant","message":{"content":[{"type":"text","text":"` + reply + `"}]}}`
	const skillCall = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"skill-call","name":"Skill"}]}}`
	const skillDenied = `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"skill-call","is_error":true,"content":"disable-model-invocation"}]}}`
	const child = `{"type":"assistant","parent_tool_use_id":"agent-call","message":{"content":[{"type":"text","text":"child report"}]}}`
	const later = `{"type":"assistant","message":{"content":[{"type":"text","text":"later message"}]}}`
	const earlierMessage = `{"type":"assistant","message":{"id":"msg_earlier","content":[{"type":"text","text":"Earlier message."}]}}`
	const firstParagraph = `{"type":"assistant","message":{"id":"msg_reply","content":[{"type":"text","text":"First complete paragraph."}]}}`
	const secondParagraph = `{"type":"assistant","message":{"id":"msg_reply","content":[{"type":"text","text":"Second complete paragraph."}]}}`
	const codeIntroduction = `{"type":"assistant","message":{"id":"msg_code","content":[{"type":"text","text":"Minimal example:\n\n"}]}}`
	const codeIntroductionWithoutBreak = `{"type":"assistant","message":{"id":"msg_code","content":[{"type":"text","text":"Minimal example:"}]}}`
	const codeAfterIntroduction = `{"type":"assistant","message":{"id":"msg_code","content":[{"type":"text","text":"    first()\n    second()"}]}}`
	const codeWithLeadingBreak = `{"type":"assistant","message":{"id":"msg_code","content":[{"type":"text","text":"\n\n    first()\n    second()"}]}}`
	const success = `{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","result":""}`
	missingResult := errAssistantMissingResult.Error()
	processErr := errors.New("exit status 1")
	for _, tc := range []struct {
		name       string
		lines      []string
		processErr error
		want       string
		wantErr    string
	}{
		{name: "keep main reply after rejected skill", lines: []string{answer, skillCall, skillDenied, child, success}, want: reply},
		{
			name:  "keep every complete paragraph of the latest main message",
			lines: []string{earlierMessage, firstParagraph, child, secondParagraph, success},
			want:  "First complete paragraph.\n\nSecond complete paragraph.",
		},
		{
			name:  "preserve indentation after a paragraph break",
			lines: []string{codeIntroduction, codeAfterIntroduction, success},
			want:  "Minimal example:\n\n    first()\n    second()",
		},
		{
			name:  "preserve the following block's paragraph break",
			lines: []string{codeIntroductionWithoutBreak, codeWithLeadingBreak, success},
			want:  "Minimal example:\n\n    first()\n    second()",
		},
		{name: "keep latest message without an ID", lines: []string{answer, later, success}, want: "later message"},
		{name: "keep text from the completed turn", lines: []string{answer, success, later}, want: reply},
		{name: "prefer explicit result", lines: []string{answer, `{"type":"result","subtype":"success","result":"final answer"}`}, want: "final answer"},
		{name: "no result event", lines: []string{answer}, wantErr: missingResult},
		{name: "failed result", lines: []string{answer, `{"type":"result","subtype":"success","is_error":true,"result":""}`}, wantErr: missingResult},
		{name: "tool continuation", lines: []string{answer, `{"type":"result","subtype":"success","stop_reason":"tool_use","result":""}`}, wantErr: missingResult},
		{name: "only child text", lines: []string{child, success}, wantErr: missingResult},
		{name: "only partial text", lines: []string{`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"partial"}}}`, success}, wantErr: missingResult},
		{name: "process failed", lines: []string{answer, success}, processErr: processErr, wantErr: processErr.Error()},
		{name: "stream failed", lines: []string{answer, `{"type":"error","error":"upstream unavailable"}`, success}, wantErr: "upstream unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := assistantCLIRequest{
				Executor:     "claude-code",
				Model:        "claude-opus-4-8",
				Prompt:       "test",
				SessionRoot:  t.TempDir(),
				Native:       true,
				RemoteBinary: true,
				Execute: func(_ context.Context, _ string, _ runtime.CommandSpec, _ runtime.RunCredentials, sink runtime.EventSink) (string, error) {
					for _, line := range tc.lines {
						sink(domain.TelemetryEvent{Name: "process.stdout", Message: line})
					}
					return "", tc.processErr
				},
			}
			got, _, err := runAssistantCLI(context.Background(), req, domain.User{}, nil)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tc.want || gotErr != tc.wantErr {
				t.Fatalf("got reply=%q err=%q, want reply=%q err=%q", got, gotErr, tc.want, tc.wantErr)
			}
		})
	}
}

func TestAssistantWorkspaceCodeBuddyKeepsParentReplyAfterChildResult(t *testing.T) {
	reply, _, err := runAssistantCLI(t.Context(), assistantCLIRequest{
		Executor: "codebuddy", Prompt: "test", SessionRoot: t.TempDir(),
		Workspace: true, Native: true, RemoteBinary: true,
		Execute: func(_ context.Context, _ string, _ runtime.CommandSpec, _ runtime.RunCredentials, sink runtime.EventSink) (string, error) {
			for _, line := range []string{
				`{"type":"result","result":"parent reply"}`,
				`{"type":"result","parent_tool_use_id":"child","result":"child result","is_error":true}`,
			} {
				sink(domain.TelemetryEvent{Name: "process.stdout", Message: line})
			}
			return "", nil
		},
	}, domain.User{ID: 1, CodeBuddyAPIKey: "test"}, nil)
	if err != nil || reply != "parent reply" {
		t.Fatalf("got reply = %q, error = %v", reply, err)
	}
}

func TestAssistantGenerationFailurePreservesCancellationAndDeadline(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		_, err := decodeAssistantCLIResult("", false, cause, []string{"process stopped"})
		if !errors.Is(err, cause) {
			t.Fatalf("lost cancellation cause: %v", err)
		}
		status, message := assistantGenerationFailure(context.Background(), err)
		if status != http.StatusGatewayTimeout || !strings.Contains(message, "取消或超时") {
			t.Fatalf("status=%d message=%q", status, message)
		}
	}
}

func TestAssistantWorkspaceBindFailuresStaySpecific(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		err        error
	}{
		{"live foreign bind", "WORKSPACE_BOUND_ELSEWHERE", fmt.Errorf("%w: %w", runtime.ErrConversationNotStarted, engine.ErrConversationWorkspaceBound)},
		{"dead host without snapshot", "WORKSPACE_REBOUND", fmt.Errorf("%w: %w", runtime.ErrConversationNotStarted, engine.ErrConversationWorkspaceLost)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, message := assistantGenerationFailure(context.Background(), tc.err)
			if status != http.StatusServiceUnavailable || !strings.Contains(message, "工作区") || strings.Contains(message, "诊断信息") {
				t.Fatalf("status=%d message=%q", status, message)
			}
			failure := classifyAssistantFailure(context.Background(), tc.err)
			if failure.Code != tc.code {
				t.Fatalf("code=%s", failure.Code)
			}
		})
	}
}

func TestAssistantExecutionUnavailablePreservesSafeRecoveryMessage(t *testing.T) {
	for _, cause := range []error{
		errAssistantExecutionUnavailable,
		fmt.Errorf("%w: %w: private-diagnostic", runtime.ErrConversationNotStarted, errAssistantExecutionUnavailable),
	} {
		status, message := assistantGenerationFailure(context.Background(), cause)
		if status != http.StatusServiceUnavailable || !strings.Contains(message, "等待原机器恢复") || strings.Contains(message, "private-diagnostic") {
			t.Fatalf("status=%d message=%q", status, message)
		}
	}
}

func TestPrivateAssistantReportsExecutionFailureWithoutReplayingTools(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		cause      error
	}{
		{"max turns", "执行轮数上限", runtime.ErrMaxTurns},
		{"missing result", "未返回完整回答", errAssistantMissingResult},
		{"credentials", "凭据无效或已过期", errors.New("HTTP 401: test-only")},
		{"process", "连接失败或连接中断", errors.New("network interrupted: test-only")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, actor := workbenchFixture(t)
			calls := 0
			h.generate = func(context.Context, string, domain.User) (string, error) {
				calls++
				return "", tc.cause
			}
			c, w := workbenchContext(actor, "POST", "/api/assistant/chat", bytes.NewBufferString(`{"sessionId":"private-failure","projectId":"workbench","messages":[{"role":"user","content":"核查实现"}]}`))
			h.chat(c)
			if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), "test-only") || calls != 1 {
				t.Fatalf("execution failure was misreported or replayed: status=%d calls=%d body=%s", w.Code, calls, w.Body.String())
			}
		})
	}
}

func TestAssistantClosedToolSessionDoesNotRetrySubmission(t *testing.T) {
	for _, processError := range []bool{true, false} {
		t.Run(fmt.Sprintf("process_error=%t", processError), func(t *testing.T) {
			h, actor := workbenchFixture(t)
			calls := 0
			h.generate = func(ctx context.Context, _ string, _ domain.User) (string, error) {
				calls++
				if calls > 1 {
					return "", context.Canceled
				}
				agentToolSessions.mu.Lock()
				var session *AgentToolSession
				for _, candidate := range agentToolSessions.sessions {
					if candidate.ChatSessionID == "closed-tool-session" && candidate.UserID == actor.ID {
						session = candidate
						break
					}
				}
				agentToolSessions.mu.Unlock()
				if session == nil {
					t.Fatal("turn did not create its tool session")
				}
				session.Close()
				if ctx.Err() == nil {
					t.Fatal("closing the gateway did not cancel the model")
				}
				if processError {
					return "", ctx.Err()
				}
				return "", nil
			}
			c, w := workbenchContext(actor, "POST", "/api/assistant/chat", bytes.NewBufferString(`{"sessionId":"closed-tool-session","projectId":"workbench","messages":[{"role":"user","content":"检查代码"}]}`))
			h.chat(c)
			if calls != 1 || w.Code != http.StatusGatewayTimeout || !strings.Contains(w.Body.String(), "取消或超时") {
				t.Fatalf("cancelled execution retried or lost its cause: calls=%d status=%d body=%s", calls, w.Code, w.Body.String())
			}
		})
	}
}

func TestFailedSharedGenerationSnapshotKeepsCauseAndRetryHistory(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		cause      error
	}{
		{"max turns", "执行轮数上限", runtime.ErrMaxTurns},
		{"missing terminal result", "未返回完整回答", errAssistantMissingResult},
		{"credentials", "凭据无效或已过期", errors.New("HTTP 401: test-only")},
		{"process", "连接失败或连接中断", errors.New("exit status 1; stderr=network interrupted test-only")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, actor, _, _, session := sharedWorkbenchFixture(t)
			h.generate = func(context.Context, string, domain.User) (string, error) { return "", tc.cause }
			messages := append(session.Messages, assistantMessage{Role: "user", Content: "核查实现是否符合预期"})
			start := func(messages []assistantMessage) {
				t.Helper()
				body, _ := json.Marshal(assistantRequest{SessionID: session.ID, ProjectID: session.ProjectID, RunID: session.RunID, Messages: messages})
				c, w := workbenchContext(actor, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
				h.startGeneration(c)
				if w.Code != http.StatusAccepted {
					t.Fatalf("start: %d %s", w.Code, w.Body.String())
				}
			}
			wait := func(status string) {
				t.Helper()
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					job, ok := h.repo.AssistantGeneration(actor.ID, session.ID)
					if ok && job.Status == status {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("generation did not reach " + status)
			}
			start(messages)
			wait("failed")
			c, w := workbenchContext(actor, "GET", "/generation", bytes.NewBuffer(nil))
			c.Params = gin.Params{{Key: "id", Value: session.ID}}
			h.generation(c)
			var snapshot domain.AssistantGeneration
			if err := json.Unmarshal(w.Body.Bytes(), &snapshot); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK || snapshot.Status != "failed" || !strings.Contains(snapshot.Error, tc.want) || strings.Contains(snapshot.Error, "test-only") || len(snapshot.Reply) != 0 {
				t.Fatalf("wrong persisted failure: %s", w.Body.String())
			}
			saved, _ := h.repo.AssistantSession(actor.ID, session.ID)
			if user := saved.Messages[len(saved.Messages)-2]; user.Role != "user" || user.AuthorID != actor.ID {
				t.Fatalf("retry history lost its accepted user: %+v", user)
			}
			failed := saved.Messages[len(saved.Messages)-1]
			if failed.GenerationID != snapshot.ID || failed.Failure == nil {
				t.Fatalf("failure has no durable diagnostic reference: %+v", failed)
			}
			h.generate = func(context.Context, string, domain.User) (string, error) { return "核查完成", nil }
			start(append(saved.Messages, assistantMessage{Role: "user", Content: "请重试"}))
			wait("completed")
			saved, _ = h.repo.AssistantSession(actor.ID, session.ID)
			if len(saved.Messages) != len(messages)+3 || saved.Messages[len(saved.Messages)-1].Role != "assistant" {
				t.Fatalf("retry duplicated the user turn or lost the answer: %+v", saved.Messages)
			}
			if report, ok := h.repo.AssistantDiagnostics(actor.ID, session.ID, snapshot.ID); !ok || report.Status != "failed" || report.Failure == nil {
				t.Fatalf("retry overwrote diagnostics: %+v", report)
			}
		})
	}
}

func TestAssistantCLIReportsModelRejectionFromAssistantText(t *testing.T) {
	// CodeBuddy answers a mistyped model ID with an assistant text block and a
	// result whose payload is empty; the model error must survive the decode so
	// the connection test can say the model is unavailable instead of "retry".
	for _, tc := range []struct {
		name, text string
	}{
		{"bracketed model", "400 model [deepseek-v4.1-flsh] service info not found"},
		{"plain model", "400 model deepseek-v4.1-flsh not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "codebuddy")
			script := "#!/bin/sh\ncat <<'RESULT'\n" +
				`{"type":"assistant","message":{"content":[{"type":"text","text":"` + tc.text + `"}]}}` + "\n" +
				`{"type":"result","subtype":"error_during_execution","is_error":true,"result":""}` + "\nRESULT\n"
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
			_, _, err := runAssistantCLI(context.Background(), assistantCLIRequest{Prompt: "Reply with OK.", SessionRoot: dir}, domain.User{ID: 1, CodeBuddyAPIKey: "test-private-key"}, nil)
			if err == nil {
				t.Fatal("empty result was accepted")
			}
			failure := classifyAssistantFailureText(domain.AssistantFailure{}, err, err.Error())
			if failure.Code != "MODEL_UNAVAILABLE" {
				t.Fatalf("code=%s message=%q err=%v", failure.Code, failure.Message, err)
			}
		})
	}
}

// Split out so the mistyped name is not adjacent to the key-like fixture above
// where generic-api-key rules pattern-match it.
const mistypedCodeBuddyModel = "deepseek-v4.1-flsh"

// The last assistant text is carried into a missing-result error only when it
// is the provider's own failure line. An answer that happens to open with a
// status code while explaining an HTTP error keeps the generic "interrupted,
// retry" report instead of being read as a gateway or network failure.
func TestAssistantCLIStatusPrefixNeedsProviderFailureShape(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
	}{
		{"refused connection", "502 连接被拒绝：可能是代理未启动或端口被拦截，请检查网络代理设置（connect ECONNREFUSED 127.0.0.1:9）", "NETWORK_ERROR"},
		{"dns failure", "500 getaddrinfo ENOTFOUND copilot.tencent.com", "NETWORK_ERROR"},
		{"status line", "503 Service Unavailable: upstream overloaded", "UPSTREAM_UNAVAILABLE"},
		{"bare status line", "502 Bad Gateway", "UPSTREAM_UNAVAILABLE"},
		{"rate limited", "429 Too Many Requests: rate limit exceeded", "RATE_LIMITED"},
		{"model rejection", "400 model [" + mistypedCodeBuddyModel + "] service info not found", "MODEL_UNAVAILABLE"},
		{"explains a gateway error", "502 Bad Gateway 通常表示网关拿不到上游响应，可以先看上游服务是否在线。", "MISSING_RESULT"},
		{"explains a 404 with refused connections", "404 是因为路由没配好；日志里的 connection refused 是另一回事。", "MISSING_RESULT"},
		{"counts requests", "429 次请求里有一半命中了 rate limit 告警。", "MISSING_RESULT"},
		{"explains in English", "502 Bad Gateway usually means the gateway got no upstream answer.", "MISSING_RESULT"},
		{"mentions a socket error", "500 多次请求失败，日志显示 ECONNREFUSED。", "MISSING_RESULT"},
		{"rate limit wording", "429 rate limit exceeded, please retry later", "RATE_LIMITED"},
		{"rate limited bare", "429 Rate limited", "RATE_LIMITED"},
		{"quota wording", "429 quota exceeded: check your plan", "QUOTA_EXCEEDED"},
		{"overloaded wording", "529 Overloaded", "UPSTREAM_UNAVAILABLE"},
		{"model at capacity", "503 model at capacity, try again later", "UPSTREAM_UNAVAILABLE"},
		{"gateway with detail", "502 Bad Gateway: upstream returned no response", "UPSTREAM_UNAVAILABLE"},
		{"chinese refused connection", "502 连接被拒绝", "NETWORK_ERROR"},
		{"chinese refused connection with hint", "502 连接被拒绝，请检查代理设置", "NETWORK_ERROR"},
		{"chinese connect timeout", "504 连接超时", "NETWORK_ERROR"},
		{"chinese rate limit", "429 请求过于频繁，请稍后再试", "RATE_LIMITED"},
		{"chinese upstream unavailable", "503 服务暂时不可用", "UPSTREAM_UNAVAILABLE"},
		{"status line then body", "429 rate limit exceeded\nretry after 20s", "RATE_LIMITED"},
		{"explains a rate limit after punctuation", "429 rate limit，也就是短时间请求太多。", "MISSING_RESULT"},
		{"defines a status in English", "429 rate limit, which means too many requests.", "MISSING_RESULT"},
		{"retry instruction containing a definition later", "429 rate limit exceeded, please retry later, which means after a short wait.", "RATE_LIMITED"},
		// Other ways to open an explanation after the separator.
		{"explains with 即", "429 rate limit，即短时间请求太多。", "MISSING_RESULT"},
		{"explains with 表示", "429 rate limit，表示请求过多。", "MISSING_RESULT"},
		{"explains with 通常是", "429 Too Many Requests，通常是因为请求太快。", "MISSING_RESULT"},
		{"explains with that means", "429 rate limit, that means too many requests.", "MISSING_RESULT"},
		{"explains with which is", "429 rate limit, which is a throttle.", "MISSING_RESULT"},
		{"explains with because", "503 Service Unavailable, because the upstream restarted.", "MISSING_RESULT"},
		{"retry soon is not an explanation", "429 rate limit exceeded，即将重试", "RATE_LIMITED"},
		{"retry hint after a separator", "429 Too Many Requests, please retry later", "RATE_LIMITED"},
		{"explains a rate limit", "429 rate limit exceeded means the client sent too many requests.", "MISSING_RESULT"},
		{"explains a refused connection", "502 连接被拒绝通常是代理没启动。", "MISSING_RESULT"},
		{"explains an outage", "503 服务不可用一般持续几分钟。", "MISSING_RESULT"},
		{"status line only on a later line", "500 多个节点里有 3 个失败。\n502 Bad Gateway", "MISSING_RESULT"},
		// A retry hint, or a colon introducing the provider's detail, keeps a
		// status line a failure even when the detail opens like an explanation.
		{"retry hint after this is", "429 Too Many Requests: this is a rate limit error, please retry later", "RATE_LIMITED"},
		{"retry hint after 因为", "429 请求过于频繁，因为当前账号并发已达上限，请稍后重试", "RATE_LIMITED"},
		{"retry hint after 通常", "429 请求过于频繁，通常 1 分钟后恢复，请稍后重试", "RATE_LIMITED"},
		{"retry hint after usually", "503 Service Unavailable: usually temporary, please retry later", "UPSTREAM_UNAVAILABLE"},
		{"colon detail after quota", "429 quota exceeded: usually resets at 00:00 UTC", "QUOTA_EXCEEDED"},
		{"retry hint after because", "503 Service Unavailable, because the upstream restarted, try again in a minute", "UPSTREAM_UNAVAILABLE"},
		{"comma explanation without a hint", "429 请求过于频繁，因为当前账号并发已达上限。", "MISSING_RESULT"},
		{"comma usually without a hint", "503 服务不可用，一般持续几分钟。", "MISSING_RESULT"},
		// A definition reads as narration after a colon or bracket too, and
		// only an imperative retry instruction overrides an explanation.
		{"defines after a full-width colon", "429 rate limit：也就是短时间请求太多。", "MISSING_RESULT"},
		{"defines with this means after a colon", "429 Too Many Requests: this means the client sent too many requests in a short time.", "MISSING_RESULT"},
		{"defines with usually means after a colon", "503 Service Unavailable: usually means the upstream is down for maintenance.", "MISSING_RESULT"},
		{"please without a retry", "503 Service Unavailable, which means the upstream is down; please check its logs.", "MISSING_RESULT"},
		{"retry mentioned in an explanation", "429 Too Many Requests，通常是因为请求太快，稍后重试就好。", "MISSING_RESULT"},
		{"defines inside a bracket", "429 Too Many Requests（意思是请求太多）", "MISSING_RESULT"},
		{"retry advice in an explanation", "429 rate limit, which means you should retry later.", "MISSING_RESULT"},
		{"definition with a retry instruction", "429 Too Many Requests: this means you are over the limit, please try again later", "RATE_LIMITED"},
		{"definition with a Chinese retry instruction", "429 请求过于频繁：也就是并发超限，请等待一分钟后重试", "RATE_LIMITED"},
		// The 请 of 请求 / 申请 / 邀请 is a noun, not a retry instruction.
		{"请求 before 再试 after 意思是", "429 Too Many Requests，意思是请求太多需要等待后再试。", "MISSING_RESULT"},
		{"请求 before 再试 after 也就是", "429 rate limit，也就是请求次数超限后要等一会再试。", "MISSING_RESULT"},
		{"请求 before 再试 after 因为", "429 Too Many Requests，因为请求太快了要过一会再试。", "MISSING_RESULT"},
		{"请求 before 重试 after 也就是", "429 rate limit：也就是请求太多被限流后需要重试。", "MISSING_RESULT"},
		{"申请 before 重试", "429 Too Many Requests，因为申请的额度用完了要过一会重试。", "MISSING_RESULT"},
		{"请求 then a real 请重试", "429 请求过于频繁，因为请求太多，请重试", "RATE_LIMITED"},
		{"请求 then a real 请稍后再试", "429 Too Many Requests，通常是请求太快，请稍后再试", "RATE_LIMITED"},
		{"请 right before 再试", "503 服务不可用，因为上游重启，请再试一次", "UPSTREAM_UNAVAILABLE"},
		{"请 with words before 重试", "429 请求过于频繁：因为并发超限，请过一分钟重试", "RATE_LIMITED"},
		// Provider failure shapes seen from real model services.
		{"quota code after a colon", "429 Too Many Requests: insufficient_quota", "QUOTA_EXCEEDED"},
		{"envoy upstream error", "503 Service Unavailable: upstream connect error or disconnect/reset before headers. reset reason: connection failure", "UPSTREAM_UNAVAILABLE"},
		{"openai rate limit detail", "429 Too Many Requests: Rate limit reached for requests per min. Please try again in 20s.", "RATE_LIMITED"},
		{"retry-after header", "429 Too Many Requests, because the account hit its concurrency limit; Retry-After: 30", "RATE_LIMITED"},
		{"bracketed usually temporary", "503 Service Unavailable (usually temporary)", "UPSTREAM_UNAVAILABLE"},
		{"colon then because", "429 请求过于频繁：因为当前账号并发已达上限。", "RATE_LIMITED"},
		{"chinese please wait", "429 请求过于频繁，说明并发超限，请稍后再试", "RATE_LIMITED"},
		{"chinese retry instruction after 一般", "503 服务不可用，一般几分钟恢复，请重试", "UPSTREAM_UNAVAILABLE"},
		{"overloaded please wait", "529 Overloaded: the model is busy, please wait and retry", "UPSTREAM_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "codebuddy")
			script := "#!/bin/sh\ncat <<'RESULT'\n" +
				`{"type":"assistant","message":{"content":[{"type":"text","text":"` + strings.ReplaceAll(tc.text, "\n", `\n`) + `"}]}}` + "\n" +
				`{"type":"result","subtype":"error_during_execution","is_error":true,"result":""}` + "\nRESULT\n"
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
			_, _, err := runAssistantCLI(context.Background(), assistantCLIRequest{Prompt: "Reply with OK.", SessionRoot: dir}, domain.User{ID: 1, CodeBuddyAPIKey: "test-private-key"}, nil)
			if err == nil {
				t.Fatal("empty result was accepted")
			}
			if failure := classifyAssistantFailureText(domain.AssistantFailure{}, err, err.Error()); failure.Code != tc.want {
				t.Fatalf("code=%s want %s message=%q err=%v", failure.Code, tc.want, failure.Message, err)
			}
		})
	}
}

func TestTestCodeBuddyConnectionNamesInvalidModel(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "codebuddy")
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do case \"$a\" in --help) echo 'Available models:'; echo '  deepseek-v4.1-flash'; exit 0;; esac; done\n" +
		"cat <<'RESULT'\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"400 model [` + mistypedCodeBuddyModel + `] service info not found"}]}}` + "\n" +
		`{"type":"result","subtype":"error_during_execution","is_error":true,"result":""}` + "\nRESULT\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	result := probeCodeBuddyConnectionWithModel(context.Background(), "ioa", "test-private-key", mistypedCodeBuddyModel)
	if result.Connected || result.Error == "" {
		t.Fatalf("mistyped model reported as connected: %+v", result)
	}
	if !strings.Contains(result.Error, "CodeBuddy 无法使用模型 "+mistypedCodeBuddyModel) || strings.Contains(result.Error, "未返回完整回答") {
		t.Fatalf("error %q does not name the model", result.Error)
	}
}

func TestTestCodeBuddyConnectionNamesProviderFailureLines(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"429 Too Many Requests", "模型服务请求过于频繁（429）"},
		{"429 rate limit exceeded, please retry later", "模型服务请求过于频繁（429）"},
		{"502 Bad Gateway: upstream returned no response", "CodeBuddy 模型服务暂时不可用"},
		{"502 连接被拒绝", "CodeBuddy CLI 无法连接模型服务"},
		{"502 Bad Gateway 通常表示网关拿不到上游响应。", "CodeBuddy 没有返回回答"},
		{"429 rate limit：也就是短时间请求太多。", "CodeBuddy 没有返回回答"},
		{"429 Too Many Requests: insufficient_quota", "模型服务额度不足"},
		{"503 Service Unavailable: upstream connect error", "CodeBuddy 模型服务暂时不可用"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "codebuddy")
			script := "#!/bin/sh\ncat <<'RESULT'\n" +
				`{"type":"assistant","message":{"content":[{"type":"text","text":"` + tc.text + `"}]}}` + "\n" +
				`{"type":"result","subtype":"error_during_execution","is_error":true,"result":""}` + "\nRESULT\n"
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
			result := probeCodeBuddyConnectionWithModel(context.Background(), "ioa", "test-private-key", "manual-model")
			if result.Connected || !strings.Contains(result.Error, tc.want) {
				t.Fatalf("error %q, want %q", result.Error, tc.want)
			}
		})
	}
}

func TestReadCodeBuddyModelsKeepsOutputWhenChildHoldsStdout(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "codebuddy")
	script := "#!/bin/sh\n" +
		"sleep 2 &\n" +
		"echo 'Currently supported: (fixture-model)'\n" +
		"exit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	started := time.Now()
	models, err := readCodeBuddyModels(context.Background(), "ioa", "", 5*time.Second)
	if err != nil {
		t.Fatalf("models=%v err=%v", models, err)
	}
	if len(models) != 1 || models[0] != "fixture-model" {
		t.Fatalf("models=%v", models)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("helper child held the call for %v", elapsed)
	}
}
