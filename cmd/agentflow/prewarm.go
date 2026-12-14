package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Off by default on source installations: a first build can download packages.
// The standard distribution ships its own preloaded runtime image.
func startWorkspacePrewarm(ctx context.Context, s *repo.Store, m *runtime.Manager) {
	if os.Getenv("AGENTFLOW_PREWARM_WORKSPACE") != "1" || strings.EqualFold(strings.TrimSpace(os.Getenv("AGENTFLOW_LOCAL_EXECUTION")), "false") {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		profile, ok := s.Sandbox(repo.DefaultSandboxProfileID)
		if !ok || profile.Driver != domain.SandboxDriverDocker {
			return
		}
		recipe := domain.RunnerSandbox(profile).Dockerfile
		if recipe == nil {
			return
		}
		started := time.Now()
		hit, err := m.PrewarmBuiltInImage(ctx, *recipe)
		switch {
		case errors.Is(err, runtime.ErrCustomWorkspaceImage), errors.Is(err, context.Canceled):
			return
		case err != nil:
			// Build errors may contain raw build output. Keep it out of the service log.
			log.Printf("workspace prewarm unavailable after %s, will retry on demand", time.Since(started).Round(time.Millisecond))
		default:
			log.Printf("workspace image ready (cache hit=%t, elapsed=%s)", hit, time.Since(started).Round(time.Millisecond))
		}
	}()
}
