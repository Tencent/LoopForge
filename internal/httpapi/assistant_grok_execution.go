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
	if s == nil || s.RuntimeMode != domain.AssistantModePlatform || s.transient || s.ExecutionRunnerID == "" ||
		command.GrokText == nil || command.Provider != "grok" || len(command.Argv) != 1 || command.Argv[0] != "grok" ||
		command.WorkingDir != "" || command.NetworkIsolated ||
		len(command.CredentialBindings) != 0 || len(command.ExtraCredentialEnv) != 0 || command.Stdin == nil {
		return "", errors.New("Grok Build is limited to text-only personal Runner chat")
	}
	if _, ok := command.Stdin.(*assistantACP); ok {
		return "", errors.New("Grok Build does not support ACP input")
	}
	if !assistantValidEngineModel(command.GrokText.Model) || command.GrokText.Model == "default" ||
		strings.TrimSpace(command.GrokText.SessionID) == "" {
		return "", errors.New("invalid Grok model or native session")
	}
	runner, err := h.conversationRunner(ctx, s, true)
	if err != nil {
		return "", err
	}
	if runner.OwnerUserID != s.UserID || runner.RuntimeAuthModeForUser("grok", s.UserID) != domain.RuntimeAuthLocal ||
		!runnerHasGrokTextCapability(runner) {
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
	call := func(callCtx context.Context, req runtime.ConversationProcessRequest, checkAccess bool) (runtime.ConversationProcessResult, error) {
		req.SessionKey = key
		req.SourceRoot = root
		if checkAccess {
			if _, err := h.conversationRunner(callCtx, s, true); err != nil {
				return runtime.ConversationProcessResult{}, err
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
	started, err := call(ctx, runtime.ConversationProcessRequest{
		Operation: "start", ID: id,
		GrokText: &runtime.GrokTextTurn{
			Model: command.GrokText.Model, SessionID: command.GrokText.SessionID,
			SystemPrompt: command.GrokText.SystemPrompt, Prompt: string(prompt), Resume: command.GrokText.Resume,
		},
	}, true)
	if err != nil {
		return "", err
	}
	if started.ID != id {
		return "", errors.New("Runner returned an unexpected Grok process ID")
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
		if rt.Provider == "grok" && slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokText) {
			return true
		}
	}
	return false
}
