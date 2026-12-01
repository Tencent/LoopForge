package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func botRunnerReplyFixture(t *testing.T) (*repo.Store, *assistantHandlers, domain.NotificationBot) {
	t.Helper()
	s, h, bot := botFixture(t)
	for _, id := range []int64{42, 43} {
		user, _ := s.User(id)
		user.CodeBuddyAPIKey = ""
		user.CodexAPIKey = ""
		if err := s.PutUser(user); err != nil {
			t.Fatal(err)
		}
		runner := domain.Runner{ID: fmt.Sprintf("runner-%d", id), OwnerUserID: id, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{{Provider: "codex", Status: domain.RuntimeStatusOnline, AuthMode: domain.RuntimeAuthLocal}}}
		if err := s.PutRunner(runner); err != nil {
			t.Fatal(err)
		}
		if err := s.SetDefaultRunner(id, runner.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	bot.Model = "codex:fixture-model"
	if err := s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	bot, err := s.NotificationBot(bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, h, bot
}

func TestBotRunnerReplyActorIsolation(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	h.generate = func(_ context.Context, _ string, user domain.User) (string, error) {
		return fmt.Sprintf("response for member %d", user.ID), nil
	}
	for sender, want := range map[string]string{"new-wecom-user": "response for member 43", "bound-member": "response for member 42"} {
		reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{SessionID: "bot-session"}, nil, domain.BotInteraction{SenderID: sender, Content: "检查项目状态"})
		if err != nil || reply != want {
			t.Fatalf("sender=%s reply=%q err=%v", sender, reply, err)
		}
	}
}

func TestBotRunnerReplyApprovalModes(t *testing.T) {
	for _, mode := range []string{domain.BotWriteReadOnly, domain.BotWriteConfirm, domain.BotWriteAuto} {
		t.Run(mode, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			bot.WriteApproval = mode
			if err := s.SaveNotificationBot(bot, ""); err != nil {
				t.Fatal(err)
			}
			h.api = New(s, h.engine, tracker.NewService(), "", "")
			before := len(s.Issues())
			h.generate = func(_ context.Context, _ string, user domain.User) (string, error) {
				session := botTestToolSession(t, user.ID)
				body, _ := json.Marshal(map[string]any{"projectId": "p", "title": "runner requested issue"})
				session.commitFinal(AgentTerminalResult{Kind: AgentTerminalAssistant, Assistant: &assistantReply{Message: "准备处理", Drafts: []assistantDraft{{Tool: "issues_save", Body: body}}}})
				return "", nil
			}
			reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{SessionID: "bot-session"}, nil, domain.BotInteraction{ID: "runner-turn", SenderID: "new-wecom-user", Content: "创建需求"})
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case domain.BotWriteReadOnly:
				if len(s.Issues()) != before || !strings.Contains(reply, "只读") {
					t.Fatal("read-only write escaped", reply)
				}
			case domain.BotWriteConfirm:
				if len(s.Issues()) != before || botDraftLink.FindStringSubmatch(reply) == nil {
					t.Fatal("write was not deferred", reply)
				}
			case domain.BotWriteAuto:
				if len(s.Issues()) != before+1 {
					t.Fatal("auto mode failed", reply)
				}
			}
		})
	}
}

func TestBotRunnerReplyPrerequisiteErrors(t *testing.T) {
	for _, kind := range []string{"offline", "old", "missing-cli", "revoked"} {
		t.Run(kind, func(t *testing.T) {
			s, h, bot := botRunnerReplyFixture(t)
			machine, _ := s.Runner("runner-43")
			switch kind {
			case "offline":
				machine.Status = domain.RunnerStatusOffline
			case "old":
				machine.RunnerVersion = "0.1.0"
			case "missing-cli":
				machine.Runtimes = nil
			case "revoked":
				p, _ := s.Project("p")
				p.Members = []domain.ProjectMember{}
				if err := s.PutProject(p); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.PutRunner(machine); err != nil {
				t.Fatal(err)
			}
			calls := 0
			h.generate = func(context.Context, string, domain.User) (string, error) { calls++; return "unexpected", nil }
			reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"})
			want := map[string]string{"offline": "离线", "old": "升级", "missing-cli": "CLI", "revoked": "权限"}[kind]
			if calls != 0 || !strings.Contains(reply, want) || err != nil {
				t.Fatalf("prerequisite %s: calls=%d reply=%q err=%v", kind, calls, reply, err)
			}
		})
	}
}

func TestBotRunnerReplyUncertainStart(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	calls := 0
	h.generate = func(context.Context, string, domain.User) (string, error) {
		calls++
		return "", fmt.Errorf("%w: lost start response", errAssistantExecutionUnavailable)
	}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "创建需求"})
	if calls != 1 || (err == nil && !strings.Contains(reply, "核实")) {
		t.Fatalf("uncertain start: calls=%d reply=%q err=%v", calls, reply, err)
	}
}

func TestBotRunnerReplyModelUnavailable(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	calls := 0
	h.generate = func(context.Context, string, domain.User) (string, error) {
		calls++
		return "", fmt.Errorf("model fixture-model is not available for this account")
	}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"})
	if calls != 1 || err != nil || !strings.Contains(reply, "模型") {
		t.Fatalf("unavailable model: calls=%d reply=%q err=%v", calls, reply, err)
	}
}

