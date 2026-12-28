package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"fmt"
	"testing"
)

func TestAgentGateStopMustNotRestartAWriter(t *testing.T) {
	node := domain.WorkflowNode{Type: "agent", MaxAttempts: 3}
	for _, cause := range []error{runtime.ErrAgentExitUnconfirmed, runtime.ErrAgentTimeout} {
		if shouldRetryFailedAttempt(node, 1, fmt.Errorf("agent execution: %w", cause)) {
			t.Fatalf("automatic retry after %v", cause)
		}
	}
}
