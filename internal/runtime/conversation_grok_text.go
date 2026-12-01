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
	err := RunGrokTextTurn(ctx, binary, turn, func(ev domain.TelemetryEvent) {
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
