package engine

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func loopRetroSignalRun() domain.Run {
	executor := domain.TelemetrySource{Layer: "executor"}
	return domain.Run{Telemetry: []domain.TelemetryEvent{
		{NodeID: "node", Category: "process", Name: "process.finished", Source: executor, Message: "ok"},
		{NodeID: "node", Category: "process", Name: "process.finished", Source: executor, Message: "执行失败"},
		{NodeID: "node", Name: "agent.loop", Message: "第 1 轮"},
		{NodeID: "node", Category: "tool", Name: "tool.call", Phase: "finish"},
		{NodeID: "node", Category: "tool", Name: "tool.call", Phase: "start"},
		{NodeID: "node", Category: "verification", Name: "process.finished", Level: "error"},
		{NodeID: "node", Name: "agent.completed"},
		{NodeID: "node", Category: "process", Name: "process.finished", Source: executor, Message: "ok"},
		{NodeID: "node", Category: "verification", Name: "process.finished", Level: "info"},
		{NodeID: "node", Name: "agent.loop", Message: "第 2 轮"},
		{NodeID: "other", Name: "agent.completed"},
		{NodeID: "other", Name: "agent.loop", Message: "别的节点"},
		{NodeID: "other", Category: "tool", Name: "tool.call", Phase: "finish"},
	}}
}

func TestCollectLoopRetroSignalsCountsOnlyTheNode(t *testing.T) {
	got := collectLoopRetroSignals(loopRetroSignalRun(), "node")
	want := loopRetroSignals{
		completed:     1,
		missingResult: 1, // the executor finish after agent.completed no longer counts
		gatePass:      1,
		gateFail:      1,
		loopStarts:    2,
		toolFinishes:  1,
		loopIssues:    []string{"- Loop：第 1 轮", "- Loop：第 2 轮"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("signals = %+v, want %+v", got, want)
	}
	if empty := collectLoopRetroSignals(loopRetroSignalRun(), "missing"); !reflect.DeepEqual(empty, loopRetroSignals{}) {
		t.Fatalf("unknown node signals = %+v, want zero", empty)
	}
}

func TestBuildLoopRetroRendersCollectedSignals(t *testing.T) {
	body := buildLoopRetro(loopRetroSignalRun(), "node", 2, errors.New("gate failed"), "loop")
	for _, want := range []string{
		"- agent.completed：1\n- 门禁通过 / 失败：1 / 1\n- 工具调用（finish）：1\n- 进入自修正：2\n",
		"## 问题\n\n- Loop：第 1 轮\n- Loop：第 2 轮\n- 执行器有退出 0 但没有 `agent.completed`（可能撞 max-turns / 协议中断）\n",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("retro missing %q:\n%s", want, body)
		}
	}
}

func TestBuildLoopRetroHumanRequestIsNotAFailure(t *testing.T) {
	result := &domain.GateResult{
		Decision: "human", Reason: "尚未选择交付方式",
		ActionRequired: "请选择：\n- 准备发版\n- 仅提交变更",
	}
	run := domain.Run{
		Nodes: map[string]*domain.NodeRun{"choice": {Status: "running", GateResult: result}},
		Telemetry: []domain.TelemetryEvent{
			{NodeID: "choice", Category: "process", Name: "process.finished", Source: domain.TelemetrySource{Layer: "executor"}, Message: "执行器退出 0"},
			{NodeID: "choice", Name: "gate.submit.received", Attributes: map[string]any{"decision": "human"}},
			{NodeID: "choice", Name: "agent.loop", Phase: "finish", Message: "门禁失败策略为 human，跳过自修正"},
		},
	}
	err, action, _ := applyGateResult(result, "")
	body := buildLoopRetro(run, "choice", 1, err, action)
	for _, want := range []string{"等待人工确认", result.Reason, result.ActionRequired} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in human request:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"最终结果", "最后错误", "未通过", "max-turns", "协议中断", "失败策略", "onFailure", "agent requested human confirmation"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("unexpected %q in human request:\n%s", unwanted, body)
		}
	}
}

func TestBuildLoopRetroFailureEscalatedToHumanKeepsDiagnostics(t *testing.T) {
	for _, result := range []*domain.GateResult{nil, {Decision: "pass"}} {
		run := domain.Run{Nodes: map[string]*domain.NodeRun{"check": {GateResult: result}}}
		body := buildLoopRetro(run, "check", 1, errors.New("verification failed"), "human")
		for _, want := range []string{"最终结果：未通过", "verification failed", "onFailure=human"} {
			if !strings.Contains(body, want) {
				t.Fatalf("missing %q for gate result %+v:\n%s", want, result, body)
			}
		}
	}
}
