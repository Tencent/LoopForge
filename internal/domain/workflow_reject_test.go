package domain

import (
	"strings"
	"testing"
)

func TestValidateWorkflowRejectTargets(t *testing.T) {
	chain := func(rejectTo string) WorkflowDefinition {
		return WorkflowDefinition{
			Nodes: []WorkflowNode{{ID: "a", Name: "实现"}, {ID: "g", Name: "门禁", RejectTo: rejectTo}, {ID: "b", Name: "完成验收"}, {ID: "x", Name: "旁路"}},
			Edges: []WorkflowEdge{{Source: "a", Target: "g"}, {Source: "g", Target: "b"}},
		}
	}
	if err := ValidateWorkflowRejectTargets(chain("a")); err != nil {
		t.Fatalf("upstream target must pass: %v", err)
	}
	if err := ValidateWorkflowRejectTargets(chain("")); err != nil {
		t.Fatalf("no target must pass: %v", err)
	}
	for target, want := range map[string]string{"b": "不在它的上游", "g": "不能打回到自己", "x": "不在它的上游", "ghost": "不存在"} {
		err := ValidateWorkflowRejectTargets(chain(target))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("rejectTo=%s: err=%v, want %q", target, err, want)
		}
	}
	// Ancestors across several hops and a diamond still count.
	wf := WorkflowDefinition{
		Nodes: []WorkflowNode{{ID: "s"}, {ID: "l"}, {ID: "r"}, {ID: "j", RejectTo: "s"}},
		Edges: []WorkflowEdge{{Source: "s", Target: "l"}, {Source: "s", Target: "r"}, {Source: "l", Target: "j"}, {Source: "r", Target: "j"}},
	}
	if err := ValidateWorkflowRejectTargets(wf); err != nil {
		t.Fatalf("multi-hop ancestor must pass: %v", err)
	}
}

func TestValidateWorkflowReworkTargets(t *testing.T) {
	base := func(targets ...string) WorkflowDefinition {
		return WorkflowDefinition{
			Nodes: []WorkflowNode{
				{ID: "s"}, {ID: "d"},
				{ID: "triage", Name: "分析", RejectTo: "s", ReworkTargets: targets},
			},
			Edges: []WorkflowEdge{{Source: "s", Target: "d"}, {Source: "d", Target: "triage"}},
		}
	}
	if err := ValidateWorkflowRejectTargets(base("d")); err != nil {
		t.Fatalf("upstream rework target must pass: %v", err)
	}
	for _, tc := range []struct {
		targets []string
		want    string
	}{
		{[]string{"triage"}, "不能打回到自己"},
		{[]string{"ghost"}, "不存在"},
		{[]string{"s", "s"}, "重复"},
		{[]string{""}, "空目标"},
		{[]string{"s"}, "不应重复默认 rejectTo"},
	} {
		err := ValidateWorkflowRejectTargets(base(tc.targets...))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("reworkTargets=%v: err=%v, want %q", tc.targets, err, tc.want)
		}
	}
	missingDefault := base("d")
	missingDefault.Nodes[2].RejectTo = ""
	if err := ValidateWorkflowRejectTargets(missingDefault); err == nil || !strings.Contains(err.Error(), "rejectTo") {
		t.Fatalf("reworkTargets without rejectTo must fail: %v", err)
	}
}
