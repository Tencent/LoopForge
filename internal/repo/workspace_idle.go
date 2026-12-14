package repo

import (
	"time"

	"agentflow/internal/procwatch"
)

// DefaultWorkspaceIdleTimeout is how long an idle workspace stays available
// between runs when AGENTFLOW_WORKSPACE_IDLE_TIMEOUT is unset or invalid.
const DefaultWorkspaceIdleTimeout = time.Hour

// WorkspaceIdleTimeout is the single source of the workspace idle window.
// The engine uses it to pick idle runs and the store re-checks it under the
// run row lock before releasing a slot or reclaiming a checkout, so both
// sides must read the same value.
func WorkspaceIdleTimeout() time.Duration {
	if ttl := procwatch.DurationEnv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", DefaultWorkspaceIdleTimeout); ttl > 0 {
		return ttl
	}
	return DefaultWorkspaceIdleTimeout
}
