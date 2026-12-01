package domain

import "strings"

const (
	RunRecoveryMissingResult      = "missing_node_result"
	RunRecoveryRepositoryMismatch = "repository_snapshot_mismatch"
)

// RecoveryKind identifies failures that need a fresh execution decision, even
// when a stored run parked them in the same state as a human gate.
func (n *NodeRun) RecoveryKind() string {
	if n == nil || (n.Status != "failed" && n.Status != "waiting_approval") {
		return ""
	}
	detail := strings.ToLower(n.Error)
	switch {
	case strings.Contains(detail, "origin differs from the frozen clone url"):
		return RunRecoveryRepositoryMismatch
	case n.GateResult == nil && (strings.Contains(detail, "未收到 submit_gate_result") ||
		strings.Contains(detail, "未调用 submit_gate_result") ||
		strings.HasPrefix(detail, "submit_gate_result ") ||
		strings.Contains(detail, "clear submit_gate_result:") ||
		strings.Contains(detail, "without a terminal result")):
		return RunRecoveryMissingResult
	default:
		return ""
	}
}

// RecoverySummary is the concise reason and next step for messages that
// cannot render the full run detail or its technical diagnostics.
func (n *NodeRun) RecoverySummary() (reason, next string) {
	switch n.RecoveryKind() {
	case RunRecoveryMissingResult:
		return "执行器退出前没有提交可验证的节点结果。", "先核对产物和 Worker 日志，再重试当前节点。"
	case RunRecoveryRepositoryMismatch:
		return "工作区仓库地址与本次运行发起时保存的地址不同。", "项目仓库绑定已变更时，请按当前配置发起新运行。重试原运行仍沿用它保存的仓库。"
	default:
		return "", ""
	}
}

func (n *NodeRun) AwaitingRetryDecision() bool {
	return n != nil && n.Status == "waiting_approval" &&
		(strings.Contains(n.Activity, "轮次用尽") || strings.Contains(n.Activity, "是否重试") ||
			strings.Contains(strings.ToLower(n.Error), "max turns"))
}

// AcceptsApproval allows genuine waiting gates, including gates in a parallel
// run that's still active. Paused and terminal runs use recovery actions.
func (r Run) AcceptsApproval() bool {
	return (r.Status == "running" || r.Status == "waiting") && !r.PauseRequested && !r.CancelRequested
}
