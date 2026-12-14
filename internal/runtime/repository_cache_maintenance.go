package runtime

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"agentflow/internal/gitwork"
)

const cacheIdleVariable = "AGENTFLOW_REPOSITORY_CACHE_IDLE"

func repositoryCacheIdle(raw string) (time.Duration, error) {
	switch strings.TrimSpace(raw) {
	case "":
		return 30 * 24 * time.Hour, nil
	case "0":
		return 0, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d < 24*time.Hour {
		return 0, fmt.Errorf("%s must be 0 or a duration of at least 24h", cacheIdleVariable)
	}
	return d, nil
}

// MaintainRepositoryCaches serves both the platform and standalone runners.
// It does not schedule database jobs. Only tagged disposable mirrors under
// this host's private cache root are eligible, never users' worktrees.
func MaintainRepositoryCaches(ctx context.Context) {
	root := RepositoryCacheRoot()
	if root == "" {
		return
	}
	idle, err := repositoryCacheIdle(os.Getenv(cacheIdleVariable))
	if err != nil {
		log.Printf("automatic repository cache cleanup disabled: %v", err)
		return
	}
	if idle == 0 {
		return
	}
	runCacheMaintenance(ctx, 10*time.Minute, 24*time.Hour, func(parent context.Context) {
		scan, cancel := context.WithTimeout(parent, 15*time.Minute)
		defer cancel()
		reclaimed, err := gitwork.PruneRepositoryCaches(scan, root, idle, true)
		if len(reclaimed) > 0 {
			var total int64
			for _, c := range reclaimed {
				total += c.Bytes
			}
			log.Printf("repository cache cleanup: reclaimed %d idle mirrors (%d logical bytes)", len(reclaimed), total)
		}
		if err != nil && parent.Err() == nil {
			log.Printf("repository cache cleanup incomplete: %v", err)
		}
	})
}

// Delay the first scan past cold start and serialize passes even under load.
func runCacheMaintenance(ctx context.Context, delay, interval time.Duration, run func(context.Context)) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if ctx.Err() != nil {
				return
			}
			run(ctx)
			timer.Reset(interval)
		}
	}
}
