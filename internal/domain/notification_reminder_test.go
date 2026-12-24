package domain

import (
	"fmt"
	"strings"
	"testing"

	"agentflow/internal/locale"
)

func TestWaitingReminderReasonDoesNotQuoteCommandOrOutput(t *testing.T) {
	command := "set -eu\npython3 - <<'PY'\nraise SystemExit(\"缺少评审报告\")\nraise SystemExit(\"存在未暂存的修改\")\nPY"
	failure := func(output string) string {
		return fmt.Sprintf("verification check command %q: exit status 1 (%s)", command, output)
	}
	for _, tc := range []struct{ msg, want string }{
		{failure("repo 存在未暂存的修改，请核对后重新评审"), "验证未通过，工作区存在未暂存的修改。"},
		{failure("请重试评审：缺少评审报告"), "验证未通过，缺少评审报告。"},
		{failure("repo 工作分支不符，请确认"), "验证未通过，工作分支不符。"},
		{failure("no command output"), "节点验证未通过，请查看运行详情。"},
		{failure("依赖服务不可用，工作区不存在未暂存的修改"), "节点验证未通过，请查看运行详情。"},
		{failure("不是缺少评审报告"), "节点验证未通过，请查看运行详情。"},
		{failure("不能确认工作分支不符"), "节点验证未通过，请查看运行详情。"},
		{failure("print('缺少评审报告')\nunknown"), "节点验证未通过，请查看运行详情。"},
		{failure("app-1.2 存在未暂存的修改"), "验证未通过，工作区存在未暂存的修改。"},
		{"Which verification method should be used?", "节点需要人工处理，请查看运行详情。"},
		{failure("Traceback:\nraise SystemExit('缺少评审报告')\ntoken=secret"), "节点验证未通过，请查看运行详情。"},
		{"verification check command \"raise SystemExit('缺少评审报告')…", "节点验证未通过，请查看运行详情。"},
		{"unexpected shell output\ncat .env", "节点需要人工处理，请查看运行详情。"},
	} {
		step := NodeRun{Status: "waiting_approval", Error: tc.msg, GateResult: &GateResult{Decision: "pass", Summary: "all good"}}
		if got := step.WaitingReminderReason(locale.Chinese); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	step := NodeRun{Status: "waiting_approval", Activity: "等待人工确认", Error: "agent requested human confirmation: Which verification method should be used?", GateResult: &GateResult{Decision: "human", ActionRequired: "python3 secret.py"}}
	if got := step.WaitingReminderReason(locale.Chinese); !strings.Contains(got, "需要补充信息") || strings.Contains(got, "secret") {
		t.Fatal(got)
	}
	step.RecoveryState = RunRecoveryRetryDecision
	if got := step.WaitingReminderReason(locale.English); !strings.Contains(got, "turn limit") {
		t.Fatal(got)
	}
}
