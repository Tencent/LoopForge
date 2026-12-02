package domain

import (
	"errors"
	"strings"
)

const (
	RunRecoveryNone               = "none"
	RunRecoveryMissingResult      = "missing_node_result"
	RunRecoveryInvalidResult      = "invalid_node_result"
	RunRecoveryResultStorage      = "node_result_storage"
	RunRecoveryArtifactContract   = "artifact_contract"
	RunRecoveryVerification       = "verification_failed"
	RunRecoveryRepositoryMismatch = "repository_snapshot_mismatch"
	RunRecoveryRetryDecision      = "retry_decision_required"
)

type runRecoveryError struct {
	error
	state string
}

func (e runRecoveryError) Unwrap() error { return e.error }

func WithRunRecovery(err error, state string) error {
	return runRecoveryError{error: err, state: state}
}

func RunRecoveryForError(err error) string {
	var recovery runRecoveryError
	if errors.As(err, &recovery) {
		return recovery.state
	}
	return RunRecoveryNone
}

// RecoveryKind identifies failures that need a fresh execution decision, even
// when a stored run parked them in the same state as a human gate.
func (n *NodeRun) RecoveryKind() string {
	switch state := n.EffectiveRecoveryState(); state {
	case RunRecoveryMissingResult, RunRecoveryRepositoryMismatch, RunRecoveryInvalidResult, RunRecoveryResultStorage, RunRecoveryArtifactContract:
		return state
	case RunRecoveryVerification:
		if n.Status == "failed" {
			return state
		}
	}
	return ""
}

// An empty state belongs to an older run. Only those runs need the legacy
// diagnostic text to recover the original decision.
func (n *NodeRun) EffectiveRecoveryState() string {
	if n == nil || (n.Status != "failed" && n.Status != "waiting_approval") {
		return ""
	}
	if n.RecoveryState != "" {
		return n.RecoveryState
	}
	detail := strings.ToLower(n.Error)
	switch {
	case strings.Contains(detail, "origin differs from the frozen clone url"):
		return RunRecoveryRepositoryMismatch
	case n.GateResult == nil && strings.Contains(detail, "clear submit_gate_result:"):
		return RunRecoveryResultStorage
	case n.GateResult == nil && (strings.Contains(detail, "未收到 submit_gate_result") ||
		strings.Contains(detail, "未调用 submit_gate_result") ||
		strings.Contains(detail, "without a terminal result")):
		return RunRecoveryMissingResult
	case n.GateResult == nil && strings.Contains(detail, "submit_gate_result "):
		return RunRecoveryInvalidResult
	case strings.Contains(detail, "artifact contract:"):
		return RunRecoveryArtifactContract
	case n.Status == "failed" && strings.Contains(detail, "verification "):
		return RunRecoveryVerification
	case n.Status == "waiting_approval" && (strings.Contains(n.Activity, "轮次用尽") || strings.Contains(n.Activity, "是否重试") || strings.Contains(detail, "max turns")):
		return RunRecoveryRetryDecision
	default:
		return RunRecoveryNone
	}
}

// RecoverySummary is the concise reason and next step for messages that
// cannot render the full run detail or its technical diagnostics.
func (n *NodeRun) RecoverySummary() (reason, next string) {
	switch n.RecoveryKind() {
	case RunRecoveryMissingResult:
		return "执行器退出前没有提交可验证的节点结果。", "先核对产物和 Worker 日志，再重试当前节点。"
	case RunRecoveryInvalidResult:
		return "节点提交的结果未通过校验。", "请检查节点门禁配置和执行日志，修正后重试。"
	case RunRecoveryResultStorage:
		return "工作区无法保存或更新节点结果。", "请检查工作区是否可写、执行机器是否有可用磁盘空间，修复后重试。"
	case RunRecoveryArtifactContract:
		return "节点产物没有满足流程要求。", "请对照流程的产物配置，补齐或修正产物后重试。"
	case RunRecoveryVerification:
		return "节点未通过自动校验。", "请查看门禁的执行日志，修复失败项后重试。"
	case RunRecoveryRepositoryMismatch:
		return "工作区仓库地址与本次运行发起时保存的地址不同。", "项目仓库绑定已变更时，请按当前配置发起新运行。重试原运行仍沿用它保存的仓库。"
	default:
		return "", ""
	}
}

func (n *NodeRun) AwaitingRetryDecision() bool {
	return n != nil && n.Status == "waiting_approval" && n.EffectiveRecoveryState() == RunRecoveryRetryDecision
}

// AcceptsApproval allows genuine waiting gates, including gates in a parallel
// run that's still active. Paused and terminal runs use recovery actions.
func (r Run) AcceptsApproval() bool {
	return (r.Status == "running" || r.Status == "waiting") && !r.PauseRequested && !r.CancelRequested
}
