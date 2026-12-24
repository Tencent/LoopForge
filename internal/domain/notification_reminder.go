package domain

import (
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
	if strings.Contains(n.Error, "verification ") {
		return verificationReminderReason(n.Error, lang)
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
	if n.GateResult != nil && n.GateResult.Decision == "rework" {
		return lang.Text("检查发现问题，请核对后决定是否返工。", "Review the findings and decide whether to request changes.")
	}
	if strings.TrimSpace(n.Error) != "" {
		return lang.Text("节点需要人工处理，请查看运行详情。", "This step needs attention. See the run details.")
	}
	return lang.Text("等待人工确认，请核对本轮结果。", "Review this attempt's results and confirm how to proceed.")
}

func verificationReminderReason(message string, lang locale.Language) string {
	fallback := lang.Text("节点验证未通过，请查看运行详情。", "Verification failed. See the run details.")
	// The engine formats errors as: verification <gate> command %q: %w (%s).
	// Skip the entire quoted command: it can contain every possible error
	// message, not just the branch taken. Do not guess from a truncated script.
	_, quoted, ok := strings.Cut(message, " command ")
	if !ok || !strings.HasPrefix(quoted, `"`) {
		return fallback
	}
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
	// Match only a final diagnostic, not source lines in a traceback.
	output = strings.TrimSpace(output)
	switch {
	case strings.HasSuffix(output, "存在未暂存的修改，请核对后重新评审"), strings.HasSuffix(output, "存在未暂存的修改"):
		return lang.Text("验证未通过，工作区存在未暂存的修改。", "Verification failed: the workspace has unstaged changes.")
	case strings.HasSuffix(output, "缺少评审报告"):
		return lang.Text("验证未通过，缺少评审报告。", "Verification failed: the review report is missing.")
	case strings.HasSuffix(output, "工作分支不符，请确认"), strings.HasSuffix(output, "工作分支不符"):
		return lang.Text("验证未通过，工作分支不符。", "Verification failed: the work branch does not match.")
	default:
		return fallback
	}
}
