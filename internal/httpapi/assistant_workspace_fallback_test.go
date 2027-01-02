package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"
)

func TestConversationStartsInPlatformAfterWorkspaceReclaim(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cleaned  bool
		approval string
	}{
		{name: "reclaimed workspace with assisted approval", cleaned: true, approval: AssistantApprovalAssisted},
		{name: "reclaimed workspace with manual approval", cleaned: true, approval: AssistantApprovalConfirm},
		{name: "waiting workspace that has not been reclaimed", approval: AssistantApprovalAssisted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, user, target, workspaceID := workspaceStartupFixture(t, "")
			if tc.cleaned {
				seedSavedSOPCheckpoint(t, h.repo, workspaceID, map[string]string{"notes.txt": "keep my work"})
				run, ok := h.repo.RunState(workspaceID)
				if !ok {
					t.Fatal("workspace fixture is missing")
				}
				run.WorkspaceCleanedAt = time.Now().UTC()
				if err := h.repo.PutRun(run); err != nil {
					t.Fatal(err)
				}
				// A Runner can already have restored the files while the saved
				// binding still records reclamation. If the chat starts there,
				// let it succeed so the startup-error fallback cannot mask the bug.
				transport := h.engine.WorkspaceCheckpointTransport
				h.engine.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
					if request.Operation == domain.RunnerWorkspaceOperationCheckpointStatus {
						return domain.RunnerWorkspaceResponse{Status: http.StatusOK}, nil
					}
					return transport(ctx, run, request)
				}
			}
			conversation := domain.AssistantSession{
				ID: "workspace-reclaimed", ProjectID: "workbench", WorkspaceRunID: workspaceID,
				ExecutionTarget: &target,
				Messages:        []assistantMessage{{Role: "user", Content: "旧问题"}, {Role: "assistant", Content: "旧回复"}},
			}
			if err := h.repo.PutAssistantSession(user.ID, conversation); err != nil {
				t.Fatal(err)
			}
			if err := h.repo.SetAssistantRuntimeMode(user.ID, conversation.ID, conversation.ProjectID, domain.AssistantModeWorkspace); err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var starts []string
			var catalog []byte
			fakeRunnerConnection(t, h.runnerControls, target.RunnerID, func(envelope domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
				var req runtime.ConversationProcessRequest
				if err := json.Unmarshal(envelope.Conversation, &req); err != nil {
					return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: err.Error()}
				}
				result := runtime.ConversationProcessResult{ID: req.ID, Root: req.SourceRoot}
				switch req.Operation {
				case "start":
					session, ok := agentToolSessions.get(req.Token)
					if !ok {
						return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "missing tool session"}
					}
					gateway := &agentToolGateway{deps: h.deps}
					list := gateway.handleRPC(withAgentToolToken(context.Background(), req.Token), session, agentToolRPCRequest{ID: 1, Method: "tools/list"})
					mu.Lock()
					starts = append(starts, envelope.RunID)
					catalog, _ = json.Marshal(list)
					mu.Unlock()
				case "poll":
					result.Done = true
					result.Sequence = 1
					result.Events = []domain.TelemetryEvent{{Name: "process.stdout", Message: `{"type":"result","result":"收到。"}`}}
				}
				payload, _ := json.Marshal(result)
				return domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: payload}
			})
			const question = "请保存一条 LOOP"
			body, _ := json.Marshal(assistantRequest{
				SessionID: conversation.ID, ProjectID: conversation.ProjectID, ApprovalMode: tc.approval,
				Messages: append(slices.Clone(conversation.Messages), assistantMessage{Role: "user", Content: question}),
			})
			c, response := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
			h.startGeneration(c)
			if response.Code != http.StatusAccepted {
				t.Fatalf("start generation: %d %s", response.Code, response.Body.String())
			}
			g := waitGeneration(t, h, user.ID, conversation.ID, func(g domain.AssistantGeneration) bool {
				return g.Status != "" && g.Status != "running"
			}, 30*time.Second)
			if g.Status != "completed" {
				t.Fatalf("generation failed: %s (%+v)", g.Status, g.Failure)
			}
			wantMode, wantWorkspace := domain.AssistantModeWorkspace, workspaceID
			if tc.cleaned {
				wantMode, wantWorkspace = domain.AssistantModePlatform, ""
				if g.RuntimeMode != wantMode || g.WorkspaceRunID != workspaceID {
					t.Errorf("published mode = %q, binding = %q; want platform with %q", g.RuntimeMode, g.WorkspaceRunID, workspaceID)
				}
			}
			saved, ok := h.repo.AssistantSession(user.ID, conversation.ID)
			if !ok || saved.Mode() != wantMode || saved.WorkspaceRunID != workspaceID || saved.Execution() != target {
				t.Errorf("saved mode = %q, binding = %q, target = %+v; want %q, %q, %+v", saved.Mode(), saved.WorkspaceRunID, saved.Execution(), wantMode, workspaceID, target)
			}
			if len(saved.Messages) != 4 || saved.Messages[0].Content != conversation.Messages[0].Content ||
				saved.Messages[1].Content != conversation.Messages[1].Content || saved.Messages[2].Content != question {
				t.Fatal("conversation history was not preserved")
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(starts, []string{wantWorkspace}) {
				t.Errorf("CLI starts used workspaces %q, want exactly one start with %q", starts, wantWorkspace)
			}
			if got := bytes.Contains(catalog, []byte(`"name":"agentflow__workflows_save"`)); got != (tc.cleaned && tc.approval == AssistantApprovalAssisted) {
				t.Errorf("unexpected direct LOOP save tool visibility: %t", got)
			}
			if got := bytes.Contains(catalog, []byte(`"name":"workbench_tool_schema"`)); got != tc.cleaned {
				t.Errorf("unexpected platform tool schema visibility: %t", got)
			}
		})
	}
}

