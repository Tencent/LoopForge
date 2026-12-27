package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
)

const (
	AgentTimeoutEnv         = "AGENTFLOW_AGENT_TIMEOUT"
	AgentGateSubmittedEvent = "agent.gate.submitted"
	AgentGateReclaimedEvent = "agent.gate.reclaimed"
	AgentTimeoutEvent       = "agent.timeout"
)

var (
	ErrAgentTimeout = errors.New("agent execution timed out")
	// ErrAgentExitUnconfirmed prevents a new writer from starting in the
	// same workspace until the previous process has been checked.
	ErrAgentExitUnconfirmed = errors.New("无法确认旧任务已退出，请在执行机器核对进程和写入结果后手动重试")
)

// Runner errors cross the wire as strings. Match only our explicit deadline,
// never an unrelated request timeout or a cancelled parent context.
func IsAgentTimeout(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrAgentTimeout) ||
		(strings.Contains(err.Error(), ErrAgentTimeout.Error()+" after ") && strings.Contains(err.Error(), AgentTimeoutEnv))
}

// AgentStop requests process termination. The caller must still wait for
// process exit and the engine must independently validate the submitted gate.
type AgentStop struct {
	Err       error
	decision  string
	submitted time.Time
}

// Report records the reason for the requested stop on the event sink.
func (s AgentStop) Report(emit EventSink) {
	if emit == nil {
		return
	}
	if s.Err != nil {
		emit(domain.TelemetryEvent{Category: "lifecycle", Name: AgentTimeoutEvent, Phase: "finish", Level: "error", Message: s.Err.Error()})
		return
	}
	emit(domain.TelemetryEvent{Category: "lifecycle", Name: AgentGateSubmittedEvent, Timestamp: s.submitted.UTC(), Phase: "progress", Message: "submit_gate_result: " + s.decision})
	emit(domain.TelemetryEvent{Category: "lifecycle", Name: AgentGateReclaimedEvent, Phase: "finish", Level: "warn", Message: "Stopping Agent CLI after the submitted gate result grace period"})
}

// A result must be a bounded regular file inside the invocation workspace.
// Reject symlinks and non-regular files. A FIFO swapped in during a read must not block the monitor.
func readAgentGate(root *os.Root, path string, info os.FileInfo) *domain.GateResult {
	const limit = 2 << 20
	if info == nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil
	}
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	if current, err := f.Stat(); err != nil || !sameGateFile(current, info) {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil
	}
	result, err := domain.ParseGateResult(raw)
	if err != nil {
		return nil
	}
	return result
}

func sameGateFile(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// WatchAgentGate is armed before launching a single gated Agent invocation.
// An existing result is stale. A changed result must remain valid throughout
// its grace period. The ordinary terminal protocol can finish sooner.
func WatchAgentGate(ctx context.Context, workspace, rel string) <-chan AgentStop {
	grace := procwatch.DurationEnv("AGENTFLOW_GATE_SUBMIT_GRACE", 15*time.Second)
	timeout := procwatch.DurationEnv(AgentTimeoutEnv, 0)
	if (grace == 0 && timeout == 0) || workspace == "" || !domain.SafeWorkspaceRelPath(rel) {
		return nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil
	}
	path := filepath.FromSlash(rel)
	initial, _ := root.Lstat(path)
	stop := make(chan AgentStop, 1)
	start := time.Now()
	go func() {
		defer root.Close()
		interval := min(time.Second, max(25*time.Millisecond, grace/2))
		if grace == 0 {
			interval = time.Second
		}
		timer := time.NewTimer(interval)
		defer timer.Stop()
		var observed os.FileInfo
		var pending AgentStop
		for {
			now := time.Now()
			wait := interval
			if timeout > 0 && pending.decision == "" {
				wait = min(wait, timeout-now.Sub(start))
			}
			if pending.decision != "" {
				wait = min(wait, grace-now.Sub(pending.submitted))
			}
			timer.Reset(wait)
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			now = time.Now()
			info, _ := root.Lstat(path)
			if !sameGateFile(info, observed) {
				observed = info
				pending = AgentStop{}
				if !sameGateFile(info, initial) {
					if result := readAgentGate(root, path, info); result != nil {
						if grace == 0 {
							return
						}
						pending = AgentStop{decision: result.Decision, submitted: now}
					}
				}
			}
			if pending.decision != "" {
				if now.Sub(pending.submitted) < grace {
					continue
				}
				if result := readAgentGate(root, path, info); result != nil && result.Decision == pending.decision {
					stop <- pending
					return
				}
				observed = nil
				pending = AgentStop{}
			}
			if timeout > 0 && now.Sub(start) >= timeout {
				stop <- AgentStop{Err: fmt.Errorf("%w after %s (%s)", ErrAgentTimeout, timeout, AgentTimeoutEnv)}
				return
			}
		}
	}()
	return stop
}
