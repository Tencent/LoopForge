package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/repo"
)

// Cancel at the first context check after the walk removes the first rollout.
type cancelAfterRolloutRemoval struct {
	context.Context
	cancel context.CancelFunc
	path   string
}

func (c cancelAfterRolloutRemoval) Err() error {
	if _, err := os.Stat(c.path); errors.Is(err, os.ErrNotExist) {
		c.cancel()
	}
	return c.Context.Err()
}

func TestBotNativeCleanupCancellationPreservesRetry(t *testing.T) {
	for _, phase := range []string{"before walk", "during walk"} {
		t.Run(phase, func(t *testing.T) {
			t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", t.TempDir())
			item := repo.BotNativeCleanup{ID: "mapping", UserID: 7, Engine: assistantEngineCodex,
				StorageScope: botNativeScopeHome, NativeID: "thread-12345", RequestedSessionID: "session-12345"}
			dir := filepath.Join(assistantCLIHome(item.UserID), ".codex", "sessions")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			first := filepath.Join(dir, "rollout-a-thread-12345.jsonl")
			last := filepath.Join(dir, "rollout-b-thread-12345.jsonl")
			for _, path := range []string{first, last} {
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			root := assistantSessionRoot(item.UserID)
			if err := writeCodexThread(root, item.RequestedSessionID, item.NativeID); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if phase == "before walk" {
				cancel()
			} else {
				ctx = cancelAfterRolloutRemoval{ctx, cancel, first}
			}
			due := []repo.BotNativeCleanup{item}
			for _, result := range cleanBotNativeLogs(ctx, due) {
				if result.Status != repo.BotNativeCleanupError {
					t.Errorf("interrupted mapping settled as %q", result.Status)
				}
			}
			if _, err := os.Stat(last); err != nil {
				t.Fatalf("remaining rollout: %v", err)
			}
			if got := readCodexThread(root, item.RequestedSessionID); got != item.NativeID {
				t.Errorf("thread index after cancellation = %q, want %q", got, item.NativeID)
			}

			results := cleanBotNativeLogs(t.Context(), due)
			if len(results) != 1 || results[0].Status != repo.BotNativeCleanupRemoved {
				t.Fatalf("retry results = %+v", results)
			}
			for _, path := range []string{first, last} {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("retry left rollout %s: %v", path, err)
				}
			}
			if got := readCodexThread(root, item.RequestedSessionID); got != "" {
				t.Errorf("thread index after retry = %q", got)
			}
		})
	}
}