func TestBotRunnerReplyExpiredLogin(t *testing.T) {
	_, h, bot := botRunnerReplyFixture(t)
	calls := 0
	h.generate = func(context.Context, string, domain.User) (string, error) {
		calls++
		return "", assistantRunnerLoginError(assistantEngineCodex)
	}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"})
	if calls != 1 || err != nil || !strings.Contains(reply, "登录") {
		t.Fatalf("expired login: calls=%d reply=%q err=%v", calls, reply, err)
	}
}

func TestBotRunnerReplyRebindingStopsOldTurn(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	calls := 0
	h.generate = func(_ context.Context, _ string, user domain.User) (string, error) {
		calls++
		if calls == 1 {
			binding, err := s.BotUserBinding(bot.IdentityScope(), "new-wecom-user")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.RevokeBotUserBinding(binding.ID, 43, time.Now()); err != nil {
				t.Fatal(err)
			}
			now := time.Now().Add(2 * time.Minute)
			token, err := s.NewBotBindingChallenge(bot, "new-wecom-user", now, true)
			if err != nil {
				t.Fatal(err)
			}
			code, err := s.ClaimBotBindingChallenge(token, 42, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.ConfirmBotUserBinding(bot, "new-wecom-user", code, now); err != nil {
				t.Fatal(err)
			}
			return "", nil
		}
		return fmt.Sprintf("new response for %d", user.ID), nil
	}
	item := domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, item)
	if err != nil || calls != 1 || !strings.Contains(reply, "变化") {
		t.Fatalf("old turn: %d %q %v", calls, reply, err)
	}
	reply, err = h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, item)
	if err != nil || reply != "new response for 42" {
		t.Fatalf("new binding: %q %v", reply, err)
	}
}

func TestBotRunnerReplyRemoteActor(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn("runner-43")
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	type outcome struct {
		reply string
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		reply, err := h.generateBotReply(ctx, bot, domain.BotConversation{ID: "chat", SessionID: "bot-session"}, nil, domain.BotInteraction{ID: "remote-reply", SenderID: "new-wecom-user", Content: "检查项目状态"})
		done <- outcome{reply, err}
	}()
	starts := 0
	emitted, modelSent := false, false
	for {
		select {
		case out := <-done:
			if out.err != nil || out.reply != "remote channel response" || starts != 1 || !modelSent {
				t.Fatalf("reply=%q starts=%d modelSent=%v err=%v", out.reply, starts, modelSent, out.err)
			}
			mapped, _, err := s.BotNativeSessions("remote-reply")
			if err != nil || len(mapped) != 1 || mapped[0].UserID != 43 || mapped[0].RunnerID != "runner-43" {
				t.Fatalf("actor mapping=%+v err=%v", mapped, err)
			}
			return
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
				t.Fatal("not a conversation request")
			}
			result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/channel-session", PromptInputFiles: true}
			switch req.Operation {
			case "start":
				starts++
				session, ok := agentToolSessions.get(req.Token)
				if !ok || session.UserID != 43 || session.ProjectID != "p" || !req.Command.RunnerLogin {
					t.Error("CLI or tools borrowed editor identity")
				}
			case "write":
				for _, line := range strings.Split(req.Data, "\n") {
					var rpc struct {
						Method string
						Params struct{ Model string }
					}
					if json.Unmarshal([]byte(line), &rpc) == nil && rpc.Method == "thread/start" {
						modelSent = true
						if rpc.Params.Model != "fixture-model" {
							t.Errorf("changed configured model to %q", rpc.Params.Model)
						}
					}
				}
			case "poll":
				if !emitted {
					for _, line := range []string{
						`{"id":1,"result":{"userAgent":"fixture"}}`,
						`{"id":2,"result":{"thread":{"id":"019a-channel-thread"}}}`,
						`{"id":3,"result":{"turn":{"id":"turn1","status":"inProgress"}}}`,
						`{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a1","text":"remote channel response"}}}`,
						`{"method":"turn/completed","params":{"turn":{"id":"turn1","status":"completed"}}}`,
					} {
						result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
					}
					emitted = true
				}
				result.Sequence = 5
				result.Done = modelSent
			case "stop":
				result.Done = true
			case "discard":
				t.Error("channel session prematurely removed")
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestBotRunnerReplyStopsAfterPolicyChange(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	calls := 0
	h.generate = func(context.Context, string, domain.User) (string, error) {
		calls++
		changed := bot
		changed.WriteApproval = domain.BotWriteReadOnly
		if err := s.SaveNotificationBot(changed, ""); err != nil {
			t.Fatal(err)
		}
		return "", nil
	}
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"})
	if err != nil || calls != 1 || !strings.Contains(reply, "变化") {
		t.Fatalf("stale policy: calls=%d reply=%q err=%v", calls, reply, err)
	}
}

func TestBotRunnerReplyRejectsProjectMismatch(t *testing.T) {
	s, h, bot := botRunnerReplyFixture(t)
	if err := s.PutProject(domain.Project{ID: "bot-other-project", OwnerID: 42, Members: []domain.ProjectMember{{UserID: 43, Role: "member"}}}); err != nil {
		t.Fatal(err)
	}
	// Saved Bot projects are immutable. An internal caller still must not use
	// another permitted project as the execution scope of the saved channel.
	bot.ProjectID = "bot-other-project"
	calls := 0
	h.generate = func(context.Context, string, domain.User) (string, error) { calls++; return "unexpected", nil }
	reply, err := h.generateBotReply(t.Context(), bot, domain.BotConversation{}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "检查项目状态"})
	if err != nil || calls != 0 || !strings.Contains(reply, "权限") {
		t.Fatalf("wrong project: calls=%d reply=%q err=%v", calls, reply, err)
	}
}