func TestConversationWorkspaceStartupRecovery(t *testing.T) {
	for _, tc := range []struct {
		name          string
		startError    string
		errorCode     string
		fromHandoff   bool
		runnerVersion string
		wantFailure   string
	}{
		{name: "Docker mount failure during handoff on an older runner", startError: "docker start: invalid mount configuration", fromHandoff: true},
		{name: "CLI install timeout in saved workspace", startError: "准备 codebuddy 原生CLI失败：context deadline exceeded", errorCode: domain.WorkspaceErrorConversationSetup},
		{name: "runner upgrade required", runnerVersion: domain.RunnerVersionConversationWorkspace, wantFailure: "EXECUTION_MACHINE_UPDATE_REQUIRED"},
		{name: "shared runner process setup failure", startError: "原生工具审批需要 Python3", errorCode: domain.WorkspaceErrorConversationProcess, wantFailure: "GENERATION_FAILED"},
		{name: "runner without the conversation CLI", startError: "执行机器未安装 CLI opencode", errorCode: domain.WorkspaceErrorConversationProcess, wantFailure: "EXECUTION_MACHINE_CLI_MISSING"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, user, target, workspaceID := workspaceStartupFixture(t, tc.runnerVersion)
			const chatID = "workspace-fallback"
			const question = "请查询当前项目的需求"
			conversation := domain.AssistantSession{ID: chatID, ProjectID: "workbench", WorkspaceRunID: workspaceID, ExecutionTarget: &target}
			if !tc.fromHandoff {
				conversation.Messages = []assistantMessage{{Role: "user", Content: "旧问题"}, {Role: "assistant", Content: "旧回复"}}
			}
			if err := h.repo.PutAssistantSession(user.ID, conversation); err != nil {
				t.Fatal(err)
			}
			if !tc.fromHandoff {
				if err := h.repo.SetAssistantRuntimeMode(user.ID, chatID, conversation.ProjectID, domain.AssistantModeWorkspace); err != nil {
					t.Fatal(err)
				}
				old := assistantNativeSession{root: assistantSharedSessionRoot(chatID), checkpoint: assistantNativeCheckpoint{
					SessionID: "previous-native-session", Ready: true, MessageHashes: assistantMessageHashes(conversation.Messages),
				}}
				if err := os.MkdirAll(old.root, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := old.writeCheckpoint(); err != nil {
					t.Fatal(err)
				}
			}
			type cliStart struct {
				workspace string
				request   runtime.ConversationProcessRequest
			}
			var mu sync.Mutex
			var starts []cliStart
			fakeRunnerConnection(t, h.runnerControls, target.RunnerID, func(envelope domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
				var req runtime.ConversationProcessRequest
				if err := json.Unmarshal(envelope.Conversation, &req); err != nil {
					return domain.RunnerWorkspaceResponse{Status: 400, Error: err.Error()}
				}
				mu.Lock()
				defer mu.Unlock()
				result := runtime.ConversationProcessResult{ID: req.ID, Root: req.SourceRoot}
				switch req.Operation {
				case "start":
					starts = append(starts, cliStart{workspace: envelope.RunID, request: req})
					if envelope.RunID != "" {
						return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: tc.startError, Code: tc.errorCode}
					}
					s, ok := agentToolSessions.get(req.Token)
					if !ok {
						t.Error("platform phase has no tool session")
						break
					}
					if tc.fromHandoff && len(starts) == 1 {
						// The workspace-open tool has prepared the existing binding.
						s.requestMode(domain.AssistantModeWorkspace)
						break
					}
					gateway := &agentToolGateway{deps: h.deps}
					_, err := gateway.openConversationWorkspace(context.Background(), s, nil)
					if err == nil || err.Error() != assistantWorkspaceFallbackPrompt {
						t.Errorf("fallback phase allowed another workspace handoff: %v", err)
					}
				case "poll":
					reply := `{"type":"result","result":"已查询项目需求。"}`
					if tc.fromHandoff && len(starts) == 1 {
						reply = `{"type":"result","result":"好的。"}`
					}
					result.Done = true
					result.Sequence = 1
					result.Events = []domain.TelemetryEvent{{Name: "process.stdout", Message: reply}}
				}
				payload, _ := json.Marshal(result)
				return domain.RunnerWorkspaceResponse{Status: 200, Payload: payload}
			})
			body, _ := json.Marshal(assistantRequest{
				ProjectID: conversation.ProjectID, SessionID: chatID,
				Messages: append(conversation.Messages, assistantMessage{Role: "user", Content: question}),
			})
			c, response := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
			h.startGeneration(c)
			if response.Code != 202 {
				t.Fatalf("start generation: %d %s", response.Code, response.Body.String())
			}
			g := waitGeneration(t, h, user.ID, chatID, func(g domain.AssistantGeneration) bool {
				return g.Status != "" && g.Status != "running"
			}, 30*time.Second)
			saved, _ := h.repo.AssistantSession(user.ID, chatID)
			if tc.wantFailure != "" {
				if g.Status != "failed" || g.Failure == nil || g.Failure.Code != tc.wantFailure {
					t.Fatalf("shared startup failure was lost: %+v", g)
				}
				if saved.Mode() != domain.AssistantModeWorkspace || g.RuntimeMode == domain.AssistantModePlatform {
					t.Fatalf("shared startup failure changed the mode to %q, stream mode %q", saved.Mode(), g.RuntimeMode)
				}
				return
			}
			if g.Status != "completed" || g.RuntimeMode != domain.AssistantModePlatform || g.WorkspaceRunID != workspaceID ||
				!strings.Contains(string(g.Reply), "已查询项目需求。") {
				t.Fatalf("generation did not continue in platform mode: %+v", g)
			}
			if !slices.ContainsFunc(g.Events, func(event domain.AssistantGenerationEvent) bool {
				return bytes.Contains(event.Data, []byte(assistantWorkspaceFallbackStatus))
			}) {
				t.Fatal("missing fallback notice in the generation stream")
			}
			if saved.Mode() != domain.AssistantModePlatform || saved.WorkspaceRunID != workspaceID || saved.Execution() != target ||
				len(saved.Messages) != len(conversation.Messages)+2 || saved.Messages[len(saved.Messages)-2].Content != question {
				t.Fatalf("fallback did not preserve the conversation: %+v", saved)
			}

			mu.Lock()
			defer mu.Unlock()
			want := []string{workspaceID, ""}
			if tc.fromHandoff {
				want = append([]string{""}, want...)
			}
			if len(starts) != len(want) {
				t.Fatalf("started %d phases, want %d", len(starts), len(want))
			}
			for i, phase := range starts {
				if phase.workspace != want[i] {
					t.Fatalf("phase %d used workspace %q, want %q", i, phase.workspace, want[i])
				}
			}
			failed, fallback := starts[len(starts)-2].request, starts[len(starts)-1].request
			resume := func(req runtime.ConversationProcessRequest) string {
				args := req.Command.Argv
				if i := slices.Index(args, "--resume"); i >= 0 && i+1 < len(args) {
					return args[i+1]
				}
				return ""
			}
			if resume(failed) == "" || resume(fallback) != resume(failed) || fallback.Token == failed.Token {
				t.Fatal("fallback must resume the same CLI journal with a fresh tool token")
			}
			prompt := fallback.Command.Argv[len(fallback.Command.Argv)-1]
			if !strings.Contains(prompt, assistantWorkspaceFallbackPrompt) || strings.Contains(prompt, assistantWorkspaceSystemPrompt) {
				t.Fatal("fallback received stale workspace instructions")
			}
			if tc.fromHandoff == strings.Contains(prompt, question) {
				t.Errorf("unexpected user prompt replay with handoff=%t", tc.fromHandoff)
			}
		})
	}
}

