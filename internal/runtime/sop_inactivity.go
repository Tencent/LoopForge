package runtime

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"agentflow/internal/domain"
)

// WithCommandActivity records process activity before line buffering. It
// never exposes partial lines or unredacted output to the event sink.
func WithCommandActivity(command CommandSpec, touch func()) CommandSpec {
	if touch == nil {
		return command
	}
	previous := command.observeOutput
	command.observeOutput = func(stream string, data []byte) {
		if len(data) > 0 {
			touch()
		}
		if previous != nil {
			previous(stream, data)
		}
	}
	return command
}

type sopInactivity struct {
	last    atomic.Int64
	stalled atomic.Bool
}

func (w *sopInactivity) touch() { w.last.Store(time.Now().UnixNano()) }

func (w *sopInactivity) watch(ctx context.Context, cancel context.CancelFunc, stallTimeout time.Duration) {
	if stallTimeout <= 0 {
		return
	}
	go func() {
		checkInterval := min(stallTimeout/4, 30*time.Second)
		if checkInterval < 50*time.Millisecond {
			checkInterval = 50 * time.Millisecond
		}
		ticker := time.NewTicker(checkInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				last := w.last.Load()
				if last == 0 || time.Duration(now.UnixNano()-last) < stallTimeout {
					continue
				}
				// A new write or process exit may have raced the tick.
				if w.last.CompareAndSwap(last, 0) {
					w.stalled.Store(true)
					cancel()
					return
				}
			}
		}
	}()
}

// ExecSOPCommand applies the executor's inactivity limit to local workflow
// scripts and verification commands. Waiting for a sandbox slot and cleanup
// after process exit do not count as silence.
func ExecSOPCommand(ctx context.Context, sb Sandbox, command CommandSpec, sink EventSink) (string, error) {
	limit := SOPNodeStallTimeout()
	// Disabling the timer must not disable Docker cleanup on manual cancellation.
	docker := sandboxDriver(sb) == domain.SandboxDriverDocker
	if limit == 0 && !docker {
		return sb.Exec(ctx, command, sink)
	}
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var inactivity sopInactivity
	inactivity.watch(execCtx, cancel, limit)
	command = WithCommandActivity(command, inactivity.touch)
	var dockerExit string
	if docker {
		command.runnerDockerExit = &dockerExit
	}
	out, err := sb.Exec(execCtx, command, func(event domain.TelemetryEvent) {
		switch event.Name {
		case "process.started":
			inactivity.touch()
		case "process.finished":
			inactivity.last.Store(0)
		}
		if sink != nil {
			sink(event)
		}
	})
	if command.runnerDockerExit != nil && (dockerExit == domain.RunnerDockerExitUnconfirmed ||
		execCtx.Err() != nil && dockerExit != domain.RunnerDockerExitConfirmed) {
		return out, ErrAgentExitUnconfirmed
	}
	if inactivity.stalled.Load() && ctx.Err() == nil {
		return out, fmt.Errorf("executor produced no output for %s (stall timeout)", limit)
	}
	return out, err
}
