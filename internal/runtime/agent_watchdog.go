package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
)

const (
	AgentTimeoutEnv         = "AGENTFLOW_AGENT_TIMEOUT"
	DefaultAgentTimeout     = 60 * time.Minute
	GateSubmitGraceEnv      = "AGENTFLOW_GATE_SUBMIT_GRACE"
	DefaultGateSubmitGrace  = 15 * time.Second
	AgentGateSubmittedEvent = "agent.gate.submitted"
	AgentGateReclaimedEvent = "agent.gate.reclaimed"
	AgentTimeoutEvent       = "agent.timeout"
)

var (
	gateSubmitPollInterval = 200 * time.Millisecond
	processGroupStopGrace  = 3 * time.Second
)

// ErrAgentTimeout reports that an Agent CLI invocation exceeded the configured
// execution deadline without submitting a terminal gate result.
var ErrAgentTimeout = errors.New("agent execution timed out")

// AgentExecutionTimeout returns the maximum wall-clock duration allowed for a
// single LOOP Agent CLI invocation. "0" disables the limit.
func AgentExecutionTimeout() time.Duration {
	return procwatch.DurationEnv(AgentTimeoutEnv, DefaultAgentTimeout)
}

// GateSubmitGrace returns how long the runtime waits for an Agent CLI to exit
// on its own after writing a valid submit_gate_result file before gracefully
// terminating its process group. "0" disables post-submit reclamation.
func GateSubmitGrace() time.Duration {
	return procwatch.DurationEnv(GateSubmitGraceEnv, DefaultGateSubmitGrace)
}

// AgentTimeoutError formats a user-facing execution timeout error that retains
// ErrAgentTimeout for errors.Is as well as a stable text marker across remote
// runner HTTP boundaries.
func AgentTimeoutError(timeout time.Duration) error {
	return fmt.Errorf("%w after %s (adjustable via %s)", ErrAgentTimeout, formatWatchDuration(timeout), AgentTimeoutEnv)
}

// IsAgentTimeout reports whether err represents an Agent execution timeout,
// either in-process (errors.Is) or after crossing the runner HTTP boundary.
func IsAgentTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrAgentTimeout) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), ErrAgentTimeout.Error())
}

// HasValidGateResult checks whether workspace/relPath already contains a valid
// submit_gate_result JSON payload.
func HasValidGateResult(workspace, relPath string) (*domain.GateResult, bool) {
	relPath = strings.TrimSpace(relPath)
	if strings.TrimSpace(workspace) == "" || relPath == "" || !domain.SafeWorkspaceRelPath(relPath) {
		return nil, false
	}
	raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(relPath)))
	if err != nil {
		return nil, false
	}
	result, err := domain.ParseGateResult(raw)
	if err != nil || result == nil {
		return nil, false
	}
	return result, true
}

// WatchGateSubmission polls workspace/relPath until a valid submit_gate_result
// payload appears, then waits for grace before closing reclaim so the caller
// can gracefully terminate a hung CLI process group. Returning nil channels
// disables watching when relPath is empty or grace <= 0.
func WatchGateSubmission(ctx context.Context, workspace, relPath string, grace time.Duration) (<-chan domain.GateResult, <-chan struct{}) {
	relPath = strings.TrimSpace(relPath)
	if strings.TrimSpace(workspace) == "" || relPath == "" || grace <= 0 || !domain.SafeWorkspaceRelPath(relPath) {
		return nil, nil
	}
	submitted := make(chan domain.GateResult, 1)
	reclaim := make(chan struct{})
	poll := gateSubmitPollInterval
	if half := grace / 2; half > 0 && half < poll {
		poll = max(half, 10*time.Millisecond)
	}
	go func() {
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				result, ok := HasValidGateResult(workspace, relPath)
				if !ok {
					continue
				}
				submitted <- *result
				timer := time.NewTimer(grace)
				defer timer.Stop()
				select {
				case <-timer.C:
					close(reclaim)
				case <-ctx.Done():
				}
				return
			}
		}
	}()
	return submitted, reclaim
}

// AgentGateSubmittedTelemetry builds the observability event emitted when a
// valid submit_gate_result file is detected while the CLI is still alive.
func AgentGateSubmittedTelemetry(decision string, grace time.Duration) domain.TelemetryEvent {
	return domain.TelemetryEvent{
		Category: "lifecycle",
		Name:     AgentGateSubmittedEvent,
		Phase:    "progress",
		Level:    "info",
		Message:  fmt.Sprintf("已收到 submit_gate_result 终态（%s），等待 CLI 自行退出（宽限 %s）", decision, formatWatchDuration(grace)),
		Attributes: map[string]any{
			"decision": decision,
			"graceMs":  grace.Milliseconds(),
		},
	}
}

// AgentGateReclaimedTelemetry builds the observability event emitted when the
// post-submit watchdog reclaims a CLI that did not exit within the grace period.
func AgentGateReclaimedTelemetry(grace time.Duration) domain.TelemetryEvent {
	return domain.TelemetryEvent{
		Category: "lifecycle",
		Name:     AgentGateReclaimedEvent,
		Phase:    "finish",
		Level:    "warn",
		Message:  fmt.Sprintf("已收到 submit_gate_result 终态，CLI 未在 %s 内退出，正在回收进程组并按已提交结果结算", formatWatchDuration(grace)),
		Attributes: map[string]any{
			"graceMs": grace.Milliseconds(),
		},
	}
}

// AgentTimeoutTelemetry builds the observability event emitted when an Agent
// invocation exceeds AGENTFLOW_AGENT_TIMEOUT without submitting a gate result.
func AgentTimeoutTelemetry(timeout time.Duration) domain.TelemetryEvent {
	return domain.TelemetryEvent{
		Category: "lifecycle",
		Name:     AgentTimeoutEvent,
		Phase:    "finish",
		Level:    "error",
		Message:  fmt.Sprintf("Agent 执行超过 %s 仍未提交终态，正在终止进程组（可通过 %s 调整）", formatWatchDuration(timeout), AgentTimeoutEnv),
		Attributes: map[string]any{
			"timeoutMs": timeout.Milliseconds(),
			"env":       AgentTimeoutEnv,
		},
	}
}

func formatWatchDuration(d time.Duration) string {
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}
