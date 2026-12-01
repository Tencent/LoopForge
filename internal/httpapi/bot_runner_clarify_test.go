package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func botClarifyExecutionFixture(t *testing.T) (*assistantHandlers, *streamHandlers, domain.NotificationBot, domain.Issue, *botClarifyExecution) {
	t.Helper()
	s, h, bot := botRunnerReplyFixture(t)
	stream := &streamHandlers{deps: h.deps, botActor: h.authorizeBotActor, botCLI: h.newBotCLIExecution}
	stream.jobs = newClarifyHub(stream)
	h.clarify = stream
	issue := domain.Issue{ID: "runner-clarify-issue", ProjectID: "p", Title: "Clarify this"}
	if err := s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	source := &botClarifyExecution{Origin: botCLIOrigin{ConfigID: bot.ID, ProjectID: "p", ConversationID: "chat", BotSessionID: "clarify-session", InteractionID: "round"}, SenderID: "new-wecom-user", UserID: 43}
	return h, stream, bot, issue, source
}

func TestBotRunnerClarifyActors(t *testing.T) {
	_, stream, _, issue, source := botClarifyExecutionFixture(t)
	request := chatClarifyRequest{ProjectID: "p", ActorUserID: 43, Model: "codex:fixture-model"}
	ctx := withBotClarifyExecution(t.Context(), source)
	user, plan, got, err := stream.clarificationExecution(ctx, issue, request)
	if err != nil || user.ID != 43 || plan.RunnerID != "runner-43" || got.UserID != 43 {
		t.Fatalf("starter=%d plan=%+v source=%+v err=%v", user.ID, plan, got, err)
	}
	if _, _, _, err := stream.clarificationExecution(t.Context(), issue, request); err == nil {
		t.Fatal("ordinary web clarification borrowed runner login")
	}
	request.ActorUserID = 42
	if _, _, _, err := stream.clarificationExecution(ctx, issue, request); err == nil {
		t.Fatal("request changed the original actor")
	}
}

