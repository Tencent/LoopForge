package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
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
		{"workspace", func(o *assistantEngineInvocationOpts) { o.Workspace = true }},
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
	preparePayload, _ := json.Marshal(runtime.ConversationProcessResult{Root: "runner-root"})
	answer(domain.RunnerWorkspaceResponse{Status: 200, Payload: preparePayload})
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
