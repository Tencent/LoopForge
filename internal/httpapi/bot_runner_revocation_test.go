package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/tracker"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBotRunnerRevocationDuringGeneration(t *testing.T) {
	for _, change := range []string{"unbind", "disable", "readonly"} {
		t.Run(change, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			bot.WriteApproval = domain.BotWriteAuto
			if err := s.SaveNotificationBot(bot, ""); err != nil {
				t.Fatal(err)
			}
			h.api = New(s, h.engine, tracker.NewService(), "", "")
			h.deps.api = h.api
			before := len(s.Issues())
			gatewayDenied := false
			h.generate = func(ctx context.Context, _ string, user domain.User) (string, error) {
				session := botTestToolSession(t, user.ID)
				switch change {
				case "unbind":
					binding, err := s.BotUserBinding(bot.IdentityScope(), "new-wecom-user")
					if err != nil {
						t.Fatal(err)
					}
					if err = s.RevokeBotUserBinding(binding.ID, user.ID, time.Now()); err != nil {
						t.Fatal(err)
					}
				case "disable":
					changed := bot
					changed.Enabled = false
					if err := s.SaveNotificationBot(changed, ""); err != nil {
						t.Fatal(err)
					}
				case "readonly":
					changed := bot
					changed.WriteApproval = domain.BotWriteReadOnly
					if err := s.SaveNotificationBot(changed, ""); err != nil {
						t.Fatal(err)
					}
				}
				result, err := (&agentToolGateway{deps: h.deps}).callTool(ctx, session, json.RawMessage(`{"name":"agentflow__issues_save","arguments":{"body":{"projectId":"p","title":"must not write"}}}`))
				gatewayDenied = err != nil || result["isError"] == true
				body := json.RawMessage(`{"projectId":"p","title":"must not save draft"}`)
				session.commitFinal(AgentTerminalResult{Kind: AgentTerminalAssistant, Assistant: &assistantReply{Message: "obsolete answer", Drafts: []assistantDraft{{Tool: "issues_save", Body: body}}}})
				return "obsolete answer", nil
			}
			reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{ID: "revoked", SenderID: "new-wecom-user", Content: "创建需求"})
			if err != nil || !gatewayDenied || len(s.Issues()) != before || strings.Contains(reply, "obsolete answer") {
				t.Fatalf("denied=%v issues=%d/%d reply=%q err=%v", gatewayDenied, len(s.Issues()), before, reply, err)
			}
		})
	}
}

func TestBotRunnerClarifyRejectsRevokedResult(t *testing.T) {
	h, stream, bot, issue, source := botClarifyExecutionFixture(t)
	before, _ := h.repo.Issue(issue.ID)
	stream.clarifyRun = func(context.Context, domain.Issue, chatClarifyRequest, func(string, any)) (any, string, map[string]any, error) {
		binding, err := h.repo.BotUserBinding(bot.IdentityScope(), source.SenderID)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.repo.RevokeBotUserBinding(binding.ID, source.UserID, time.Now()); err != nil {
			t.Fatal(err)
		}
		return map[string]any{"summary": "revoked summary", "ready": true}, `{"summary":"revoked summary","ready":true}`, nil, nil
	}
	job, err := stream.startClarifyJob(issue, chatClarifyRequest{ProjectID: "p", ActorUserID: source.UserID, Model: bot.Model}, clarifyJobOptions{BotExecution: source})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.done:
	case <-time.After(4 * time.Second):
		t.Fatal("job not finished")
	}
	after, _ := h.repo.Issue(issue.ID)
	if job.err == "" || after.Clarification.Summary == "revoked summary" || after.Title != before.Title {
		t.Fatalf("job error=%q summary=%q", job.err, after.Clarification.Summary)
	}
}

func TestBotRunnerClassificationDoesNotAttributeRevokedSpeaker(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	user, _ := s.User(43)
	sess, err := s.CreateBotClarifySession(domain.BotClarifySession{ConfigID: bot.ID, ProjectID: "p", ConversationID: "group", ChatType: "group", IssueID: "classify-issue", StarterUserID: 42, StarterSender: "bound-member", Status: domain.BotClarifyAsking, Questions: []domain.BotClarifyQuestion{{N: 1, ID: "q1", Question: "验收方式？"}, {N: 2, ID: "q2", Question: "范围？"}}})
	if err != nil {
		t.Fatal(err)
	}
	h.clarifyClassify = func(context.Context, domain.User, string) (string, error) {
		binding, err := s.BotUserBinding(bot.IdentityScope(), "new-wecom-user")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RevokeBotUserBinding(binding.ID, 43, time.Now()); err != nil {
			t.Fatal(err)
		}
		return `{"question":1,"confidence":1}`, nil
	}
	reply, handled := h.botClarifyInSession(t.Context(), bot, domain.BotConversation{}, domain.BotInteraction{SenderID: "new-wecom-user"}, user, sess, "接口测试覆盖登录", " ")
	after, err := s.BotClarifySession(sess.ID)
	if err != nil || !handled || !strings.Contains(reply, "变化") || len(after.Questions[0].Answers) != 0 {
		t.Fatalf("handled=%v reply=%q session=%+v err=%v", handled, reply, after, err)
	}
}

func TestBotRunnerDraftBatchStopsAfterRevocation(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	bot.WriteApproval = domain.BotWriteAuto
	if err := s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	api := New(s, h.engine, tracker.NewService(), "", "")
	writes := 0
	h.api = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.ServeHTTP(w, r)
		if r.Method == http.MethodPut && r.URL.Path == "/api/issues" {
			writes++
			if writes == 1 {
				binding, err := s.BotUserBinding(bot.IdentityScope(), "new-wecom-user")
				if err != nil {
					t.Fatal(err)
				}
				if err := s.RevokeBotUserBinding(binding.ID, 43, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
	h.deps.api = h.api
	h.generate = func(context.Context, string, domain.User) (string, error) {
		session := botTestToolSession(t, 43)
		session.commitFinal(AgentTerminalResult{Kind: AgentTerminalAssistant, Assistant: &assistantReply{Message: "batch", Drafts: []assistantDraft{{Tool: "issues_save", Body: json.RawMessage(`{"projectId":"p","title":"first"}`)}, {Tool: "issues_save", Body: json.RawMessage(`{"projectId":"p","title":"second"}`)}}}})
		return "", nil
	}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "创建两条需求"})
	if err != nil || writes != 1 || len(s.Issues()) != 1 || !strings.Contains(reply, "变化") {
		t.Fatalf("writes=%d issues=%d reply=%q err=%v", writes, len(s.Issues()), reply, err)
	}
}

func TestBotRunnerCancellationDropsLateDraft(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	bot.WriteApproval = domain.BotWriteAuto
	if err := s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	h.api = New(s, h.engine, tracker.NewService(), "", "")
	h.deps.api = h.api
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.generate = func(context.Context, string, domain.User) (string, error) {
		cancel()
		botTestToolSession(t, 43).commitFinal(AgentTerminalResult{Kind: AgentTerminalAssistant, Assistant: &assistantReply{Message: "late", Drafts: []assistantDraft{{Tool: "issues_save", Body: json.RawMessage(`{"projectId":"p","title":"late write"}`)}}}})
		return "late", nil
	}
	reply, err := h.generateBotReply(ctx, bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "创建需求"})
	if err != context.Canceled || len(s.Issues()) != 0 || reply != "" {
		t.Fatalf("reply=%q issues=%d err=%v", reply, len(s.Issues()), err)
	}
}