func TestBotRunnerClarifyJobRevalidation(t *testing.T) {
	h, stream, bot, issue, source := botClarifyExecutionFixture(t)
	for i := 0; i < cap(stream.jobs.tokens); i++ {
		stream.jobs.tokens <- struct{}{}
	}
	var calls atomic.Int32
	stream.clarifyRun = func(context.Context, domain.Issue, chatClarifyRequest, func(string, any)) (any, string, map[string]any, error) {
		calls.Add(1)
		return map[string]any{"summary": "must not run", "ready": false}, "{}", nil, nil
	}
	job, err := stream.startClarifyJob(issue, chatClarifyRequest{ProjectID: "p", ActorUserID: 43, Model: bot.Model}, clarifyJobOptions{BotExecution: source})
	if err != nil {
		t.Fatal(err)
	}
	binding, err := h.repo.BotUserBinding(bot.IdentityScope(), "new-wecom-user")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.repo.RevokeBotUserBinding(binding.ID, 43, time.Now()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cap(stream.jobs.tokens); i++ {
		<-stream.jobs.tokens
	}
	select {
	case <-job.done:
	case <-time.After(4 * time.Second):
		t.Fatal("job did not finish")
	}
	if calls.Load() != 0 || job.err == "" {
		t.Fatalf("revoked job called model %d times; err=%q", calls.Load(), job.err)
	}
}

func TestBotRunnerClarifyCannotAdoptOtherJob(t *testing.T) {
	_, stream, _, issue, source := botClarifyExecutionFixture(t)
	stream.jobs.jobs[issue.ID] = &clarifyJob{done: make(chan struct{}), botExecution: source}
	other := *source
	other.UserID = 42
	other.SenderID = "bound-member"
	if _, err := stream.startClarifyJob(issue, chatClarifyRequest{ProjectID: "p", ActorUserID: 42}, clarifyJobOptions{BotExecution: &other}); err == nil {
		t.Fatal("other actor adopted a running job")
	}
	if _, err := stream.startClarifyJob(issue, chatClarifyRequest{ProjectID: "p"}, clarifyJobOptions{}); err == nil {
		t.Fatal("web request adopted Bot credentials")
	}
}

func TestBotRunnerClarifyClassifierActor(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	user, _ := s.User(42)
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn("runner-42")
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	type outcome struct {
		raw string
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		raw, err := h.runBotClarifyClassifier(ctx, bot, user, domain.BotClarifySession{ID: "classification", ConversationID: "chat"}, `{"message":"回答"}`, "bound-member")
		done <- outcome{raw, err}
	}()
	started := false
	for {
		select {
		case out := <-done:
			if out.err != nil || !started || !strings.Contains(out.raw, `"question":1`) {
				t.Fatalf("classification=%q started=%v err=%v", out.raw, started, out.err)
			}
			due, err := s.DueBotNativeCleanups(time.Now().Add(time.Hour), 10)
			if err != nil || len(due) != 1 || due[0].UserID != 42 || due[0].RunnerID != "runner-42" {
				t.Fatalf("classifier mapping=%+v err=%v", due, err)
			}
			return
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
				t.Fatal("not a conversation request")
			}
			result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/classifier", PromptInputFiles: true}
			switch req.Operation {
			case "start":
				started = true
				if !req.Command.RunnerLogin || len(req.Command.Credentials.Codex.APIKey) > 0 {
					t.Error("classifier did not use current speaker login")
				}
			case "poll":
				lines := []string{`{"id":1,"result":{"userAgent":"fixture"}}`, `{"id":2,"result":{"thread":{"id":"019a-classify"}}}`, `{"id":3,"result":{"turn":{"id":"t","status":"inProgress"}}}`, `{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a","text":"{\"question\":1}"}}}`, `{"method":"turn/completed","params":{"turn":{"id":"t","status":"completed"}}}`}
				for _, line := range lines {
					result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
				}
				result.Sequence = 5
				result.Done = true
			case "stop":
				result.Done = true
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestBotRunnerClarifyAnalysisUsesStarterRunner(t *testing.T) {
	h, stream, _, issue, source := botClarifyExecutionFixture(t)
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn("runner-43")
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	ctx, cancel := context.WithTimeout(withBotClarifyExecution(t.Context(), source), 6*time.Second)
	defer cancel()
	type outcome struct {
		parsed any
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		parsed, _, _, err := stream.executeClarify(ctx, issue, chatClarifyRequest{ProjectID: "p", ActorUserID: 43, Model: "codex:fixture-model", Message: "澄清需求"}, nil)
		done <- outcome{parsed, err}
	}()
	started := false
	for {
		select {
		case out := <-done:
			if out.err != nil || !started || out.parsed == nil {
				t.Fatalf("analysis=%v started=%v err=%v", out.parsed, started, out.err)
			}
			return
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
				t.Fatal("not a conversation request")
			}
			result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/clarification", PromptInputFiles: true}
			switch req.Operation {
			case "start":
				started = true
				session, ok := agentToolSessions.get(req.Token)
				if !ok || session.UserID != 43 || session.Mode != AgentToolClarify || !req.Command.RunnerLogin {
					t.Fatal("analysis borrowed another actor or tool scope")
				}
				session.commitFinal(AgentTerminalResult{Kind: AgentTerminalClarification, Clarification: &clarifyModelResult{Summary: "未基于代码分析，需要补充验收标准", Ready: false, raw: map[string]any{"summary": "需要补充验收标准", "ready": false}}})
			case "poll":
				for _, line := range []string{`{"id":1,"result":{"userAgent":"fixture"}}`, `{"id":2,"result":{"thread":{"id":"019a-analysis"}}}`, `{"id":3,"result":{"turn":{"id":"t","status":"inProgress"}}}`, `{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a","text":"analysis complete"}}}`, `{"method":"turn/completed","params":{"turn":{"id":"t","status":"completed"}}}`} {
					result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
				}
				result.Sequence = 5
				result.Done = true
			case "stop":
				result.Done = true
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
