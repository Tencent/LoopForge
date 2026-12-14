package config

import (
	"agentflow/internal/procwatch"
	"time"
)

const DefaultWorkspaceIdle = time.Hour

func WorkspaceIdleTimeout() time.Duration {
	if ttl := procwatch.DurationEnv("AGENTFLOW_WORKSPACE_IDLE_TIMEOUT", DefaultWorkspaceIdle); ttl > 0 {
		return ttl
	}
	return DefaultWorkspaceIdle
}
