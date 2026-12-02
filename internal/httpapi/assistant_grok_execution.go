package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

const grokConversationPollInterval = 150 * time.Millisecond

func (h *assistantHandlers) executeGrokTextConversation(ctx context.Context, s *AgentToolSession, root string, command runtime.CommandSpec, sink runtime.EventSink) (string, error) {
	workspaceMode := command.GrokWorkspace != nil
	turn := command.GrokText
	if workspaceMode {
		if turn != nil {
			return "", errors.New("mixed Grok transport")
		}
		turn = command.GrokWorkspace
	}
	mode := domain.AssistantModePlatform
	if workspaceMode {
		mode = domain.AssistantModeWorkspace
	}
	if s == nil || s.RuntimeMode != mode || s.transient || s.ExecutionRunnerID == "" ||
		turn == nil || command.Provider != "grok" || len(command.Argv) != 1 || command.Argv[0] != "grok" ||
		command.WorkingDir != "" || command.NetworkIsolated ||
		len(command.CredentialBindings) != 0 || len(command.ExtraCredentialEnv) != 0 || command.Stdin == nil {
		return "", errors.New("Grok Build requires a typed personal Runner conversation")
	}
	if _, ok := command.Stdin.(*assistantACP); ok {
		return "", errors.New("Grok Build does not support ACP input")
	}
	if !assistantValidEngineModel(turn.Model) || turn.Model == "default" ||
		strings.TrimSpace(turn.SessionID) == "" {
		return "", errors.New("invalid Grok model or native session")
	}
	runner, err := h.conversationRunner(ctx, s, true)
	if err != nil {
		return "", err
	}
	if runner.OwnerUserID != s.UserID || runner.RuntimeAuthModeForUser("grok", s.UserID) != domain.RuntimeAuthLocal ||
		(!workspaceMode && !runnerHasGrokTextCapability(runner)) || (workspaceMode && !runnerHasGrokWorkspaceCapability(runner)) {
		return "", errors.New("Grok Build requires the owner's authenticated personal Runner")
	}
	if h.runnerControls == nil {
		return "", errAssistantExecutionUnavailable
	}
	prompt, err := io.ReadAll(io.LimitReader(command.Stdin, (8<<20)+1))
	if err != nil {
		return "", fmt.Errorf("cannot read Grok prompt: %w", err)
	}
	if len(prompt) == 0 || len(prompt) > 8<<20 || strings.TrimSpace(string(prompt)) == "" {
		return "", errors.New("Grok prompt is empty or exceeds the size limit")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d/%s", s.ChatOwnerID, s.ChatSessionID)))
	key := hex.EncodeToString(sum[:])
	request := domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationConversationCLI}
	if workspaceMode {
		if saved, ok := h.repo.AssistantSession(s.ChatOwnerID, s.ChatSessionID); ok && saved.Shared {
			return "", errors.New("Grok ACP requires a private owner conversation")
		}
		if h.engine == nil || s.workspaceTurn == nil || s.ChatOwnerID != s.UserID || len(s.projectCredentialIDs) != 0 || !h.speakerProjectWriter(s.ProjectID, s.User, s.UserID) {
			return "", errors.New("Grok ACP requires the owner, a workspace lease and no project credentials")
		}
		release := s.workspaceTurn.lockOperation()
		defer release()
		runID := s.workspaceRun()
		validate := func() error {
			run, ok := h.repo.RunState(runID)
			if !ok || run.Kind != "" || !borrowableSOPRun(run, s.ProjectID) || !sopStopped(run) || run.ExecutionContext.ExecutionRunnerID != s.ExecutionRunnerID {
				return errors.New("Grok ACP requires a stopped standalone LOOP on the personal Runner")
			}
			return nil
		}
		if err := validate(); err != nil {
			return "", err
		}
		ctx, err = s.workspaceTurn.lease(ctx, runID)
		if err != nil {
			return "", err
		}
		if err := validate(); err != nil {
			return "", err
		}
		request, err = h.engine.TrustedWorkspaceRequest(runID, request)
		if err != nil {
			return "", err
		}
		if request.WorkspaceLayout != domain.RunnerWorkspaceLayoutShared || !runtime.GrokACPWorkspaceSandboxSupported(request.Sandbox) || request.WorkspaceRunID != "" && request.WorkspaceRunID != runID {
			return "", errors.New("Grok ACP requires the original shared native checkout")
		}
		// The frozen request is the authority, but ACP does not consume
		// workflow assets, MCP servers, repository credentials or generic
		// preparation invocations. Send only its minimal typed envelope.
		request = domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationConversationCLI, RunID: request.RunID, RunKind: request.RunKind, RunStatus: request.RunStatus, WorkspaceRunID: request.WorkspaceRunID, WorkspaceLayout: request.WorkspaceLayout, Sandbox: &domain.RunnerSandboxSpec{Profile: request.Sandbox.Profile}}
	}
	call := func(callCtx context.Context, req runtime.ConversationProcessRequest, checkAccess bool) (runtime.ConversationProcessResult, error) {
		req.SessionKey = key
		req.SourceRoot = root
		if checkAccess {
			current, err := h.conversationRunner(callCtx, s, true)
			if err != nil {
				return runtime.ConversationProcessResult{}, err
			}
			if current.OwnerUserID != s.UserID || current.RuntimeAuthModeForUser("grok", s.UserID) != domain.RuntimeAuthLocal || (workspaceMode && !runnerHasGrokWorkspaceCapability(current)) || (!workspaceMode && !runnerHasGrokTextCapability(current)) {
				return runtime.ConversationProcessResult{}, errors.New("Grok Runner authorization or capability changed")
			}
		} else if _, err := h.conversationRunner(callCtx, s, false); err != nil {
			return runtime.ConversationProcessResult{}, err
		}
		raw, err := json.Marshal(req)
		if err != nil {
			return runtime.ConversationProcessResult{}, err
		}
		envelope := request
		envelope.Conversation = raw
		response, err := h.runnerControls.requestWorkspace(callCtx, s.ExecutionRunnerID, envelope)
		if err != nil {
			return runtime.ConversationProcessResult{}, fmt.Errorf("%w: %w", errAssistantExecutionUnavailable, err)
		}
		if response.Error != "" {
			switch response.Code {
			case domain.WorkspaceErrorConversationState:
				return runtime.ConversationProcessResult{}, &runtime.ConversationStateError{Message: response.Error}
			case domain.WorkspaceErrorConversationSetup:
				return runtime.ConversationProcessResult{}, &runtime.ConversationWorkspaceSetupError{Cause: errors.New(response.Error)}
			default:
				return runtime.ConversationProcessResult{}, errors.New(response.Error)
			}
		}
		var result runtime.ConversationProcessResult
		if err := json.Unmarshal(response.Payload, &result); err != nil {
			return runtime.ConversationProcessResult{}, errors.New("Runner returned an invalid Grok process response")
		}
		return result, nil
	}
	// The typed start validates and reserves the Runner's conversation root.
	// Text-only Grok has no generic CLI assets, so do not invoke prepare.
	id, err := runtime.NewConversationProcessID()
	if err != nil {
		return "", err
	}
	var stopOnce sync.Once
	stopProcess := func() {
		stopOnce.Do(func() {
			stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversationProcessStopTimeout)
			defer cancel()
			_, _ = call(stopCtx, runtime.ConversationProcessRequest{Operation: "stop", ID: id}, false)
		})
	}
	defer stopProcess()
	start := runtime.ConversationProcessRequest{Operation: "start", ID: id}
	if workspaceMode {
		start.GrokWorkspace = &runtime.GrokWorkspaceTurn{Model: turn.Model, SessionID: turn.SessionID, SystemPrompt: turn.SystemPrompt, Prompt: string(prompt), Resume: turn.Resume}
	} else {
		start.GrokText = &runtime.GrokTextTurn{Model: turn.Model, SessionID: turn.SessionID, SystemPrompt: turn.SystemPrompt, Prompt: string(prompt), Resume: turn.Resume}
	}
	started, err := call(ctx, start, true)
	if err != nil {
		return "", err
	}
	if started.ID != id {
		return "", errors.New("Runner returned an unexpected Grok process ID")
	}

	after := int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		result, err := call(ctx, runtime.ConversationProcessRequest{Operation: "poll", ID: id, After: after}, false)
		if err != nil {
			return "", err
		}
		for _, event := range result.Events {
			if sink != nil {
				sink(event)
			}
		}
		after = result.Sequence
		if result.Done {
			stopOnce.Do(func() {})
			if result.Error != "" {
				if workspaceMode && result.ErrorCode == domain.WorkspaceErrorGrokACPSessionMissing {
					return "", errAssistantSessionMissing
				}
				return "", errors.New(result.Error)
			}
			return "", nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(grokConversationPollInterval):
		}
	}
}

func runnerHasGrokTextCapability(runner domain.Runner) bool {
	for _, rt := range runner.Runtimes {
		if rt.SupportsGrokChat() {
			return true
		}
	}
	return false
}

func runnerHasGrokWorkspaceCapability(runner domain.Runner) bool {
	for _, rt := range runner.Runtimes {
		if rt.Provider == "grok" && slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokWorkspace) {
			return true
		}
	}
	return false
}