func workspaceStartupFixture(t *testing.T, runnerVersion string) (*assistantHandlers, domain.User, domain.AssistantExecutionTarget, string) {
	t.Helper()
	h, user := workbenchFixture(t)
	h.sourceRoot = t.TempDir()
	h.engine = engine.New(h.repo, runtime.NewManager(t.TempDir()))
	h.runnerControls = quietRunnerHub()
	const workspaceID = "bound-workspace"
	const runnerID = "workspace-runner"
	if runnerVersion == "" {
		runnerVersion = domain.RunnerVersionConversationCLI
	}
	target := domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: runnerID}
	if err := h.repo.PutRunner(domain.Runner{ID: runnerID, OwnerUserID: user.ID, Status: domain.RunnerStatusOnline, RunnerVersion: runnerVersion}); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.SetRunnerSharedProjects(runnerID, user.ID, []string{"workbench"}); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID: workspaceID, Kind: domain.RunKindWorkspace, Status: "waiting",
		ExecutionContext: domain.TelemetryContext{
			ProjectID: "workbench", ExecutionMode: target.Pool, ExecutionRunnerID: runnerID, ResponsibleUserID: user.ID,
		},
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID: domain.ConversationWorkspaceWorkflowID, SandboxProfileID: "docker",
			SandboxSnapshot: &domain.RunnerSandboxSpec{Profile: domain.SandboxProfile{ID: "docker", Driver: domain.SandboxDriverDocker}},
		},
	}
	if err := h.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	h.engine.WorkspaceCheckpointTransport = func(_ context.Context, _ domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		if req.Operation == domain.RunnerWorkspaceOperationPrepare {
			return domain.RunnerWorkspaceResponse{Status: http.StatusOK}, nil
		}
		return domain.RunnerWorkspaceResponse{Status: http.StatusNotFound, Error: "no remote workspace files in fixture"}, nil
	}
	t.Cleanup(func() { waitWorkspaceCheckpointSettled(t, h.repo, workspaceID) })
	return h, user, target, workspaceID
}

