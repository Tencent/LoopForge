package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestBotRunnerReplyRejectsDisabledCodexResult(t *testing.T) {
	for _, change := range []string{"disabled", "removed"} {
		t.Run(change, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			h.generate = func(context.Context, string, domain.User) (string, error) {
				machine, _ := s.Runner("runner-43")
				if change == "disabled" {
					machine.Runtimes[0].Status = domain.RuntimeStatusDisabled
				} else {
					machine.Runtimes = nil
				}
				if err := s.PutRunner(machine); err != nil {
					t.Fatal(err)
				}
				return "stale provider result", nil
			}
			reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查状态"})
			if err != nil || strings.Contains(reply, "stale provider result") || reply == "" {
				t.Fatalf("disabled provider result accepted: reply=%q err=%v", reply, err)
			}
		})
	}
}

func TestBotRunnerClassifierRejectsRevokedTerminalResult(t *testing.T) {
	for _, change := range []string{"login", "disabled", "readonly"} {
		t.Run(change, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			bot.WriteApproval = domain.BotWriteAuto
			if err := s.SaveNotificationBot(bot, ""); err != nil {
				t.Fatal(err)
			}
			user, _ := s.User(42)
			sess, err := s.CreateBotClarifySession(domain.BotClarifySession{ConfigID: bot.ID, ProjectID: "p", ConversationID: "group", ChatType: "group", IssueID: "grant-issue", StarterUserID: 42, StarterSender: "bound-member", Status: domain.BotClarifyAsking, Questions: []domain.BotClarifyQuestion{{N: 1, ID: "q1", Question: "验收方式？"}, {N: 2, ID: "q2", Question: "范围？"}}})
			if err != nil {
				t.Fatal(err)
			}
			h.runnerControls = quietRunnerHub()
			conn := testRunnerConn("runner-42")
			registerTestConn(h.runnerControls, conn)
			t.Cleanup(conn.close)
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			type outcome struct {
				reply   string
				handled bool
			}
			done := make(chan outcome, 1)
			go func() {
				reply, handled := h.botClarifyInSession(ctx, bot, domain.BotConversation{}, domain.BotInteraction{SenderID: "bound-member"}, user, sess, "用接口测试验收", " ")
				done <- outcome{reply, handled}
			}()
			polled := false
			for {
				select {
				case out := <-done:
					after, err := s.BotClarifySession(sess.ID)
					if err != nil || !polled || !out.handled || len(after.Questions[0].Answers) != 0 || len(after.Pending) != 0 || len(after.General) != 0 {
						t.Fatalf("revoked classification persisted: change=%s polled=%v reply=%q session=%+v err=%v", change, polled, out.reply, after, err)
					}
					return
				case msg := <-conn.send:
					var req runtime.ConversationProcessRequest
					if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
						t.Fatal("not a conversation request")
					}
					result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/classifier", PromptInputFiles: true}
					if req.Operation == "poll" {
						polled = true
						switch change {
						case "login":
							if err := s.SetRunnerRuntimeAuthMode("runner-42", "codex", domain.RuntimeAuthPersonal, time.Now()); err != nil {
								t.Fatal(err)
							}
						case "disabled":
							machine, _ := s.Runner("runner-42")
							machine.Runtimes[0].Status = domain.RuntimeStatusDisabled
							if err := s.PutRunner(machine); err != nil {
								t.Fatal(err)
							}
						case "readonly":
							changed := bot
							changed.WriteApproval = domain.BotWriteReadOnly
							if err := s.SaveNotificationBot(changed, ""); err != nil {
								t.Fatal(err)
							}
						}
						for _, line := range []string{`{"id":1,"result":{"userAgent":"fixture"}}`, `{"id":2,"result":{"thread":{"id":"019a-grant-classify"}}}`, `{"id":3,"result":{"turn":{"id":"t","status":"inProgress"}}}`, `{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a","text":"{\"question\":1,\"confidence\":1}"}}}`, `{"method":"turn/completed","params":{"turn":{"id":"t","status":"completed"}}}`} {
							result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
						}
						result.Done, result.Sequence = true, 5
					} else if req.Operation == "stop" {
						result.Done = true
					}
					payload, _ := json.Marshal(result)
					h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: payload})
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
		})
	}
}
