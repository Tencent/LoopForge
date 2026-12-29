package engine

import (
	"context"
	"errors"
	"testing"

	"agentflow/internal/runtime"
)

func TestLostDSHSession(t *testing.T) {
	const missing = `dsh: session "session-123" does not exist; omit --session-id to start a new Session`
	exit := errors.New("exit status 1")
	for _, tc := range []struct {
		name, output string
		err          error
		want         bool
	}{
		{"stderr after banner", "startup\n" + missing + "\n", exit, true},
		{"runner error", "", errors.New("runner: " + missing), true},
		{"successful explanation", missing, nil, false},
		{"unrelated lines", "opened session \"session-123\"\nfile does not exist", exit, false},
		{"help text", "omit --session-id to start a new Session", exit, false},
		{"cancelled", missing, context.Canceled, false},
		{"deadline", missing, context.DeadlineExceeded, false},
		{"unconfirmed exit", missing, runtime.ErrAgentExitUnconfirmed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lostCLISession(tc.output, tc.err); got != tc.want {
				t.Fatalf("lostCLISession = %t, want %t", got, tc.want)
			}
		})
	}
}