func TestConversationWorkspaceImageInputFailureDoesNotTriggerFallback(t *testing.T) {
	h, user, target, workspaceID := workspaceStartupFixture(t, "")
	root := t.TempDir()
	session := &AgentToolSession{
		UserID: user.ID, ChatOwnerID: user.ID, ChatSessionID: "workspace-image", ProjectID: "workbench",
		ExecutionRunnerID: target.RunnerID, RuntimeMode: domain.AssistantModeWorkspace, workspaceRunID: workspaceID,
	}
	fakeRunnerConnection(t, h.runnerControls, target.RunnerID, func(envelope domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
		var req runtime.ConversationProcessRequest
		if err := json.Unmarshal(envelope.Conversation, &req); err != nil || req.Operation != "prepare" {
			t.Errorf("unexpected runner request while fitting attachments: %q, %v", req.Operation, err)
			return domain.RunnerWorkspaceResponse{Status: http.StatusBadRequest, Error: "unexpected operation"}
		}
		payload, _ := json.Marshal(runtime.ConversationProcessResult{Root: root})
		return domain.RunnerWorkspaceResponse{Status: http.StatusOK, Payload: payload}
	})
	input := &assistantLimitedImageInput{
		Buffer: bytes.NewBufferString("image input"), limit: 1, prompt: strings.Repeat("x", 1<<20),
	}
	command := runtime.CommandSpec{Argv: []string{"claude"}, Provider: assistantEngineClaude, Stdin: input}
	_, err := h.conversationExecutor(session, root)(t.Context(), "", command, runtime.RunCredentials{}, nil)
	if !errors.Is(err, runtime.ErrConversationNotStarted) || !strings.Contains(err.Error(), "Claude Code 输入超过限制") {
		t.Fatalf("expected the original pre-launch input failure, got %v", err)
	}
	if assistantWorkspaceStartupFailed(t.Context(), err) {
		t.Fatalf("shared image input failure triggered workspace fallback: %v", err)
	}
}
