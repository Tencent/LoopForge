//go:build !linux

package runtime

import (
	"context"
	"errors"
)

func RunGrokWorkspaceTurn(context.Context, string, string, string, GrokWorkspaceTurn, EventSink) error {
	return errors.New("Grok ACP workspace requires the verified Linux sandbox")
}

func GrokACPWorkspaceAvailable(context.Context, string, string) bool { return false }
