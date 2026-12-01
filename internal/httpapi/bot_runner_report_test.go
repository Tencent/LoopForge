package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBotRunnerReportResponsibleActor(t *testing.T) {
	for _, origin := range []string{"", "chat-origin"} {
		t.Run("origin-"+origin, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			bot.InteractionEnabled = false
			if err := s.SaveNotificationBot(bot, ""); err != nil {
				t.Fatal(err)
			}
			run := domain.Run{ID: "report-run", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 43, BotOriginID: origin}}
			calls := 0
			h.generate = func(ctx context.Context, _ string, user domain.User) (string, error) {
				calls++
				session := activeReportSession(t)
				if user.ID != 43 || session.UserID != 43 || session.RunID != run.ID {
					t.Fatal("report borrowed channel editor or recipient identity")
				}
				tools := (&agentToolGateway{deps: h.deps}).toolList(ctx, session)
				if len(tools) != 1 || tools[0]["name"] != submitNotificationReportTool {
					t.Fatal("report gained unrelated tools")
				}
				session.commitFinal(AgentTerminalResult{Kind: AgentTerminalReport, Report: &domain.AINotificationContent{Body: "responsible actor report"}})
				return "", nil
			}
			report, err := h.generateChannelSOPReport(t.Context(), notification.ReportExecution{Run: run, Bot: bot}, "codex:fixture-model", "report")
			if err != nil || report.Body != "responsible actor report" || calls != 1 {
				t.Fatalf("report=%+v calls=%d err=%v", report, calls, err)
			}
		})
	}
}

func TestBotRunnerReportContextAndFallback(t *testing.T) {
	for _, kind := range []string{"project", "disabled", "viewer", "offline", "missing-context"} {
		t.Run(kind, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			run := domain.Run{ID: "report-run", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 43}}
			switch kind {
			case "project":
				run.ExecutionContext.ProjectID = "other-project"
			case "disabled":
				bot.Enabled = false
				if err := s.SaveNotificationBot(bot, ""); err != nil {
					t.Fatal(err)
				}
			case "viewer":
				p, _ := s.Project("p")
				p.Members = []domain.ProjectMember{{UserID: 43, Role: "viewer"}}
				if err := s.PutProject(p); err != nil {
					t.Fatal(err)
				}
			case "offline":
				machine, _ := s.Runner("runner-43")
				machine.Status = domain.RunnerStatusOffline
				if err := s.PutRunner(machine); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			h.generate = func(context.Context, string, domain.User) (string, error) { calls++; return "unexpected", nil }
			var err error
			if kind == "missing-context" {
				_, err = h.generateSOPReport(t.Context(), run, "codex:fixture-model", "report")
			} else {
				_, err = h.generateChannelSOPReport(t.Context(), notification.ReportExecution{Run: run, Bot: bot}, "codex:fixture-model", "report")
			}
			if !errors.Is(err, notification.ErrReportCredentials) || calls != 0 {
				t.Fatalf("%s: calls=%d err=%v", kind, calls, err)
			}
		})
	}
}

func TestBotRunnerReportRetainsRetrySession(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn("runner-43")
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	run := domain.Run{ID: "remote-report-run", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 43}}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	type outcome struct {
		report domain.AINotificationContent
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		report, err := h.generateChannelSOPReport(ctx, notification.ReportExecution{Run: run, Bot: bot}, "codex:fixture-model", "report")
		done <- outcome{report, err}
	}()
	starts := 0
	var currentSession *AgentToolSession
	emitted, inputObserved, resumed := false, false, false
	key := ""
	for {
		select {
		case out := <-done:
			if out.err != nil || out.report.Body != "remote report" || starts != 2 || !resumed {
				t.Fatalf("report=%+v starts=%d resumed=%v err=%v", out.report, starts, resumed, out.err)
			}
			return
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
				t.Fatal("not a conversation request")
			}
			if key == "" {
				key = req.SessionKey
			}
			if key != req.SessionKey {
				t.Error("report retry changed native home")
			}
			result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/report", PromptInputFiles: true}
			switch req.Operation {
			case "start":
				starts++
				emitted = false
				inputObserved = false
				session, ok := agentToolSessions.get(req.Token)
				if !ok || session.UserID != 43 || session.Mode != AgentToolReport || !req.Command.RunnerLogin {
					t.Fatal("wrong report identity or tool scope")
				}
				currentSession = session
			case "write":
				for _, line := range strings.Split(req.Data, "\n") {
					var rpc struct{ Method string }
					if json.Unmarshal([]byte(line), &rpc) == nil && (rpc.Method == "thread/start" || rpc.Method == "thread/resume") {
						inputObserved = true
						if starts == 2 {
							resumed = rpc.Method == "thread/resume"
							if _, err := (&agentToolGateway{deps: h.deps}).callTool(ctx, currentSession, json.RawMessage(`{"name":"submit_notification_report","arguments":{"body":"remote report"}}`)); err != nil {
								t.Fatal(err)
							}
						}
					}
				}
			case "poll":
				if !emitted {
					for _, line := range []string{`{"id":1,"result":{"userAgent":"fixture"}}`, `{"id":2,"result":{"thread":{"id":"019a-report"}}}`, `{"id":3,"result":{"turn":{"id":"t","status":"inProgress"}}}`, `{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a","text":"report prepared"}}}`, `{"method":"turn/completed","params":{"turn":{"id":"t","status":"completed"}}}`} {
						result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
					}
					emitted = true
				}
				result.Sequence = 5
				result.Done = inputObserved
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

func TestBotRunnerReportRejectsRevokedResult(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	run := domain.Run{ID: "revoked-report", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 43}}
	h.generate = func(ctx context.Context, _ string, user domain.User) (string, error) {
		session := activeReportSession(t)
		session.commitFinal(AgentTerminalResult{Kind: AgentTerminalReport, Report: &domain.AINotificationContent{Body: "obsolete report"}})
		current, _ := s.NotificationBot(bot.ID)
		current.Enabled = false
		if err := s.SaveNotificationBot(current, ""); err != nil {
			t.Fatal(err)
		}
		return "", nil
	}
	report, err := h.generateChannelSOPReport(t.Context(), notification.ReportExecution{Run: run, Bot: bot}, bot.Model, "report")
	if !errors.Is(err, notification.ErrReportCredentials) || report.Body != "" {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}

func TestBotRunnerReportTimeoutRetainsCategory(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	h.generate = func(callCtx context.Context, _ string, _ domain.User) (string, error) {
		<-callCtx.Done()
		return "", callCtx.Err()
	}
	run := domain.Run{ID: "timeout-report", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 43}}
	_, err := h.generateChannelSOPReport(ctx, notification.ReportExecution{Run: run, Bot: bot}, bot.Model, "report")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout became %v", err)
	}
}
