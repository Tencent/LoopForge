package evolution

import (
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

// A repeated signal is workflow-level evidence, not proof of which agent
// caused a failure. Add a check at handoffs, never change routing or policy.
// The instruction vocabulary is fixed. Neither log text nor model output
// may become executable instructions, even in an approved draft.
func recurringChecks(wf domain.WorkflowDefinition, b domain.EvoBenchmark) ([]AssetImpact, string) {
	if b.ProjectID != wf.ProjectID || b.WorkflowID != wf.ID || b.Version < 1 || len(b.Examples) < 2 || len(b.Examples) > 3 {
		return nil, ""
	}
	type signal struct {
		label, instruction string
		count              int
	}
	signals := []signal{
		{label: "流程失败", instruction: "交付前复核输入、必要条件和每项任务的实际结果，不把未完成项标为通过。"},
		{label: "验收未通过", instruction: "按验收要求逐一检查文件、字段和输出格式，标注实际值与未满足项。"},
		{label: "审批打回", instruction: "提交审批前列出变更范围、验证证据与待确认事项，保留原审批步骤。"},
		{label: "返工或重试", instruction: "交接前检查上下游输入输出是否一致，标注缺失项和复现条件。"},
		{label: "审查发现问题", instruction: "复核受影响路径与边界条件，为修复项附上回归验证结果。"},
		{label: "评测发现问题", instruction: "逐项核对评测要求和交付物，说明未验证的风险。"},
	}
	issues, runs := map[string]bool{}, map[string]bool{}
	for _, ex := range b.Examples {
		m := ex.Outcome
		if ex.Revision != wf.Revision || ex.WorkflowVersion != wf.Version || ex.IssueID == "" || ex.RunID == "" || issues[ex.IssueID] || runs[ex.RunID] ||
			(m.Status != "failed" && m.Status != "succeeded") {
			return nil, ""
		}
		issues[ex.IssueID], runs[ex.RunID] = true, true
		for i, hit := range []bool{m.Status == "failed", m.Checks > m.PassedChecks, m.Rejections > 0, m.Reworks > 0 || m.Retries > 0, m.Findings > 0, m.EvalFindings > 0} {
			if hit {
				signals[i].count++
			}
		}
	}
	var impacts []AssetImpact
	var extra strings.Builder
	for _, s := range signals {
		if s.count < 2 {
			continue
		}
		impacts = append(impacts, AssetImpact{Kind: "benchmark", Name: fmt.Sprintf("%s · %d/%d 个需求", s.label, s.count, len(issues)),
			Node: fmt.Sprintf("评测 v%d · 角色交付与提审步骤", b.Version), Edited: b.CreatedAt})
		extra.WriteString(s.instruction)
	}
	return impacts, extra.String()
}

func markHandoffs(wf domain.WorkflowDefinition, affected map[string]bool) {
	outgoing, approvals, handoffs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, n := range wf.Nodes {
		if n.Type == "approval" {
			approvals[n.ID] = true
		}
	}
	for _, e := range wf.Edges {
		outgoing[e.Source] = true
		if approvals[e.Target] {
			handoffs[e.Source] = true
		}
	}
	for _, n := range wf.Nodes {
		if n.Type == "agent" && !domain.IsPreviewBuildAgent(n.AgentID) && (!outgoing[n.ID] || handoffs[n.ID]) {
			affected[n.ID] = true
		}
	}
}
