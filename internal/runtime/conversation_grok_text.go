package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"time"

	"agentflow/internal/domain"
)

// StartGrokText accepts only a locally resolved executable and a typed
// text turn. No generic argv, credentials, MCP relay or workspace may
// reach the Grok CLI. The caller must enforce account ownership before
// invoking this entry point.
func (p *ConversationProcessPool) StartGrokText(ctx context.Context, root, id, binary string, turn GrokTextTurn) (ConversationProcessResult, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	if !filepath.IsAbs(binary) || !turn.valid() {
		return ConversationProcessResult{}, fmt.Errorf("invalid Grok text start")
	}
	// A logical session ID is not an authorization token. Namespace it
	// to the already authorized conversation root on this Runner.
	sum := sha256.Sum256([]byte("loopforge/grok-text/v1\x00" + root + "\x00" + turn.SessionID))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	turn.SessionID = fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	req := ConversationProcessRequest{
		Operation: "start", ID: id,
		Command:  &ConversationCommand{Provider: "grok", Argv: []string{"grok"}},
		GrokText: &turn, grokTextBinary: binary,
	}
	return p.start(ctx, root, "", nil, req, nil)
}

func runConversationGrokText(ctx context.Context, cancel context.CancelFunc, proc *conversationProcess, binary string, turn GrokTextTurn, finish func(error, bool)) {
	runConversationGrokTurn(ctx, cancel, proc, func(runCtx context.Context, sink EventSink) error { return RunGrokTextTurn(runCtx, binary, turn, sink) }, finish)
}

// StartGrokWorkspace reserves the same authenticated conversation root as the
// existing typed text transport. The Runner supplies a local function which
// must fence the workspace and quarantine uncertain teardown; serialized
// requests can never install that function or generic CLI argv.
func (p *ConversationProcessPool) StartGrokWorkspace(ctx context.Context, root, workspace, id string, turn GrokWorkspaceTurn, run func(context.Context, GrokWorkspaceTurn, EventSink) error) (ConversationProcessResult, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return ConversationProcessResult{}, err
	}
	if !filepath.IsAbs(workspace) || run == nil || !turn.valid() {
		return ConversationProcessResult{}, fmt.Errorf("invalid Grok ACP workspace start")
	}
	sum := sha256.Sum256([]byte("loopforge/grok-workspace/v1\x00" + root + "\x00" + workspace + "\x00" + turn.SessionID))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	turn.SessionID = fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	return p.start(ctx, root, workspace, nil, ConversationProcessRequest{Operation: "start", ID: id, GrokWorkspace: &turn, grokWorkspaceRun: func(runCtx context.Context, sink EventSink) error {
		// A Runner lease can fail cleanup after the CLI completed. Buffer
		// terminal result until both launcher and lease have succeeded.
		var result *domain.TelemetryEvent
		err := run(runCtx, turn, func(ev domain.TelemetryEvent) {
			if conversationStdoutTerminal(ev.Message) {
				result = &ev
				return
			}
			sink(ev)
		})
		if err == nil && result != nil {
			sink(*result)
		}
		return err
	}}, nil)
}

func runConversationGrokTurn(ctx context.Context, cancel context.CancelFunc, proc *conversationProcess, run func(context.Context, EventSink) error, finish func(error, bool)) {
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				proc.mu.Lock()
				stale := time.Since(proc.lastPoll) > 45*time.Second
				proc.mu.Unlock()
				if stale {
					cancel()
					return
				}
			}
		}
	}()
	err := run(ctx, func(ev domain.TelemetryEvent) {
		proc.mu.Lock()
		if proc.bytes+len(ev.Message) <= 8<<20 && len(proc.events) < 32768 {
			proc.events = append(proc.events, ev)
			proc.bytes += len(ev.Message)
		} else {
			proc.err = "Grok conversation output exceeded buffer limit"
			cancel()
		}
		proc.mu.Unlock()
		select {
		case proc.wake <- struct{}{}:
		default:
		}
	})
	finish(err, false)
}
