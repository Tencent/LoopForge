package engine

import (
	"agentflow/internal/domain"
	"strings"
	"testing"
)

// The operator's note reaches the node once, in the human-context section:
// the copy composeHumanFeedback folded into the retried node's feedback is
// dropped when the prompt is rendered.
func TestHumanContextReachesTheNodeOnce(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{{Source: "source", Target: "report"}}}
	node := domain.WorkflowNode{ID: "report"}
	note := "把结论写成人话，别贴原始 JSON"
	role := &domain.AgentDefinition{Prompt: "完成分析"}
	// The retried node: its feedback already carries the note through
	// composeHumanFeedback, and run.HumanContext holds the same text.
	run := domain.Run{Input: "整理数据", HumanContext: note,
		Nodes: map[string]*domain.NodeRun{"report": {Feedback: composeHumanFeedback("补充信息，重跑当前节点", note)}}}
	if got := applyPromptPlaceholders(nil, wf, node, role, run); strings.Count(got, note) != 1 {
		t.Fatalf("human context must appear once: %s", got)
	}
	// A later node whose feedback does not carry the note still receives it.
	run.Nodes = map[string]*domain.NodeRun{"report": {Feedback: "上一轮失败"}}
	if got := applyPromptPlaceholders(nil, wf, node, role, run); strings.Count(got, note) != 1 || !strings.Contains(got, "## 人工补充上下文") {
		t.Fatalf("human context must reach a node without feedback: %s", got)
	}
	// Notes accumulate with "---"; each of them reaches the node once.
	older, newer := "第一轮的补充", "第二轮的补充"
	run.HumanContext = older + "\n\n---\n" + newer
	run.Nodes = map[string]*domain.NodeRun{"report": {Feedback: composeHumanFeedback("", newer)}}
	got := applyPromptPlaceholders(nil, wf, node, role, run)
	if strings.Count(got, newer) != 1 || !strings.Contains(got, older) {
		t.Fatalf("every accumulated note must appear once: %s", got)
	}
	// A note whose text also appears elsewhere in the prompt, such as the run
	// input, still reaches the node as an operator note.
	run.Input = "整理数据，" + note
	run.HumanContext = note
	run.Nodes = map[string]*domain.NodeRun{"report": {Feedback: composeHumanFeedback("补充信息，重跑当前节点", note)}}
	got = applyPromptPlaceholders(nil, wf, node, role, run)
	if strings.Count(got, note) != 2 || !strings.Contains(got, "## 人工补充上下文") || !strings.Contains(got, "补充信息，重跑当前节点") {
		t.Fatalf("an operator note repeated in the input must keep its section: %s", got)
	}
}

func TestRetryFeedbackPreservesReasonWhenNotesOverlap(t *testing.T) {
	const first = "按接口文档核对"
	const second = first + "超时字段"
	history := first + humanContextSeparator + second
	for _, reason := range []string{"再次重试", "", "保留原话\n\n" + humanContextLabel + first, "保留原话\n\n" + humanContextLabel + first + "\n引文结束"} {
		got := feedbackWithoutHumanContext(composeHumanFeedback(reason, second), history)
		if got != reason {
			t.Errorf("reason %q became %q", reason, got)
		}
	}
	feedback := "按原文处理\n\n" + humanContextLabel + second + "，其余照旧"
	if got := feedbackWithoutHumanContext(feedback, history); got != feedback {
		t.Errorf("feedback without an appended note was changed to %q", got)
	}
}

// A role node's brief comes from the role prompt alone: the node's taskPrompt
// (an approval node's 「需要确认什么」) never reaches it, while the run input
// and upstream output always do, exactly once.
func TestRunContextReachesRolesAndNodeTaskPromptDoesNot(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{{Source: "source", Target: "report"}}}
	node := domain.WorkflowNode{ID: "report", TaskPrompt: "撰写中文简报"}
	run := domain.Run{Input: "验证图片、PPT 和网页", Nodes: map[string]*domain.NodeRun{"source": {Output: "已完成前置调研"}}}
	for _, role := range []*domain.AgentDefinition{nil, {Name: "分析师"}, {Prompt: "完成分析"}, {Prompt: "{{input}}\n{{upstream}}"}} {
		got := applyPromptPlaceholders(nil, wf, node, role, run)
		if strings.Contains(got, node.TaskPrompt) || strings.Contains(got, "本节点任务") {
			t.Fatalf("node taskPrompt must not reach a role node: %s", got)
		}
		for _, content := range []string{run.Input, "已完成前置调研"} {
			if strings.Count(got, content) != 1 {
				t.Fatalf("run context must appear exactly once (%q): %s", content, got)
			}
		}
	}
}

func TestNodePromptAppendsOnlyToAgentTaskbook(t *testing.T) {
	t.Parallel()
	role := &domain.AgentDefinition{Name: "同一角色", Prompt: "负责通用检查"}
	run := domain.Run{}
	first := applyPromptPlaceholders(nil, domain.WorkflowDefinition{}, domain.WorkflowNode{ID: "small", Type: "agent", NodePrompt: "只检查小流量配置"}, role, run)
	second := applyPromptPlaceholders(nil, domain.WorkflowDefinition{}, domain.WorkflowNode{ID: "large", Type: "agent", NodePrompt: "只检查大流量配置"}, role, run)
	if !strings.Contains(first, "## 本节点补充要求\n\n只检查小流量配置") || strings.Contains(first, "只检查大流量配置") {
		t.Fatalf("first node prompt was not isolated: %s", first)
	}
	if !strings.Contains(second, "## 本节点补充要求\n\n只检查大流量配置") || strings.Contains(second, "只检查小流量配置") {
		t.Fatalf("second node prompt was not isolated: %s", second)
	}
	approval := applyPromptPlaceholders(nil, domain.WorkflowDefinition{}, domain.WorkflowNode{ID: "review", Type: "approval", TaskPrompt: "确认结果", NodePrompt: "不应注入"}, role, run)
	if strings.Contains(approval, "不应注入") {
		t.Fatalf("approval node received execution prompt: %s", approval)
	}
}

func TestPromptArtifactPlaceholderIgnoresStaleArtifacts(t *testing.T) {
	t.Parallel()
	for _, edge := range []domain.WorkflowEdge{
		{Source: "source", Target: "report"},
		{Source: "source", Target: "report", Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"small"}}},
	} {
		wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{edge}}
		node := domain.WorkflowNode{ID: "report"}
		run := domain.Run{WorkflowSnapshot: wf, Nodes: map[string]*domain.NodeRun{
			"source": {Status: "succeeded", Attempt: 2},
		}, Artifacts: []domain.Artifact{
			{NodeID: "source", Attempt: 1, Name: "classification", Content: "old report"},
			{NodeID: "source", Attempt: 2, Name: "classification", Content: "new report"},
		}}
		role := &domain.AgentDefinition{Prompt: "{{artifact.source.classification}}"}
		got := applyPromptPlaceholders(nil, wf, node, role, run)
		if strings.Contains(got, "old report") || !strings.Contains(got, "new report") {
			t.Fatalf("conditional=%t prompt artifact selection = %q", edge.Condition != nil, got)
		}
	}
}
