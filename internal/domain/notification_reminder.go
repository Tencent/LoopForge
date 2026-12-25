package domain

import (
	"regexp"
	"strconv"
	"strings"

	"agentflow/internal/locale"
)

// WaitingReminderReason never forwards error strings, prompts, findings or
// command output. In particular an agent's "pass" is not the final verdict:
// the platform may subsequently have failed a verification command.
func (n *NodeRun) WaitingReminderReason(lang locale.Language) string {
	if n == nil {
		return lang.Text("请查看运行详情。", "See the run details.")
	}
	switch n.EffectiveRecoveryState() {
	case RunRecoveryRetryDecision:
		return lang.Text("对话轮次已用尽，请确认是否重试。", "The turn limit was reached. Decide whether to retry.")
	case RunRecoveryMissingResult:
		return lang.Text("缺少可验证的节点结果，请核对产物后重试。", "No verifiable result. Check the artifacts before retrying.")
	case RunRecoveryRepositoryMismatch:
		return lang.Text("工作区与本次运行的仓库配置不一致，请核对。", "The workspace does not match the run's repository configuration.")
	}
	if n.Question() != "" {
		return lang.Text("需要补充信息，请查看原问题并答复。", "More information is needed. Review and answer the original question.")
	}
	if failure := n.NotificationCheckFailure(lang); failure != "" {
		return failure
	}
	if n.GateResult != nil && n.GateResult.Decision == "rework" {
		return lang.Text("检查发现问题，请核对后决定是否返工。", "Review the findings and decide whether to request changes.")
	}
	if strings.TrimSpace(n.Error) != "" {
		return lang.Text("节点需要人工处理，请查看运行详情。", "This step needs attention. See the run details.")
	}
	return lang.Text("等待人工确认，请核对本轮结果。", "Review this attempt's results and confirm how to proceed.")
}

// NotificationCheckFailure is shared by initial cards, plain notifications
// and reminders. A terminal human question short-circuits the command gates.
func (n *NodeRun) NotificationCheckFailure(lang locale.Language) string {
	if n == nil || n.Error == "" || (n.GateResult != nil && n.GateResult.Decision == "human") {
		return ""
	}
	if failure := VerificationFailureSummary(n.Error, lang); failure != "" {
		return failure
	}
	// Artifact checks and other checks after a pass may fail without a
	// command wrapper. Never repeat the superseded success verdict.
	if n.GateResult != nil && n.GateResult.Decision == "pass" {
		switch n.Status {
		case "failed":
			return lang.Text("节点执行失败，请查看运行详情。", "Step failed. See the run details.")
		case "waiting_approval":
			return lang.Text("节点需要人工处理，请查看运行详情。", "This step needs attention. See the run details.")
		}
	}
	return ""
}

// NotificationError preserves unrelated diagnostics and never changes the
// original error used by the engine, run details or a later retry.
func (n *NodeRun) NotificationError(lang locale.Language) string {
	if summary := n.NotificationCheckFailure(lang); summary != "" {
		return summary
	}
	return n.Error
}

// Accept one complete diagnostic, optionally prefixed by a checkout name.
// Arbitrary prose (including a negation) must not match by suffix.
var verificationCheckoutPrefix = regexp.MustCompile(`^[a-zA-Z0-9_./-]+ `)

// VerificationFailureSummary returns an empty string for non-gate messages.
func VerificationFailureSummary(message string, lang locale.Language) string {
	message = strings.TrimSpace(message)
	_, gate, ok := strings.Cut(message, "verification ")
	if !ok {
		return ""
	}
	fallback := lang.Text("节点验证未通过，请查看运行详情。", "Verification failed. See the run details.")
	// The engine formats errors as: verification <gate> command %q: %w (%s).
	// Skip the entire quoted command: it can contain every possible error
	// message, not just the branch taken. Do not guess from a truncated script.
	index := strings.Index(gate, ` command "`)
	if index < 0 {
		// The MR verifier emits "verification <gate>: <error>" instead.
		if strings.HasPrefix(message, "verification ") && strings.Contains(gate, ": ") {
			return fallback
		}
		return ""
	}
	quoted := gate[index+len(" command "):]
	cmd, err := strconv.QuotedPrefix(quoted)
	if err != nil {
		return fallback
	}
	rest := quoted[len(cmd):]
	if !strings.HasPrefix(rest, ": ") || !strings.HasSuffix(rest, ")") {
		return fallback
	}
	_, output, ok := strings.Cut(strings.TrimSuffix(rest, ")"), " (")
	if !ok {
		return fallback
	}
	// Do not scan a traceback or accept an arbitrary sentence ending in
	// the expected message.
	output = strings.TrimSpace(output)
	switch verificationCheckoutPrefix.ReplaceAllString(output, "") {
	case "存在未暂存的修改，请核对后重新评审", "存在未暂存的修改":
		return lang.Text("验证未通过，工作区存在未暂存的修改。", "Verification failed: the workspace has unstaged changes.")
	case "请重试评审：缺少评审报告", "缺少评审报告":
		return lang.Text("验证未通过，缺少评审报告。", "Verification failed: the review report is missing.")
	case "工作分支不符，请确认", "工作分支不符":
		return lang.Text("验证未通过，工作分支不符。", "Verification failed: the work branch does not match.")
	default:
		return fallback
	}
}
