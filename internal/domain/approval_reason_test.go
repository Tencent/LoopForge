package domain

import (
	"strings"
	"testing"
)

func TestApprovalWaitReason(t *testing.T) {
	run := Run{WorkflowSnapshot: WorkflowDefinition{
		Name: "通用后端交付 LOOP",
		Nodes: []WorkflowNode{
			{ID: "impl", Name: "代码实现"}, {ID: "test", Name: "测试"},
			{ID: "gate", Name: "上线确认", Type: "approval", RejectTo: "impl", TaskPrompt: "检查测试报告和 MR 改动范围"},
			{ID: "release", Name: "发布"},
		},
		Edges: []WorkflowEdge{{Source: "impl", Target: "gate"}, {Source: "test", Target: "gate"}, {Source: "gate", Target: "release"}},
	}}
	run.Nodes = map[string]*NodeRun{"impl": {Status: "succeeded"}, "test": {Status: "succeeded"}}
	got := ApprovalWaitReason(run, "gate")
	want := "LOOP「通用后端交付 LOOP」在这一步设置了人工门禁：「代码实现」、「测试」已完成，需要有权限的成员检查结果后确认，确认后继续「发布」；不通过可打回到「代码实现」重做。确认要求：检查测试报告和 MR 改动范围"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}

	run.Nodes["impl"].Status = "skipped"
	want = strings.Replace(want, "「代码实现」、", "", 1)
	if got := ApprovalWaitReason(run, "gate"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}

	run.WorkflowSnapshot.Edges = nil
	run.WorkflowSnapshot.Nodes[2].TaskPrompt = ""
	run.WorkflowSnapshot.Nodes[2].RejectTo = ""
	if got := ApprovalWaitReason(run, "gate"); !strings.Contains(got, "「测试」已完成") || !strings.Contains(got, "确认后继续「发布」") || strings.Contains(got, "确认要求") {
		t.Fatalf("list-order fallback: %s", got)
	}
	if ApprovalWaitReason(run, "missing") != "" {
		t.Fatal("unknown node must yield empty reason")
	}
}

func TestApprovalWaitReasonFallbacks(t *testing.T) {
	run := Run{WorkflowSnapshot: WorkflowDefinition{
		Nodes: []WorkflowNode{{ID: "gate", Type: "approval"}},
	}}
	want := "该 LOOP在这一步设置了人工门禁，需要有权限的成员确认，确认后运行结束。"
	if got := ApprovalWaitReason(run, "gate"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}

	run.WorkflowSnapshot = WorkflowDefinition{
		Name:  "  ",
		Nodes: []WorkflowNode{{ID: "gate", RejectTo: "ghost"}, {ID: "next", Name: "  "}},
	}
	want = "该 LOOP在这一步设置了人工门禁，需要有权限的成员确认，确认后继续「next」；不通过可打回到「ghost」重做。"
	if got := ApprovalWaitReason(run, "gate"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestApprovalNeighborsIgnoresEmptyEdgeEnds(t *testing.T) {
	wf := WorkflowDefinition{
		Nodes: []WorkflowNode{{ID: "a", Name: "甲"}, {ID: "gate"}, {ID: "b", Name: "乙"}},
		Edges: []WorkflowEdge{{Source: "", Target: "gate"}, {Source: "gate", Target: ""}, {Source: "a", Target: "gate"}},
	}
	run := Run{WorkflowSnapshot: wf, Nodes: map[string]*NodeRun{"a": {Status: "succeeded"}}}
	up, down := approvalNeighbors(run, 1)
	if strings.Join(up, ",") != "「甲」" || len(down) != 0 {
		t.Fatalf("up=%v down=%v", up, down)
	}
	if got := approvalSOPLabel(" 交付 "); got != "LOOP「交付」" {
		t.Fatalf("sop label: %s", got)
	}
}
