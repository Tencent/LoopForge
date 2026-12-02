package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestPrepareAssistantGrokInvocationIsPersonalTextOnlyAndResumable(t *testing.T) {
	opts := assistantEngineInvocationOpts{
		Prompt: "What is 2+2?", SystemPrompt: "You are LoopForge chat.", Model: "grok-4.7",
		SessionID: "chat-session-123", RunnerLogin: true,
	}
	inv, err := prepareAssistantGrokInvocation(opts)
	if err != nil {
		t.Fatal(err)
	}
	if inv.command.Provider != "grok" || len(inv.command.Argv) != 1 || inv.command.Argv[0] != "grok" {
		t.Fatalf("command=%+v", inv.command)
	}
	if inv.command.GrokText == nil || inv.command.GrokText.Model != "grok-4.7" || inv.command.GrokText.SessionID != assistantClaudeSessionID(opts.SessionID) || inv.command.GrokText.Resume || inv.command.GrokText.SystemPrompt != opts.SystemPrompt {
		t.Fatalf("native Grok metadata=%+v", inv.command.GrokText)
	}
	prompt, err := io.ReadAll(inv.command.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if string(prompt) != opts.Prompt {
		t.Fatalf("system instructions must stay out of the user prompt: %q", prompt)
	}
	opts.Resume = true
	inv, err = prepareAssistantGrokInvocation(opts)
	if err != nil {
		t.Fatal(err)
	}
	if inv.command.GrokText == nil || !inv.command.GrokText.Resume || inv.command.GrokText.SessionID != assistantClaudeSessionID(opts.SessionID) {
		t.Fatalf("resume metadata=%+v", inv.command.GrokText)
	}
	prompt, err = io.ReadAll(inv.command.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(prompt), opts.SystemPrompt) || string(prompt) != opts.Prompt || inv.command.GrokText.SystemPrompt != opts.SystemPrompt {
		t.Fatalf("resume should send only the new user prompt: %q", prompt)
	}
}

func TestPrepareAssistantGrokInvocationRejectsUnsupportedModes(t *testing.T) {
	base := assistantEngineInvocationOpts{Prompt: "hello", Model: "grok-4.7", SessionID: "chat", RunnerLogin: true}
	cases := []struct {
		name   string
		mutate func(*assistantEngineInvocationOpts)
	}{
		{"personal key", func(o *assistantEngineInvocationOpts) { o.RunnerLogin = false }},
		{"images", func(o *assistantEngineInvocationOpts) { o.ImagePaths = []string{"/tmp/image.png"} }},
		{"review only", func(o *assistantEngineInvocationOpts) { o.ReviewOnly = true }},
		{"report only", func(o *assistantEngineInvocationOpts) { o.ReportOnly = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := base
			tc.mutate(&opts)
			if _, err := prepareAssistantGrokInvocation(opts); err == nil {
				t.Fatal("unsupported Grok mode accepted")
			}
		})
	}
}

var _ runtime.GrokTextExecution

func TestAssistantTurnGrokRequiresPersonalRunnerLogin(t *testing.T) {
	h, owner := workbenchFixture(t)
	if _, model, refusal := h.assistantTurnUser(owner, "grok:grok-4.7", false); refusal == "" || model != "" {
		t.Fatalf("Grok without Runner OAuth accepted model=%q refusal=%q", model, refusal)
	}
	if _, model, refusal := h.assistantTurnUser(owner, "grok:grok-4.7", true); refusal != "" || model != "grok:grok-4.7" {
		t.Fatalf("Grok with Runner OAuth model=%q refusal=%q", model, refusal)
	}
}

func TestExecuteGrokTextConversationUsesTypedOwnerRunnerAndPolls(t *testing.T) {
	h, owner := workbenchFixture(t)
	runner := domain.Runner{
		ID: "grok-chat-runner", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline,
		RunnerVersion: domain.RunnerVersionCLISettings,
		Runtimes:      []domain.RunnerRuntime{{Provider: "grok", Status: domain.RuntimeStatusDisabled, AuthMode: domain.RuntimeAuthLocal, Capabilities: []string{domain.RuntimeCapabilityGrokText}}},
	}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	hub := quietRunnerHub()
	conn := testRunnerConn(runner.ID)
	registerTestConn(hub, conn)
	t.Cleanup(conn.close)
	h.runnerControls = hub
	s := &AgentToolSession{UserID: owner.ID, ChatOwnerID: owner.ID, ChatSessionID: "grok-chat-session", ExecutionRunnerID: runner.ID, RuntimeMode: domain.AssistantModePlatform, runnerLogin: true}
	sessionID := assistantClaudeSessionID("afsession")
	command := runtime.CommandSpec{Provider: "grok", Argv: []string{"grok"}, Stdin: strings.NewReader("hello grok"), GrokText: &runtime.GrokTextExecution{Model: "grok-4.7", SessionID: sessionID, SystemPrompt: "system policy"}}
	var events []domain.TelemetryEvent
	done := make(chan error, 1)
	root := t.TempDir()
	go func() {
		_, err := h.conversationExecutor(s, root)(t.Context(), "", command, runtime.RunCredentials{}, func(e domain.TelemetryEvent) { events = append(events, e) })
		done <- err
	}()
	answer := func(response domain.RunnerWorkspaceResponse) domain.RunnerWorkspaceRequest {
		t.Helper()
		select {
		case message := <-conn.send:
			if message.Type != "workspace.request" || message.WorkspaceRequest == nil {
				t.Fatalf("unexpected runner message: %+v", message)
			}
			hub.resolveWorkspace(conn, message.RequestID, response)
			return *message.WorkspaceRequest
		case err := <-done:
			t.Fatalf("Grok executor failed before RPC response: %v", err)
		case <-time.After(3 * time.Second):
			t.Fatal("Grok executor did not dispatch Runner request")
		}
		return domain.RunnerWorkspaceRequest{}
	}
	// Typed Grok uses no generic conversation assets or tool relay.
	// The first RPC must be the typed start, not a generic prepare.
	var startMessage runnerControlMessage
	select {
	case startMessage = <-conn.send:
	case err := <-done:
		t.Fatalf("Grok executor failed before start request: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("Grok start request was not dispatched")
	}
	if startMessage.Type != "workspace.request" || startMessage.WorkspaceRequest == nil {
		t.Fatalf("unexpected start message: %+v", startMessage)
	}
	startRequest := *startMessage.WorkspaceRequest
	var start runtime.ConversationProcessRequest
	if err := json.Unmarshal(startRequest.Conversation, &start); err != nil {
		t.Fatal(err)
	}
	startPayload, _ := json.Marshal(runtime.ConversationProcessResult{ID: start.ID})
	hub.resolveWorkspace(conn, startMessage.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: startPayload})
	if start.Operation != "start" || start.Command != nil || start.GrokText == nil || start.GrokText.Model != "grok-4.7" || start.GrokText.SessionID != sessionID || start.GrokText.Prompt != "hello grok" || start.GrokText.SystemPrompt != "system policy" || start.GrokText.Resume || start.Gateway != "" || start.Token != "" {
		t.Fatalf("unsafe or incomplete Grok start request: %+v", start)
	}
	stream := &runtime.ClaudeStream{}
	lines := append(stream.Init(sessionID, "grok-4.7"), stream.Text("answer")...)
	lines = append(lines, stream.Result("answer", false)...)
	telemetry := make([]domain.TelemetryEvent, 0, len(lines))
	for _, line := range lines {
		telemetry = append(telemetry, domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: line})
	}
	payload, _ := json.Marshal(runtime.ConversationProcessResult{ID: "grok-process-id", Events: telemetry, Sequence: int64(len(telemetry)), Done: true})
	pollRequest := answer(domain.RunnerWorkspaceResponse{Status: 200, Payload: payload})
	var poll runtime.ConversationProcessRequest
	if err := json.Unmarshal(pollRequest.Conversation, &poll); err != nil {
		t.Fatal(err)
	}
	if poll.Operation != "poll" || poll.ID != start.ID || poll.SessionKey != start.SessionKey || poll.After != 0 {
		t.Fatalf("poll request=%+v", poll)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(events) != len(telemetry) {
		t.Fatalf("received %d events, want %d", len(events), len(telemetry))
	}
}

func TestHasGrokTextRunnerRequiresOwnedOnlineRunnerAndCapability(t *testing.T) {
	h, owner := workbenchFixture(t)
	makeRunner := func(id string, ownerID int64, status, capability string) domain.Runner {
		return domain.Runner{ID: id, OwnerUserID: ownerID, Status: status, RunnerVersion: domain.RunnerVersionCLISettings,
			Runtimes: []domain.RunnerRuntime{{Provider: "grok", AuthMode: domain.RuntimeAuthLocal, Capabilities: []string{capability}}}}
	}
	for _, row := range []domain.Runner{
		makeRunner("grok-owner", owner.ID, domain.RunnerStatusOnline, domain.RuntimeCapabilityGrokText),
		makeRunner("grok-offline", owner.ID, domain.RunnerStatusOffline, domain.RuntimeCapabilityGrokText),
		makeRunner("grok-no-cap", owner.ID, domain.RunnerStatusOnline, domain.RuntimeCapabilityGrokAccountProbe),
	} {
		if err := h.repo.PutRunner(row); err != nil {
			t.Fatal(err)
		}
	}
	if !h.hasGrokTextRunner(owner.ID) {
		t.Fatal("owner's online Grok text Runner not detected")
	}
	if h.hasGrokTextRunner(owner.ID + 1) {
		t.Fatal("Runner belonging to another user leaked")
	}
}

func TestRunAssistantCLIGrokUsesNativeTypedInvocationAndStreamsAnswer(t *testing.T) {
	user := domain.User{ID: 7}
	var seen runtime.GrokTextExecution
	var prompt string
	execute := func(_ context.Context, _ string, command runtime.CommandSpec, _ runtime.RunCredentials, sink runtime.EventSink) (string, error) {
		if command.Provider != "grok" || len(command.Argv) != 1 || command.Argv[0] != "grok" || command.GrokText == nil {
			t.Fatalf("runAssistantCLI created a generic Grok command: %+v", command)
		}
		seen = *command.GrokText
		data, err := io.ReadAll(command.Stdin)
		if err != nil {
			return "", err
		}
		prompt = string(data)
		stream := &runtime.ClaudeStream{}
		lines := append(stream.Init(seen.SessionID, seen.Model), stream.Text("Grok reply")...)
		lines = append(lines, stream.Result("Grok reply", false)...)
		for _, line := range lines {
			sink(domain.TelemetryEvent{Name: "process.stdout", Provider: "grok", Message: line})
		}
		return "", nil
	}
	out, session, err := runAssistantCLI(t.Context(), assistantCLIRequest{
		Prompt: "Say hello.", SystemPrompt: "You are LoopForge chat.", Model: "grok:grok-4.7", Executor: "grok",
		SessionID: "chat-session", Native: true, RunnerLogin: true, RemoteBinary: true, SessionRoot: t.TempDir(), Execute: execute,
	}, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out != "Grok reply" || session != "chat-session" || seen.Model != "grok-4.7" || seen.SessionID != assistantClaudeSessionID("chat-session") || seen.SystemPrompt != "You are LoopForge chat." || seen.Resume {
		t.Fatalf("output=%q session=%q Grok=%+v", out, session, seen)
	}
	if prompt != "Say hello." {
		t.Fatalf("Grok prompt=%q", prompt)
	}
}

func TestPrepareAssistantGrokWorkspaceUsesDistinctTypedDescriptor(t *testing.T) {
	inv, err := prepareAssistantGrokInvocation(assistantEngineInvocationOpts{Prompt: "read workspace", Model: "grok-4.7", SessionID: "chat", RunnerLogin: true, Workspace: true})
	if err != nil {
		t.Fatal(err)
	}
	if inv.command.GrokWorkspace == nil || inv.command.GrokText != nil || inv.command.Provider != "grok" {
		t.Fatal("workspace dispatch was not distinct from text-only Grok")
	}
}

func TestExecuteGrokWorkspaceUsesFrozenLOOPAndLease(t *testing.T) {
	h, owner := workbenchFixture(t)
	h.deps.engine = engine.New(h.repo, runtime.NewManager(t.TempDir()))
	runner := domain.Runner{ID: "grok-workspace-runner", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline, RunnerVersion: "99.0.0", Runtimes: []domain.RunnerRuntime{{Provider: "grok", Status: domain.RuntimeStatusDisabled, AuthMode: domain.RuntimeAuthLocal, Capabilities: []string{domain.RuntimeCapabilityGrokText, domain.RuntimeCapabilityGrokWorkspace}}}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{ID: "grok-frozen-loop", Status: "succeeded", WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID}, ExecutionContext: domain.TelemetryContext{ProjectID: "workbench", ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared}, Nodes: map[string]*domain.NodeRun{}}
	if err := h.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	hub := quietRunnerHub()
	conn := testRunnerConn(runner.ID)
	registerTestConn(hub, conn)
	t.Cleanup(conn.close)
	h.runnerControls = hub
	lease := &workspaceTurnEngine{}
	workspaceTurn := newAssistantWorkspaceTurn(lease, nil)
	t.Cleanup(func() { _ = workspaceTurn.close(context.Background()) })
	s := &AgentToolSession{UserID: owner.ID, User: owner, ProjectID: "workbench", ChatOwnerID: owner.ID, ChatSessionID: "grok-workspace-chat", ExecutionRunnerID: runner.ID, RuntimeMode: domain.AssistantModeWorkspace, runnerLogin: true, workspaceRunID: run.ID, workspaceTurn: workspaceTurn}
	command := runtime.CommandSpec{Provider: "grok", Argv: []string{"grok"}, Stdin: strings.NewReader("edit workspace"), GrokWorkspace: &runtime.GrokTextExecution{Model: "grok-4.7", SessionID: assistantClaudeSessionID("grok-workspace-chat"), SystemPrompt: "system policy"}}
	done := make(chan error, 1)
	go func() {
		_, err := h.executeGrokTextConversation(t.Context(), s, t.TempDir(), command, nil)
		done <- err
	}()
	var start runtime.ConversationProcessRequest
	select {
	case m := <-conn.send:
		r := m.WorkspaceRequest
		if r == nil || r.RunID != run.ID || r.WorkspaceRunID != "" && r.WorkspaceRunID != run.ID || r.WorkspaceLayout != domain.RunnerWorkspaceLayoutShared || r.Sandbox == nil || r.Sandbox.Profile.Driver != domain.SandboxDriverNative {
			t.Fatalf("frozen envelope missing: %+v", r)
		}
		if err := json.Unmarshal(r.Conversation, &start); err != nil {
			t.Fatal(err)
		}
		if r.Workflow != nil || r.PreparationInvocation != nil || len(r.Repositories) != 0 || r.Sandbox.Requirements != nil {
			t.Fatal("ACP received unnecessary workflow assets")
		}
		if start.GrokWorkspace == nil || start.GrokText != nil || start.Command != nil || start.Token != "" || start.Gateway != "" || start.GrokWorkspace.Prompt != "edit workspace" {
			t.Fatalf("unsafe ACP start: %+v", start)
		}
		raw, _ := json.Marshal(runtime.ConversationProcessResult{ID: start.ID})
		hub.resolveWorkspace(conn, m.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
	case err := <-done:
		t.Fatalf("dispatch failed: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no typed Runner start")
	}
	select {
	case m := <-conn.send:
		r := m.WorkspaceRequest
		var poll runtime.ConversationProcessRequest
		if r == nil || r.RunID != run.ID || json.Unmarshal(r.Conversation, &poll) != nil || poll.Operation != "poll" || poll.ID != start.ID || poll.SessionKey != start.SessionKey {
			t.Fatal("wrong scoped poll")
		}
		raw, _ := json.Marshal(runtime.ConversationProcessResult{ID: start.ID, Done: true})
		hub.resolveWorkspace(conn, m.RequestID, domain.RunnerWorkspaceResponse{Status: 200, Payload: raw})
	case err := <-done:
		t.Fatalf("poll failed: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no Runner poll")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if lease.begin != 1 || lease.prepare != 1 {
		t.Fatalf("lease calls=%d preparation=%d", lease.begin, lease.prepare)
	}
}

func TestGrokWorkspaceRejectsTextOnlyCapability(t *testing.T) {
	h, owner := workbenchFixture(t)
	r := domain.Runner{ID: "text-only-runner", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionCLISettings, Runtimes: []domain.RunnerRuntime{{Provider: "grok", AuthMode: domain.RuntimeAuthLocal, Capabilities: []string{domain.RuntimeCapabilityGrokText}}}}
	if err := h.repo.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	h.runnerControls = quietRunnerHub()
	s := &AgentToolSession{UserID: owner.ID, ChatOwnerID: owner.ID, ExecutionRunnerID: r.ID, RuntimeMode: domain.AssistantModeWorkspace, runnerLogin: true}
	command := runtime.CommandSpec{Provider: "grok", Argv: []string{"grok"}, Stdin: strings.NewReader("edit workspace"), GrokWorkspace: &runtime.GrokTextExecution{Model: "grok-4.7", SessionID: assistantClaudeSessionID("chat")}}
	if _, err := h.executeGrokTextConversation(t.Context(), s, t.TempDir(), command, nil); err == nil {
		t.Fatal("text-only Runner got ACP dispatch")
	}
}

func TestGrokWorkspaceModeGate(t *testing.T) {
	h, owner := workbenchFixture(t)
	h.deps.engine = engine.New(h.repo, runtime.NewManager(t.TempDir()))
	runner := domain.Runner{ID: "acp-mode-runner", OwnerUserID: owner.ID, Status: domain.RunnerStatusOnline, RunnerVersion: "99.0.0", Runtimes: []domain.RunnerRuntime{{Provider: "grok", AuthMode: domain.RuntimeAuthLocal, Capabilities: []string{domain.RuntimeCapabilityGrokText}}}}
	run := domain.Run{ID: "acp-mode-loop", Status: "succeeded", WorkflowSnapshot: domain.WorkflowDefinition{SandboxProfileID: repo.TestNativeSandboxID}, ExecutionContext: domain.TelemetryContext{ProjectID: "workbench", ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: runner.ID, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared}, Nodes: map[string]*domain.NodeRun{}}
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.PutRun(run); err != nil {
		t.Fatal(err)
	}
	session := domain.AssistantSession{ID: "acp-mode-chat", UserID: owner.ID, ProjectID: "workbench", Model: "grok:grok-4.7", RuntimeMode: domain.AssistantModePlatform, ExecutionTarget: &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: runner.ID}}
	if err := h.repo.PutAssistantSession(owner.ID, session); err != nil {
		t.Fatal(err)
	}
	call := func(mode, runID string) int {
		c, rec := workbenchContext(owner, "PUT", "/api/assistant/sessions/"+session.ID+"/mode", bytes.NewBufferString(`{"mode":"`+mode+`","workspaceRunId":"`+runID+`"}`))
		c.Params = gin.Params{{Key: "id", Value: session.ID}}
		h.sessionMode(c)
		return rec.Code
	}
	if got := call(domain.AssistantModeWorkspace, run.ID); got != 409 {
		t.Fatalf("text-only mode gate status=%d", got)
	}
	runner.Runtimes[0].Capabilities = append(runner.Runtimes[0].Capabilities, domain.RuntimeCapabilityGrokWorkspace)
	if err := h.repo.PutRunner(runner); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*domain.Run)
	}{
		{"wrong project", func(r *domain.Run) { r.ExecutionContext.ProjectID = "other-project" }},
		{"wrong runner", func(r *domain.Run) { r.ExecutionContext.ExecutionRunnerID = "another-runner" }},
		{"running", func(r *domain.Run) { r.Status = "running" }},
		{"child", func(r *domain.Run) { r.ExecutionContext.ParentRunID = "parent" }},
	} {
		bad := run
		bad.ID = "acp-denied-" + strings.ReplaceAll(tc.name, " ", "-")
		tc.change(&bad)
		if err := h.repo.PutRun(bad); err != nil {
			t.Fatal(err)
		}
		if got := call(domain.AssistantModeWorkspace, bad.ID); got != 409 {
			t.Fatalf("%s: status %d", tc.name, got)
		}
		unbound, _ := h.repo.AssistantSession(owner.ID, session.ID)
		if unbound.WorkspaceRunID != "" || unbound.Mode() != domain.AssistantModePlatform {
			t.Fatalf("%s changed binding", tc.name)
		}
	}
	if got := call(domain.AssistantModeWorkspace, run.ID); got != 200 {
		t.Fatalf("ACP mode gate status=%d", got)
	}
	bound, _ := h.repo.AssistantSession(owner.ID, session.ID)
	if bound.WorkspaceRunID != run.ID || bound.Mode() != domain.AssistantModeWorkspace {
		t.Fatal("workspace and mode were not bound atomically")
	}
	if got := call(domain.AssistantModePlatform, ""); got != 200 {
		t.Fatalf("exit workspace status=%d", got)
	}
}

func TestGrokChatRegistrationKeepsLocalAuthWithoutWorkflowDispatch(t *testing.T) {
	rt := domain.RunnerRuntime{Provider: "grok", Status: domain.RuntimeStatusOnline, Capabilities: []string{domain.RuntimeCapabilityDetectedOnly, domain.RuntimeCapabilityGrokText, domain.RuntimeCapabilityGrokWorkspace}}
	got := normalizeRunnerRuntimes([]domain.RunnerRuntime{rt}, nil)[0]
	if got.AuthMode != domain.RuntimeAuthLocal || got.Dispatchable() || got.Status != domain.RuntimeStatusDisabled {
		t.Fatal("Grok local chat capability lost or workflow dispatch enabled")
	}
	rt.Capabilities = []string{domain.RuntimeCapabilityDetectedOnly}
	got = normalizeRunnerRuntimes([]domain.RunnerRuntime{rt}, nil)[0]
	if got.AuthMode != domain.RuntimeAuthPersonal || got.Dispatchable() {
		t.Fatal("unsupported Grok enabled")
	}
}
