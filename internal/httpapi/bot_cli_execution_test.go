package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBotCLIExecutionRemote(t *testing.T)             { testBotCLIExecution(t, false) }
func TestBotCLIExecutionRetainsNativeRetry(t *testing.T) { testBotCLIExecution(t, true) }

func testBotCLIExecution(t *testing.T, retry bool, terminal ...bool) {
	t.Helper()
	h, user, machine := botLoginFixture(t)
	plan, err := resolveBotExecutionPlan(h.repo, user, "workbench", "codex:fixture-model")
	if err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	conn := testRunnerConn(machine.ID)
	registerTestConn(h.runnerControls, conn)
	t.Cleanup(conn.close)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	origin := botCLIOrigin{ConfigID: "cfg", ProjectID: "workbench", ConversationID: "chat", BotSessionID: "bot-session", InteractionID: "turn"}
	execution, err := h.newBotCLIExecution(ctx, plan, origin, nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	type outcome struct {
		raw, native string
		err         error
	}
	done := make(chan outcome, 1)
	callCtx, stopModel := context.WithCancel(ctx)
	defer stopModel()
	committed := len(terminal) > 0 && terminal[0]
	if committed {
		execution.session.CancelModel = stopModel
	}
	go func() {
		raw, native, err := execution.Run(callCtx, assistantCLIRequest{Prompt: "respond", Native: true}, user, nil)
		if err == nil && retry {
			raw, native, err = execution.Run(ctx, assistantCLIRequest{Prompt: "submit", Native: true, Resume: true}, user, nil)
		}
		done <- outcome{raw, native, err}
	}()
	starts := 0
	sessionKey := ""
	for {
		select {
		case out := <-done:
			if committed {
				_, states, err := h.repo.BotNativeSessions("turn")
				if err != nil || len(states) != 1 || !strings.HasSuffix(states[0], "|completed") {
					t.Fatalf("committed terminal status=%v err=%v", states, err)
				}
				return
			}
			if out.err != nil || !strings.Contains(out.raw, "remote reply") || out.native != "019a-bot-thread" {
				t.Fatalf("reply=%q native=%q err=%v", out.raw, out.native, out.err)
			}
			want := 1
			if retry {
				want = 2
			}
			if starts != want {
				t.Fatalf("starts=%d want %d", starts, want)
			}
			mapped, states, err := h.repo.BotNativeSessions("turn")
			if err != nil || len(mapped) != 1 || mapped[0].RunnerID != machine.ID || mapped[0].RunnerSessionKey != sessionKey || states[0] != "019a-bot-thread|completed" {
				t.Fatalf("mapping=%+v states=%v err=%v", mapped, states, err)
			}
			return
		case msg := <-conn.send:
			var req runtime.ConversationProcessRequest
			if msg.WorkspaceRequest == nil || json.Unmarshal(msg.WorkspaceRequest.Conversation, &req) != nil {
				t.Fatal("not a conversation request")
			}
			if !req.Transient {
				t.Error("Bot native home is not isolated from Studio")
			}
			if sessionKey == "" {
				sessionKey = req.SessionKey
			}
			if req.SessionKey != sessionKey {
				t.Error("retry changed runner session")
			}
			result := runtime.ConversationProcessResult{ID: req.ID, Root: "/runner/bot-session", PromptInputFiles: true}
			switch req.Operation {
			case "start":
				starts++
				if req.Command == nil || !req.Command.RunnerLogin || req.Command.Provider != "codex" {
					t.Error("start did not request Codex login")
				}
				mapped, _, err := h.repo.BotNativeSessions("turn")
				if err != nil || len(mapped) != 1 || mapped[0].RunnerSessionKey != sessionKey {
					t.Error("CLI started without durable mapping")
				}
			case "poll":
				if committed {
					execution.session.commitFinal(AgentTerminalResult{Kind: AgentTerminalReport, Report: &domain.AINotificationContent{Body: "done"}})
				}
				for _, line := range []string{
					`{"id":1,"result":{"userAgent":"fixture"}}`,
					`{"id":2,"result":{"thread":{"id":"019a-bot-thread"}}}`,
					`{"id":3,"result":{"turn":{"id":"turn1","status":"inProgress"}}}`,
					`{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"a1","text":"remote reply"}}}`,
					`{"method":"turn/completed","params":{"turn":{"id":"turn1","status":"completed"}}}`,
				} {
					result.Events = append(result.Events, domain.TelemetryEvent{Name: "process.stdout", Message: line})
				}
				result.Done = true
				result.Sequence = 5
			case "stop":
				result.Done = true
			case "discard":
				t.Error("native home discarded before retention")
			}
			raw, _ := json.Marshal(result)
			h.runnerControls.resolveWorkspace(conn, msg.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestBotCLIExecutionMappingFailureStopsLaunch(t *testing.T) {
	h, user, _ := botLoginFixture(t)
	plan, err := resolveBotExecutionPlan(h.repo, user, "workbench", "codex:fixture-model")
	if err != nil {
		t.Fatal(err)
	}
	execution, err := h.newBotCLIExecution(t.Context(), plan, botCLIOrigin{ConfigID: "cfg", ProjectID: "workbench", InteractionID: "failed"}, nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer execution.Close()
	failed := &failingNativeStore{}
	execution.tracker.store = failed
	_, _, err = execution.Run(t.Context(), assistantCLIRequest{Prompt: "must not launch", Native: true}, user, nil)
	if err == nil || !strings.Contains(err.Error(), "本轮未启动") || failed.started != 1 {
		t.Fatalf("mapping failure=%v starts=%d", err, failed.started)
	}
}

func TestBotCLIExecutionActorIsolation(t *testing.T) {
	h, first, machine := botLoginFixture(t)
	second := domain.User{ID: first.ID + 1, LoginName: "second-bot-member"}
	if err := h.repo.PutUser(second); err != nil {
		t.Fatal(err)
	}
	project, _ := h.repo.Project("workbench")
	project.Members = []domain.ProjectMember{{UserID: second.ID, Role: "member"}}
	if err := h.repo.PutProject(project); err != nil {
		t.Fatal(err)
	}
	secondMachine := machine
	secondMachine.ID = "second-runner"
	secondMachine.OwnerUserID = second.ID
	if err := h.repo.PutRunner(secondMachine); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SetDefaultRunner(second.ID, secondMachine.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, actor := range []domain.User{first, second} {
		plan, err := resolveBotExecutionPlan(h.repo, actor, "workbench", "codex:fixture-model")
		if err != nil {
			t.Fatal(err)
		}
		origin := botCLIOrigin{ConfigID: "cfg", ProjectID: "workbench", InteractionID: actor.LoginName}
		execution, err := h.newBotCLIExecution(t.Context(), plan, origin, nil, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer execution.Close()
		wrong := actor
		wrong.ID += 100
		if _, _, err := execution.Run(t.Context(), assistantCLIRequest{Native: true}, wrong, nil); err == nil {
			t.Fatal("wrong actor accepted")
		}
		mapped, _, _ := h.repo.BotNativeSessions(actor.LoginName)
		if len(mapped) != 0 {
			t.Fatal("wrong actor created a native mapping")
		}
		// No control channel: the genuine caller is tracked, but cannot launch.
		if _, _, err := execution.Run(t.Context(), assistantCLIRequest{Native: true}, actor, nil); err == nil {
			t.Fatal("launched without runner control")
		}
		mapped, _, err = h.repo.BotNativeSessions(actor.LoginName)
		if err != nil || len(mapped) != 1 || mapped[0].UserID != actor.ID || mapped[0].RunnerID != plan.RunnerID {
			t.Fatalf("actor mapping=%+v err=%v", mapped, err)
		}
		keys = append(keys, mapped[0].RunnerSessionKey)
	}
	if keys[0] == "" || keys[0] == keys[1] {
		t.Fatal("members share a native home")
	}
}

func TestBotCLIExecutionKeepsStudioToolsClosed(t *testing.T) {
	for _, mode := range []assistantExecMode{assistantReadOnlyExecMode(), assistantExecModeForApproval(AssistantApprovalConfirm), assistantExecModeForApproval(AssistantApprovalAuto)} {
		h, user, _ := botLoginFixture(t)
		session, files, err := h.openAssistantToolSession(t.Context(), user, "workbench", mode, func() {})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		defer files.Cleanup()
		gateway := &agentToolGateway{deps: h.deps}
		before := gateway.toolList(t.Context(), session)
		plan, err := resolveBotExecutionPlan(h.repo, user, "workbench", "codex:fixture-model")
		if err != nil {
			t.Fatal(err)
		}
		execution, err := h.newBotCLIExecution(t.Context(), plan, botCLIOrigin{ConfigID: "cfg", ProjectID: "workbench"}, session, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer execution.Close()
		session.mu.Lock()
		session.catalog = nil
		session.mu.Unlock()
		after := gateway.toolList(t.Context(), session)
		names := func(items []map[string]any) string {
			out := []string{}
			for _, item := range items {
				out = append(out, fmt.Sprint(item["name"]))
			}
			return strings.Join(out, "\n")
		}
		if session.canOpenConversationWorkspace() || names(before) != names(after) {
			t.Fatalf("workspace=%v tools=%d->%d", session.canOpenConversationWorkspace(), len(before), len(after))
		}
	}
}

func TestBotRunnerMissingLoginStartCategory(t *testing.T) {
	err := conversationNotStarted(fmt.Errorf("执行机器上的 Codex 本机登录态不可用，请检查 Runner 账户的 CLI 登录"), false)
	reply, known := botRunnerFailureReply(err)
	if !known || !strings.Contains(reply, "登录") {
		t.Fatalf("reply=%q known=%v", reply, known)
	}
}

func TestBotCLIExecutionCloseRejectsRedirectedParent(t *testing.T) {
	h, user, _ := botLoginFixture(t)
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", t.TempDir())
	plan, err := resolveBotExecutionPlan(h.repo, user, "workbench", "codex:fixture-model")
	if err != nil {
		t.Fatal(err)
	}
	execution, err := h.newBotCLIExecution(t.Context(), plan, botCLIOrigin{ConfigID: "cfg", ProjectID: "workbench"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(execution.root)
	key := filepath.Base(execution.root)
	outside := t.TempDir()
	target := filepath.Join(outside, key)
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(target, "keep")
	if err := os.WriteFile(sentinel, []byte("other source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(parent, parent+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, parent); err != nil {
		t.Fatal(err)
	}
	execution.Close()
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "other source" {
		t.Fatalf("deleted redirected data: %q %v", data, err)
	}
}

func TestBotCLIExecutionCommittedTerminalStatus(t *testing.T) { testBotCLIExecution(t, false, true) }

func TestBotRunnerModelFailureCategories(t *testing.T) {
	for _, text := range []string{"model_not_found", "The model does not exist", "The model is not supported for this account"} {
		reply, known := botRunnerFailureReply(fmt.Errorf("%s", text))
		if !known || !strings.Contains(reply, "模型") {
			t.Errorf("%q: known=%v reply=%q", text, known, reply)
		}
	}
}
