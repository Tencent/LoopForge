package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestApplyGateResultDistinguishesTerminalDecisions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		decision     string
		rejectTarget string
		action       string
		rework       bool
		hasError     bool
	}{
		{decision: "pass"},
		{decision: "rework", rejectTarget: "implement", action: "reject", rework: true, hasError: true},
		{decision: "fail", action: "fail", hasError: true},
		{decision: "human", action: "human", hasError: true},
	}
	for _, tt := range tests {
		t.Run(tt.decision, func(t *testing.T) {
			node := domain.WorkflowNode{RejectTo: tt.rejectTarget}
			err, action, rework := applyGateResult(&domain.GateResult{Decision: tt.decision, Reason: "reason"}, node)
			if (err != nil) != tt.hasError || action != tt.action || rework != tt.rework {
				t.Fatalf("err=%v action=%q rework=%v", err, action, rework)
			}
		})
	}
}

func TestApplyGateResultDegradesReworkWithoutTarget(t *testing.T) {
	t.Parallel()
	err, action, rework := applyGateResult(&domain.GateResult{Decision: "rework", Reason: "upstream must fix inputs"}, domain.WorkflowNode{})
	if err == nil || action != "fail" || rework {
		t.Fatalf("rework without rejectTo must degrade to fail: err=%v action=%q rework=%v", err, action, rework)
	}
	if !strings.Contains(err.Error(), "no rework target") || !strings.Contains(err.Error(), "upstream must fix inputs") {
		t.Fatalf("degraded error should explain the missing target and keep the agent reason: %v", err)
	}
}

func TestApplyGateResultUsesChosenReworkTarget(t *testing.T) {
	t.Parallel()
	node := domain.WorkflowNode{RejectTo: "backend", ReworkTargets: []string{"frontend", "design"}}
	err, action, rework := applyGateResult(&domain.GateResult{Decision: "rework", Target: "design", Reason: "contract gap", ActionRequired: "fix the API contract"}, node)
	if err == nil || action != "reject" || !rework || !strings.Contains(err.Error(), "design") || !strings.Contains(err.Error(), "fix the API contract") {
		t.Fatalf("chosen target must reject upstream: err=%v action=%q rework=%v", err, action, rework)
	}
	if err, action, rework = applyGateResult(&domain.GateResult{Decision: "rework", Reason: "who fixes it?"}, node); err == nil || action != "fail" || rework {
		t.Fatalf("multiple targets without a choice must fail: err=%v action=%q rework=%v", err, action, rework)
	}
	if err, action, rework = applyGateResult(&domain.GateResult{Decision: "rework", Target: "spec", Reason: "wrong target"}, node); err == nil || action != "fail" || rework {
		t.Fatalf("unknown target must fail: err=%v action=%q rework=%v", err, action, rework)
	}
}

func TestReworkTargetListIncludesDefaultAndExtras(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{
		{ID: "backend", Name: "后端实现"},
		{ID: "design", Name: "技术设计"},
	}}
	node := domain.WorkflowNode{RejectTo: "backend", ReworkTargets: []string{"design"}}
	got := reworkTargetList(wf, node, locale.Chinese)
	if !strings.Contains(got, "backend（后端实现）") || !strings.Contains(got, "design（技术设计）") {
		t.Fatalf("rework target list = %q", got)
	}
}

func TestSubmitGateInstructionExplainsReworkAvailability(t *testing.T) {
	t.Parallel()
	withTarget := appendSubmitGateInstruction(locale.Chinese, "task", "implement", false)
	for _, want := range []string{"pass", "rework", "fail", "human", "implement"} {
		if !strings.Contains(withTarget, want) {
			t.Fatalf("instruction missing %q:\n%s", want, withTarget)
		}
	}
	withoutTarget := appendSubmitGateInstruction(locale.Chinese, "task", "", false)
	if !strings.Contains(withoutTarget, "rework：本节点没有配置返工目标，不可选择") {
		t.Fatalf("missing no-target warning:\n%s", withoutTarget)
	}
}

func TestSubmitGateRetryInstructionCoversCursor(t *testing.T) {
	t.Parallel()
	retry := appendSubmitGateInstruction(locale.Chinese, "请从刚才中断的位置继续执行。", "", true)
	for _, want := range []string{"agentflow-gate-submit_gate_result", "不要根据进程命令行有没有 --mcp-config 判断工具是否存在"} {
		if !strings.Contains(retry, want) {
			t.Fatalf("retry instruction missing %q:\n%s", want, retry)
		}
	}
	if first := appendSubmitGateInstruction(locale.Chinese, "task", "", false); !strings.Contains(first, "agentflow-gate-submit_gate_result") {
		t.Fatalf("instruction missing the Cursor tool name:\n%s", first)
	}
}

func TestEnglishGateInstructionSupportsRetryAndRework(t *testing.T) {
	t.Parallel()
	for _, retry := range []bool{false, true} {
		prompt := appendSubmitGateInstruction(locale.English, "Check this work item", "implement", retry)
		for _, want := range []string{"submit_gate_result", "actionRequired", "route", "English"} {
			if locale.ContainsHan(prompt) || !strings.Contains(prompt, want) {
				t.Fatalf("gate prompt with retry=%v is missing %q: %s", retry, want, prompt)
			}
		}
	}
}

func TestReadGateResultRequiresHumanAction(t *testing.T) {
	t.Parallel()
	workspace := t.TempDir()
	path := ".agentflow/gate-results/human/attempt-1.json"
	target := filepath.Join(workspace, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(`{"decision":"human","reason":"evidence is ambiguous"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGateResult(workspace, path); err == nil || !strings.Contains(err.Error(), "actionRequired") {
		t.Fatalf("human result without requested action must fail validation: %v", err)
	}
	if err := os.WriteFile(target, []byte(`{"decision":"human","reason":"evidence is ambiguous","actionRequired":"confirm whether the exception is acceptable"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := readGateResult(workspace, path)
	if err != nil || result.ActionRequired == "" {
		t.Fatalf("valid human result=%+v err=%v", result, err)
	}
	if err := os.WriteFile(target, []byte(`{"decision":"rework","reason":"send it back","route":"small"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readGateResult(workspace, path); err == nil || !strings.Contains(err.Error(), "route is only valid") {
		t.Fatalf("rework route must fail validation: %v", err)
	}
}
