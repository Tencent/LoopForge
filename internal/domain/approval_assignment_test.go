package domain

import (
	"strings"
	"testing"
)

func TestWorkflowApprovalAssignmentValidation(t *testing.T) {
	valid := ApprovalPolicy{UserIDs: []int64{7, 11}, Duties: []string{"testing", "发布评审"}}
	for _, tc := range []struct {
		name   string
		kind   string
		policy ApprovalPolicy
		want   string
	}{
		{name: "legacy agent", kind: "agent"},
		{name: "multiple valid assignments", kind: "approval", policy: valid},
		{name: "policy on script", kind: "script", policy: valid, want: "只有人工确认节点"},
		{name: "duplicate members", kind: "approval", policy: ApprovalPolicy{UserIDs: []int64{7, 7}}, want: "不同的有效用户"},
		{name: "missing member id", kind: "approval", policy: ApprovalPolicy{UserIDs: []int64{0}}, want: "不同的有效用户"},
		{name: "duplicate duties", kind: "approval", policy: ApprovalPolicy{Duties: []string{"testing", "testing"}}, want: "不重复"},
		{name: "embedded separator", kind: "approval", policy: ApprovalPolicy{Duties: []string{"开发，测试"}}, want: "不含逗号"},
		{name: "embedded line break", kind: "approval", policy: ApprovalPolicy{Duties: []string{"发布\n测试"}}, want: "控制字符"},
		{name: "untrimmed duty", kind: "approval", policy: ApprovalPolicy{Duties: []string{" testing"}}, want: "不重复"},
		{name: "long duty", kind: "approval", policy: ApprovalPolicy{Duties: []string{strings.Repeat("测", 41)}}, want: "40 字"},
		{name: "too many duties", kind: "approval", policy: ApprovalPolicy{Duties: make([]string, 21)}, want: "最多可以设置 20 个职责"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := WorkflowDefinition{Nodes: []WorkflowNode{{ID: "review", Type: tc.kind, Approval: tc.policy}}}
			err := ValidateWorkflowApprovals(workflow)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}
