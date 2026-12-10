package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Cursor reports every paragraph of the turn joined as its result. A reply
// that opened with a plan before calling tools must be judged by the text
// written after the tools, as the other CLIs report it.
func TestAssistantProgressTextJudgesTextAfterLastToolCall(t *testing.T) {
	answer := "仓库：登记 1 个 GitHub 仓库，默认分支 main。\n\n成员：只有负责人 alice。"
	plan := "我先查本项目的代码仓库和成员，再分段总结。"
	cases := []struct {
		name     string
		message  string
		events   []domain.AssistantActivityEvent
		progress bool
	}{
		{
			name:    "plan, tools, answer joined by Cursor",
			message: plan + answer,
			events: []domain.AssistantActivityEvent{
				{Kind: "text", Text: plan},
				{Kind: "tool", Tool: "agentflow__repositories_list"},
				{Kind: "toolDone"},
				{Kind: "thinking", Text: "整理结果"},
				{Kind: "text", Text: answer},
			},
		},
		{
			name:     "plan then tools without any answer",
			message:  plan,
			events:   []domain.AssistantActivityEvent{{Kind: "text", Text: plan}, {Kind: "tool", Tool: "Read"}, {Kind: "toolDone"}},
			progress: true,
		},
		{
			name:    "text after the last tool is itself a progress note",
			message: plan + "接下来我会修改 store.py 并补测试。",
			events: []domain.AssistantActivityEvent{
				{Kind: "text", Text: plan},
				{Kind: "tool", Tool: "Read"},
				{Kind: "text", Text: "接下来我会修改 store.py 并补测试。"},
			},
			progress: true,
		},
		{
			name:     "no tool call judges the whole reply",
			message:  "稍等，我先检查一下。",
			events:   []domain.AssistantActivityEvent{{Kind: "text", Text: "稍等，我先检查一下。"}},
			progress: true,
		},
		{
			name:    "subagent tools do not hide Main Bot's answer",
			message: plan + answer,
			events: []domain.AssistantActivityEvent{
				{Kind: "text", Text: plan},
				{Kind: "tool", Tool: "Agent", ID: "dispatch-1"},
				{Kind: "tool", Tool: "Read", Parent: "dispatch-1"},
				{Kind: "agentText", Text: "我先读取文件", Parent: "dispatch-1"},
				{Kind: "toolDone", ID: "dispatch-1"},
				{Kind: "text", Text: answer},
				{Kind: "tool", Tool: "Grep", Parent: "dispatch-1"},
			},
		},
		{
			name:     "a CLI notice after the tools is not an answer",
			message:  plan,
			events:   []domain.AssistantActivityEvent{{Kind: "text", Text: plan}, {Kind: "tool", Tool: "Read"}, {Kind: "text", Text: cliBashNotice}},
			progress: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := assistantProgressOnly(assistantProgressText(tc.message, tc.events), nil); got != tc.progress {
				t.Fatalf("progress-only = %v, want %v (judged %q)", got, tc.progress, assistantProgressText(tc.message, tc.events))
			}
		})
	}
}

// End to end through the chat handler: a CLI that streams a plan, calls a
// tool, streams the answer and then reports all of it joined (as Cursor
// does) must finish in one run. Before the fix the joined result was taken
// for a progress note, the CLI ran again and the answer was stored twice.
func TestAssistantJoinedResultAfterToolsIsNotRetriedAsProgress(t *testing.T) {
	h, user := workbenchFixture(t)
	bin := filepath.Join(t.TempDir(), "codebuddy")
	script := `#!/bin/sh
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"我先查看项目里的 LOOP。"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"list-1","name":"mcp__agentflow__workflows_list","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"list-1","content":"[]"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"项目中有后端研发 LOOP，共四个节点。\n\n建议直接用它派发需求。"}]}}
{"type":"result","result":"我先查看项目里的 LOOP。项目中有后端研发 LOOP，共四个节点。\n\n建议直接用它派发需求。"}
JSON
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	sid := "joined-progress"
	body, _ := json.Marshal(assistantRequest{SessionID: sid, ProjectID: "workbench", Messages: []assistantMessage{{Role: "user", Content: "先说一句你要做什么，然后查看已有 LOOP，分 2 段说明"}}})
	c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBuffer(body))
	h.startGeneration(c)
	if rec.Code != 202 {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		g, _ := h.repo.AssistantGeneration(user.ID, sid)
		if g.Status == "completed" {
			break
		}
		if g.Status != "running" || time.Now().After(deadline) {
			// Before the fix: retried as progress until 模型连续只返回进度说明.
			t.Fatalf("generation %s: %s", g.Status, g.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	saved, ok := h.repo.AssistantSession(user.ID, sid)
	if !ok || len(saved.Messages) != 2 {
		t.Fatalf("saved session: %+v", saved)
	}
	var stored struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(saved.Messages[1].Content), &stored); err != nil {
		t.Fatal(err)
	}
	if strings.Count(stored.Message, "共四个节点") != 1 || !strings.Contains(stored.Message, "我先查看项目里的 LOOP。") {
		t.Fatalf("stored reply = %q", stored.Message)
	}
	for _, event := range saved.Messages[1].Activity {
		if event.Kind == "status" && strings.Contains(event.Text, "继续执行尚未完成的步骤") {
			t.Fatalf("progress retry status recorded: %+v", saved.Messages[1].Activity)
		}
	}
}

// The plan-only case still continues: text before the tools and nothing
// after them is a progress note even when the CLI streamed it.
func TestAssistantPlanBeforeToolsWithoutAnswerStillContinues(t *testing.T) {
	h, user := workbenchFixture(t)
	// Count only reply runs: the background title summary uses the CLI too.
	h.titleSummary = func(context.Context, domain.User, string) (string, error) { return "", nil }
	dir := t.TempDir()
	counter := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "codebuddy")
	script := `#!/bin/sh
n=0
if [ -f '` + counter + `' ]; then read -r n < '` + counter + `'; fi
n=$((n + 1))
echo "$n" > '` + counter + `'
if [ "$n" -gt 1 ]; then
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"项目中有后端研发 LOOP，共四个节点。"}]}}
{"type":"result","result":"项目中有后端研发 LOOP，共四个节点。"}
JSON
exit 0
fi
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"我先查看项目里的 LOOP。"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"list-1","name":"mcp__agentflow__workflows_list","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"list-1","content":"[]"}]}}
{"type":"result","result":"我先查看项目里的 LOOP。"}
JSON
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	h.generate = nil
	body, _ := json.Marshal(assistantRequest{SessionID: "plan-only", ProjectID: "workbench", Messages: []assistantMessage{{Role: "user", Content: "查看已有 LOOP 并给出结果"}}})
	c, rec := workbenchContext(user, "POST", "/api/assistant/chat", bytes.NewBuffer(body))
	h.chat(c)
	calls, _ := os.ReadFile(counter)
	if rec.Code != 200 || strings.TrimSpace(string(calls)) != "2" || !strings.Contains(rec.Body.String(), "共四个节点") {
		t.Fatalf("calls=%s code=%d body=%s", strings.TrimSpace(string(calls)), rec.Code, rec.Body.String())
	}
}

// A plan written before the tools, with nothing after them, is still a
// progress note: the turn continues instead of delivering the plan as the
// answer. The plan may be a numbered list or plain prose
// ("先确认分支，再读取提交记录。").
func TestAssistantMultiLinePlanBeforeToolsStillContinues(t *testing.T) {
	for _, tc := range []struct {
		name, session, plan string
	}{
		{"numbered list", "multi-line-plan", `我先查看项目里的 LOOP：\n1. 读取工作流配置\n2. 汇总节点状态`},
		{"compare members", "plan-0", `我先看一下。\n比较两个小组的成员。`},
		{"versioned scope", "plan-1", `我先看一下。\n在 v2 分支上跑测试。`},
		{"fetch and compile", "plan-2", `我先看一下。\n拉取最新代码并编译。`},
		{"open configuration", "plan-3", `我先看一下。\n打开配置文件。`},
		{"prose steps", "prose-plan", `我先看一下仓库：\n先确认分支，再读取提交记录。`},
		{"step with a count", "count-step", `我先看一下仓库。\n重点关注最近 3 次提交。`},
		{"goal clause", "goal-step", `我先看一下报错的用例。\n然后修改代码，让测试通过。`},
		{"check via", "check-via", `我先看一下数据。\n先检查通过 API 拿到的数据，再对比数据库。`},
		{"embedded question", "question-step", `我先看一下测试。\n先看看为什么测试挂了，再修复。`},
		{"precondition", "precondition-step", `我先看一下。\n拿到 token 后调用接口。`},
		{"status as object", "status-object-step", `我先看一下。\n先看日志，再定位报错。`},
		{"clean complement", "clean-complement-step", `我先看一下。\n先把环境清干净，再跑测试。`},
		{"run until", "run-until-step", `我先看一下。\n修到测试全部通过为止。`},
		{"scan precondition", "scan-precondition-step", `我先看一下。\n扫描到本地目录后比较差异。`},
		{"completion precondition", "completion-step", `我先看一下。\n下载完成后运行脚本。`},
		{"completion check", "completion-check-step", `我先看一下。\n部署完成后验证接口是否正常。`},
		{"step outside the verb list", "bare-step", `我先看一下。\n重启服务。`},
		{"embedded who question", "who-step", `我先看一下。\n看看谁改了配置。`},
		{"until goal", "until-step", `我先看一下。\n直到单测全部通过。`},
		{"attributive 有", "attributive-step", `我先看一下。\n合并有冲突的分支。`},
		{"announced plan list", "announced-plan-list", `我先说一下：\n1. 读取配置\n2. 运行测试`},
		{"deferred conclusion", "later-conclusion", `我先看一下。\n稍后给出结论。`},
		{"rerun failed cases", "rerun-failed-cases", `我先看一下。\n重跑有失败的用例。`},
		{"announced answer then steps", "announced-then-steps", `我先说结论，再展开原因。`},
		{"announced result then check", "announced-result-then-check", `我先汇报结果，接着检查日志。`},
		{"result as 把 object", "result-object-step", `我先看一下。\n把结果整理成表格。`},
		{"result closing a step", "result-closing-step", `我先看一下。\n输出最终结果。`},
		{"imperative 显示", "show-step", `我先看一下。\n显示所有成员。`},
		{"wait for completion", "await-completion-step", `我先看一下。\n等构建完成。`},
		{"result sent somewhere", "result-destination-step", `我先看一下。\n导出结果到 CSV。`},
		// 为/在/已/无/没有 or a colon in an ordinary "然后…" step is part of
		// the step, not a finding.
		{"step into a table", "into-table-step", `我先看一下。\n然后整理为表格。`},
		{"bare step into a table", "bare-into-table-step", `我先看一下。\n整理为表格。`},
		{"step changed to async", "changed-to-async-step", `我先看一下。\n然后修改为异步调用。`},
		{"step updated to latest", "updated-to-latest-step", `我先看一下。\n然后更新为最新版本。`},
		{"step summed into a report", "summed-into-report-step", `我先看一下。\n然后汇总为一份报告。`},
		{"step asks why", "asks-why-step", `我先看一下。\n然后分析为何超时。`},
		{"step on existing tests", "existing-tests-step", `我先看一下。\n然后检查已有的测试用例。`},
		{"step on unused deps", "unused-deps-step", `我先看一下。\n然后检查无用的依赖。`},
		{"step with a colon header", "colon-header-step", `我先看一下。\n然后查看现在的配置：端口和超时。`},
		{"rerun then into a table", "rerun-into-table-step", `我先看一下。\n重跑失败的测试，然后整理为表格。`},
		{"rerun then record in docs", "rerun-record-in-docs-step", `我先看一下。\n重跑失败的测试，然后记录在文档里。`},
		{"rerun then check then upgrade", "rerun-check-then-upgrade-step", `我先看一下。\n重跑失败的测试，然后检查完依赖再升级。`},
		{"rerun then no missed files", "rerun-no-missed-files-step", `我先看一下。\n重跑失败的测试，然后确认没有遗漏的文件。`},
		{"rerun then uncommitted changes", "rerun-uncommitted-step", `我先看一下。\n重跑失败的测试，然后核对所有没有提交的改动。`},
		{"rerun then config in project", "rerun-config-in-project-step", `我先看一下。\n重跑失败的测试，然后检查项目里已有的配置。`},
		{"rerun then all these uncommitted", "rerun-all-these-uncommitted-step", `我先看一下。\n重跑失败的测试，然后核对所有这些没有提交的改动。`},
		{"rerun then every existing test", "rerun-every-existing-test-step", `我先看一下。\n重跑失败的测试，然后检查一遍所有已有的测试用例。`},
		{"rerun then errors in log", "rerun-errors-in-log-step", `我先看一下。\n重跑失败的测试，然后查看日志里已经存在的错误。`},
		{"rerun then analysed into groups", "rerun-analysed-into-groups-step", `我先看一下。\n重跑失败的测试，然后分析为三大类。`},
		{"rerun then compared into a table", "rerun-compared-into-table-step", `我先看一下。\n重跑失败的测试，然后对比为表格。`},
		{"rerun then fix on Windows", "rerun-fix-on-windows-step", `我先看一下。\n重跑失败的测试，然后修复在 Windows 上的路径问题。`},
		{"rerun then bare ports and config", "rerun-port-config-step", `我先看一下。\n重跑失败的测试，然后检查端口、配置。`},
		{"rerun then bare parameters and logs", "rerun-param-logs-step", `我先看一下。\n重跑失败的测试，然后核对参数、日志。`},
		{"rerun then bare logs and config", "rerun-log-config-step", `我先看一下。\n重跑失败的测试，然后检查日志、配置。`},
		{"rerun then config colon list", "rerun-config-colon-list-step", `我先看一下。\n重跑失败的测试，然后查看现在的配置：端口和超时。`},
		{"rerun then config dunhao colon list", "rerun-config-dunhao-colon-list-step", `我先看一下。\n重跑失败的用例，然后检查现在的配置：端口、超时、并发。`},
		{"rerun then config dunhao colon pair", "rerun-config-dunhao-colon-pair-step", `我先看一下。\n重跑失败的测试，然后查看配置：端口、重试次数。`},
		{"rerun then params dunhao colon pair", "rerun-params-dunhao-colon-pair-step", `我先看一下。\n重跑失败的测试，然后核对参数：并发、超时。`},
		{"rerun then log dunhao colon pair", "rerun-log-dunhao-colon-pair-step", `我先看一下。\n重跑失败的测试，然后查看日志：端口、超时。`},
		{"rerun comma into a table", "rerun-comma-into-table-step", `我先看一下。\n重跑失败的测试，整理为表格。`},
		{"rerun then log dunhao fix errors", "rerun-log-dunhao-fix-errors-step", `我先看一下。\n重跑失败的测试，然后查看日志、修复报错。`},
		{"rerun then log dunhao probe timeout", "rerun-log-dunhao-probe-timeout-step", `我先看一下。\n重跑失败的测试，然后查看日志、排查超时。`},
		{"rerun then log dunhao parallel steps", "rerun-log-dunhao-parallel-steps-step", `我先看一下。\n重跑失败的测试，然后查看日志、修复报错、排查超时。`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runMultiLinePlanCase(t, tc.session, tc.plan, "2", "均在正常运行")
		})
	}
}

// A reply that opens like a plan but states a verdict ("测试全过。") is the
// answer: it is delivered as is, without running the CLI again.
func TestAssistantPlanOpeningWithVerdictIsTheAnswer(t *testing.T) {
	runMultiLinePlanCase(t, "failed-rerun-outcome", `我先看一下。\n重跑失败的用例后还是报错。`, "1", "还是报错")
	runMultiLinePlanCase(t, "failed-rerun-again", `我先看一下。\n重跑失败的测试，再次超时。`, "1", "再次超时")
	runMultiLinePlanCase(t, "failed-rerun-found", `我先看一下。\n重跑失败的用例，然后发现还是报错。`, "1", "还是报错")
	runMultiLinePlanCase(t, "failed-rerun-cause", `我先看一下。\n重跑失败的用例，再查日志发现是端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-still-red", `我先看一下。\n重跑失败的测试，再跑还是红。`, "1", "还是红")
	runMultiLinePlanCase(t, "failed-rerun-confirmed", `我先看一下。\n重跑失败的用例，然后确认是端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-again-error", `我先看一下。\n重跑失败的测试，再跑一遍也报错。`, "1", "也报错")
	runMultiLinePlanCase(t, "failed-rerun-located", `我先看一下。\n重跑失败的用例，然后定位到超时配置太短。`, "1", "超时配置太短")
	runMultiLinePlanCase(t, "failed-rerun-confirmed-as", `我先看一下。\n重跑失败的用例，然后确认为端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-next-line-outcome", `我先看一下。\n重跑失败的测试，再查看日志。\n端口被占用。`, "1", "端口被占用")
	runMultiLinePlanCase(t, "failed-rerun-colon-cause", `我先看一下。\n重跑失败的测试，然后排查原因：端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-no-anomaly", `我先看一下。\n重跑失败的测试，然后检查日志没有异常。`, "1", "没有异常")
	runMultiLinePlanCase(t, "failed-rerun-port-released", `我先看一下。\n重跑失败的测试，然后检查端口已释放。`, "1", "端口已释放")
	runMultiLinePlanCase(t, "failed-rerun-cause-in-config", `我先看一下。\n重跑失败的用例，然后确认问题在配置文件。`, "1", "配置文件")
	runMultiLinePlanCase(t, "failed-rerun-no-obvious-anomaly", `我先看一下。\n重跑失败的测试，然后检查日志已无明显的异常。`, "1", "已无明显的异常")
	runMultiLinePlanCase(t, "failed-rerun-no-new-anomaly", `我先看一下。\n重跑失败的测试，然后检查日志没有新的异常。`, "1", "没有新的异常")
	runMultiLinePlanCase(t, "failed-rerun-analysed-as", `我先看一下。\n重跑失败的测试，然后分析为端口冲突导致。`, "1", "端口冲突导致")
	runMultiLinePlanCase(t, "failed-rerun-full-width-colon", `我先看一下。\n重跑失败的测试，然后确认范围：为端口冲突。`, "1", "为端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-none-in-log", `我先看一下。\n重跑失败的测试，然后检查日志里没有新的异常。`, "1", "没有新的异常")
	runMultiLinePlanCase(t, "failed-rerun-caused-by", `我先看一下。\n重跑失败的测试，然后分析为端口冲突引起。`, "1", "端口冲突引起")
	runMultiLinePlanCase(t, "failed-rerun-log-colon-list", `我先看一下。\n重跑失败的测试，然后查看日志：端口冲突和超时。`, "1", "端口冲突和超时")
	runMultiLinePlanCase(t, "failed-rerun-log-colon-single", `我先看一下。\n重跑失败的测试，然后查看日志：端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-log-dunhao-finding", `我先看一下。\n重跑失败的测试，然后查看日志：端口冲突、超时。`, "1", "端口冲突、超时")
	runMultiLinePlanCase(t, "failed-rerun-config-dunhao-finding", `我先看一下。\n重跑失败的测试，然后查看现在的配置：端口冲突、超时。`, "1", "端口冲突、超时")
	runMultiLinePlanCase(t, "failed-rerun-log-colon-bare-states", `我先看一下。\n重跑失败的测试，然后查看日志：报错、超时。`, "1", "报错、超时")
	runMultiLinePlanCase(t, "failed-rerun-params-colon-bare-states", `我先看一下。\n重跑失败的测试，然后核对参数：报错和超时。`, "1", "报错和超时")
	runMultiLinePlanCase(t, "failed-rerun-log-dunhao-port-conflict", `我先看一下。\n重跑失败的测试，然后查看日志、端口冲突。`, "1", "端口冲突")
	runMultiLinePlanCase(t, "failed-rerun-log-dunhao-all-green", `我先看一下。\n重跑失败的测试，然后查看日志、结果全绿。`, "1", "结果全绿")
	runMultiLinePlanCase(t, "failed-rerun-comma-outcome", `我先看一下。\n重跑失败的测试，全部通过。`, "1", "全部通过")
	runMultiLinePlanCase(t, "failed-rerun-next-line", `我先看一下。\n重跑失败的测试。\n还是红。`, "1", "还是红")
	runMultiLinePlanCase(t, "inline-summary", `我先总结一下，项目里有 4 个 LOOP。`, "1", "4 个 LOOP")
	runMultiLinePlanCase(t, "verdict-answer", `我先跑测试。\n测试全过。`, "1", "测试全过")
	runMultiLinePlanCase(t, "check-verdict-answer", `我先跑一下检查。\n检查通过，工作区干净。`, "1", "工作区干净")
	runMultiLinePlanCase(t, "report-header-answer", `我先跑一下检查。\n检查结果：共 3 处告警，都在 store 包。`, "1", "都在 store 包")
	runMultiLinePlanCase(t, "found-answer", `我先查一下。\n查到 3 个失败用例。`, "1", "查到 3 个失败用例")
	runMultiLinePlanCase(t, "status-answer", `我先看一下。\n接口超时。`, "1", "接口超时")
	runMultiLinePlanCase(t, "clean-state-answer", `我先看一下。\n工作区已经干净。`, "1", "工作区已经干净")
	runMultiLinePlanCase(t, "completion-answer", `我先看一下。\n部署完成后接口返回 200。`, "1", "接口返回 200")
	runMultiLinePlanCase(t, "statement-answer", `我先看一下。\n配置没改过。`, "1", "配置没改过")
	runMultiLinePlanCase(t, "announced-answer", `我先说结论：\n可以合并。`, "1", "可以合并")
	runMultiLinePlanCase(t, "announced-inline-answer", `我先说结论：可以合并。`, "1", "可以合并")
	runMultiLinePlanCase(t, "short-verdict-answer", `我先看一下。\n重启服务就能恢复。`, "1", "重启服务就能恢复")
}

func runMultiLinePlanCase(t *testing.T, session, plan, wantCalls, wantBody string) {
	t.Helper()
	h, user := workbenchFixture(t)
	h.titleSummary = func(context.Context, domain.User, string) (string, error) { return "", nil }
	dir := t.TempDir()
	counter := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "codebuddy")
	script := `#!/bin/sh
n=0
if [ -f '` + counter + `' ]; then read -r n < '` + counter + `'; fi
n=$((n + 1))
echo "$n" > '` + counter + `'
if [ "$n" -gt 1 ]; then
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"项目里有四个 LOOP，均在正常运行。"}]}}
{"type":"result","result":"项目里有四个 LOOP，均在正常运行。"}
JSON
exit 0
fi
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"%[1]s"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"list-1","name":"mcp__agentflow__workflows_list","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"list-1","content":"[]"}]}}
{"type":"result","result":"%[1]s"}
JSON
`
	if err := os.WriteFile(bin, []byte(fmt.Sprintf(script, plan)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	h.generate = nil
	body, _ := json.Marshal(assistantRequest{SessionID: session, ProjectID: "workbench", Messages: []assistantMessage{{Role: "user", Content: "查看已有 LOOP 并给出结果"}}})
	c, rec := workbenchContext(user, "POST", "/api/assistant/chat", bytes.NewBuffer(body))
	h.chat(c)
	calls, _ := os.ReadFile(counter)
	if rec.Code != 200 || strings.TrimSpace(string(calls)) != wantCalls || !strings.Contains(rec.Body.String(), wantBody) {
		t.Fatalf("calls=%s code=%d body=%s", strings.TrimSpace(string(calls)), rec.Code, rec.Body.String())
	}
}

// A Bot reply is judged the same way: the joined plan and answer is the
// reply, and the CLI is not run again in terminal-only mode for it.
func TestBotJoinedResultAfterToolsIsNotRetriedAsProgress(t *testing.T) {
	stubCLIModelDiscovery(t)
	_, h, bot := botFixture(t)
	dir := t.TempDir()
	counter := filepath.Join(dir, "calls")
	bin := filepath.Join(dir, "codebuddy")
	script := `#!/bin/sh
n=0
if [ -f '` + counter + `' ]; then read -r n < '` + counter + `'; fi
echo "$((n + 1))" > '` + counter + `'
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"我先查询一下项目状态。"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"runs-1","name":"mcp__agentflow__runs_list","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"runs-1","content":"[]"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"项目当前有 2 个运行中的 LOOP，均在实现节点。"}]}}
{"type":"result","result":"我先查询一下项目状态。项目当前有 2 个运行中的 LOOP，均在实现节点。"}
JSON
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
	reply, err := h.generateBotReply(context.Background(), bot, domain.BotConversation{SessionID: "bot-joined", ChatType: "single"}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "项目状态"})
	calls, _ := os.ReadFile(counter)
	if err != nil || strings.TrimSpace(string(calls)) != "1" || !strings.Contains(reply, "均在实现节点") {
		t.Fatalf("calls=%s err=%v reply=%q", strings.TrimSpace(string(calls)), err, reply)
	}
}

// A reply is a progress note when it opens with a plan and every further line
// only continues that plan, in a list or in prose; a line that carries a
// result of work already done makes the reply an answer. The first case is
// the text a real Cursor (grok-4.7) turn wrote after its last tool call, with
// the repository and login renamed.
func TestAssistantProgressOnlyRequiresPlanLines(t *testing.T) {
	cases := []struct {
		text     string
		progress bool
	}{
		{"我先查了本项目的代码仓库和成员，结论如下。\n\n仅 1 个 GitHub 仓：demo-repo，分支 main。\n\n所有者编号 2，与当前用户 alice 一致。\n\n加入申请 0 条，接口未返回其他成员。", false},
		{"我先查了仓库：\n- 1 个 GitHub 仓库\n- 默认分支 main", false},
		{"我先查了本项目的代码仓库和成员，仓库只有 demo-repo。", false},
		{"稍等，我先查了一下：项目有 4 个 LOOP。", false},
		{"我先查看项目里的 LOOP。\n项目里有 4 个 LOOP，都在运行。", false},
		{"我先查看项目里的 LOOP。", true},
		{"我先看一下。\n比较两个小组的成员。", true},
		{"我先看一下。\n比较两个版本的配置文件。", true},
		{"我先看一下。\n比较项目和仓库的默认配置。", true},
		{"我先看一下。\n比较慢。", false},
		{"我先看一下。\n比较稳定。", false},
		{"我先看一下。\n在 v2 分支上比较稳定。", false},
		{"我先看一下。\n在 v2 分支上跑测试。", true},
		{"我先看一下。\n拉取最新代码并编译。", true},
		{"我先看一下。\n打开配置文件。", true},
		{"我先看一下。\n对两个服务运行测试。", true},
		{"我先看一下。\n把这两个小组的成员列出。", true},
		{"我先看一下。\n在 v2 分支上跑了 3 次测试。", false},
		{"我先看一下。\n打开的文件是配置模板。", false},
		{"我先看一下。\n比较结果是两个小组相同。", false},
		{"我先看一下。\n这个连接比较慢。", false},
		{"我先看一下。\n在 v2 分支上运行状态正常。", false},
		{"我先看一下。\n拉取最新代码后编译失败。", false},
		{"我先看一下。\n编译器是 Go 1.24。", false},
		{"我先看一下。\n在 v2 分支上跑测试，返回 2 个错误。", false},
		{"我先看一下。\n拉取最新代码耗时 5 秒。", false},
		{"我先看一下。\n这次打开配置文件耗时 3 秒。", false},
		{"我先看一下。\n对两个服务运行测试，发现三个错误。", false},
		// A step with an action outside assistantPlanVerb still continues
		// the plan, as main did; a statement after the opener is the answer.
		{"我先看一下。\n看看谁改了配置。", true},
		{"我先看一下。\n看看配置改了没有。", true},
		{"我先看一下。\n直到单测全部通过。", true},
		{"我先看一下。\n统计各成员的提交数。", true},
		{"我先看一下。\n重启服务。", true},
		{"我先看一下。\n部署到测试环境。", true},
		{"我先看一下。\n合并两个分支。", true},
		{"我先看一下。\n回滚最近一次提交。", true},
		{"我先看一下。\n调用接口获取数据。", true},
		{"我先看一下。\n在测试库里创建需求。", true},
		{"我先看一下。\n把日志发给你。", true},
		{"我先看一下。\n问一下负责人改了没有。", true},
		{"我先看一下。\n把已合并的 PR 列出来。", true},
		// 有/没有 inside a modifier ("有冲突的分支") describes the object;
		// 问题 and 最新 are nouns of the step, not statements.
		{"我先看一下。\n合并有冲突的分支。", true},
		{"我先看一下。\n处理有问题的节点。", true},
		{"我先看一下。\n更新最新版本的依赖。", true},
		{"我先看一下。\n修复有问题的依赖。", true},
		{"我先看一下。\n找出有问题的提交。", true},
		{"我先看一下。\n重新部署有问题的服务。", true},
		{"我先看一下。\n补齐没有测试的模块。", true},
		{"我先看一下。\n拉取最新代码。", true},
		{"我先看一下。\n排查问题根因。", true},
		{"我先看一下。\n写一份变更说明。", true},
		{"我先看一下。\n等待 CI 结果。", true},
		{"我先看一下。\n归档没有活跃的项目。", true},
		{"我先看一下。\n收集最新的报错。", true},
		{"我先看一下。\n归 alice 负责。", false},
		{"我先看一下。\n查看构建结果。", true},
		{"我先看一下。\n等待结果：构建通过。", false},
		// "我先说一下：" opens a plan list as readily as an answer.
		{"我先说一下：\n1. 读取配置\n2. 运行测试", true},
		{"我先讲一下：\n1. 先跑单测\n2. 再看日志", true},
		{"我先说一下：\n- 合并有冲突的分支\n- 重启服务", true},
		{"我先说一下：\n1. 配置文件在 config/app.yaml\n2. 负责人是 bob", false},
		{"我先说一下：\n1. 测试全过\n2. lint 干净", false},
		{"我先说一下：\n配置没改过。", false},
		{"我先总结一下：\n1. 读取配置\n2. 运行测试", false},
		{"我先说结论：\n1. 可以合并\n2. 无需改动", false},
		{"我先说结论：可以合并。", false},
		{"我先说结论，可以合并。", false},
		{"我先说结论。", true},
		// An announcement followed only by the next steps has not given the
		// answer yet; a colon, or any clause that is not a step, has.
		{"我先说结论，再展开原因。", true},
		{"我先给出结论，再说明依据。", true},
		{"我先说一下结论，然后继续排查日志。", true},
		{"我先汇报结果，接着检查日志。", true},
		{"我先说结论，再展开原因，然后给出改法。", true},
		{"我先说结论，再说原因：缓存过期。", false},
		{"我先说结论，再说原因，缓存过期。", false},
		{"我先说结论：再等等就好。", false},
		{"我先说结论，可以合并，再补测试。", false},
		{"我先说结论，再展开原因。\n可以合并。", false},
		{"我先说结论，然后跑了测试。", false},
		{"我先看一下。\n重跑失败的测试用例。", true},
		{"我先看一下。\n重跑有失败的用例。", true},
		{"我先看一下。\n重跑失败的用例，仍然失败。", false},
		{"我先看一下。\n重跑失败的用例后还是报错。", false},
		{"我先看一下。\n重跑失败的测试后问题依旧。", false},
		{"我先看一下。\n重新运行失败的测试，依然超时。", false},
		{"我先看一下。\n重新执行失败的检查，仍未通过。", false},
		{"我先看一下。\n重跑失败的测试后全部变绿。", false},
		{"我先看一下。\n重跑失败的用例，报错没有变化。", false},
		{"我先看一下。\n重跑失败的用例，再查看日志。", true},
		{"我先看一下。\n重跑失败的用例后再查看日志。", true},
		{"我先看一下。\n重跑失败的测试，然后对比两次结果。", true},
		{"我先看一下。\n重试失败的任务，接着检查日志。", true},
		{"我先看一下。\n重跑失败的用例，再查看日志，确认原因。", true},
		// A connector followed by how the rerun went reports the outcome.
		{"我先看一下。\n重跑失败的测试，再次超时。", false},
		{"我先看一下。\n重跑失败的用例后再次报错。", false},
		{"我先看一下。\n重试失败的任务，然后又卡住。", false},
		{"我先看一下。\n重跑失败的用例，然后发现还是报错。", false},
		{"我先看一下。\n重新运行失败的测试，再次报同样的错。", false},
		{"我先看一下。\n重跑失败的检查，再次报红。", false},
		{"我先看一下。\n重跑失败的测试，接着又超时。", false},
		{"我先看一下。\n重跑失败的测试，然后超时了。", false},
		{"我先看一下。\n重跑失败的用例，随后全部通过。", false},
		{"我先看一下。\n重跑失败的用例，然后仍然报错。", false},
		// The outcome may come after the clause's own verb.
		{"我先看一下。\n重跑失败的测试，再跑还是红。", false},
		{"我先看一下。\n重跑失败的用例，然后日志里还是同一个断言错误。", false},
		{"我先看一下。\n重跑失败的用例，再查日志发现是端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后排查出是依赖版本不对。", false},
		{"我先看一下。\n重跑失败的用例，然后运行结果全部正常。", false},
		{"我先看一下。\n重跑失败的测试，然后定位到是超时配置太短。", false},
		// A verdict the next step still checks for keeps it a plan.
		{"我先看一下。\n重跑失败的用例，然后确认是否全部通过。", true},
		{"我先看一下。\n重跑失败的测试，再看看日志是否正常。", true},
		{"我先看一下。\n重跑失败的用例，然后修复报错。", true},
		{"我先看一下。\n重跑失败的测试，接着定位超时原因。", true},
		{"我先看一下。\n重跑失败。", false},
		// Only a clause that opens with a step verb, without a result
		// complement or a verdict it does not ask about, stays a plan.
		{"我先看一下。\n重跑失败的用例，然后确认是端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后检查出是依赖版本不对。", false},
		{"我先看一下。\n重跑失败的用例，再检查一遍全部正常。", false},
		{"我先看一下。\n重跑失败的用例，然后验证下来是端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，再看一下日志，端口被占用。", false},
		{"我先看一下。\n重跑失败的用例，然后定位到超时配置太短。", false},
		{"我先看一下。\n重跑失败的测试，然后排查出依赖版本不对。", false},
		{"我先看一下。\n重跑失败的测试，再跑一遍也报错。", false},
		{"我先看一下。\n重跑失败的测试，再跑一遍超时。", false},
		{"我先看一下。\n重跑失败的测试，然后全绿。", false},
		{"我先看一下。\n重跑失败的测试，然后报错消失。", false},
		{"我先看一下。\n重跑失败的测试，再跑结果相同。", false},
		{"我先看一下。\n重跑失败的测试。\n还是红。", false},
		{"我先看一下。\n重跑失败的测试。\n全部通过。", false},
		{"我先看一下。\n重跑失败的用例，然后查了日志。", false},
		{"我先看一下。\n重跑失败的测试。\n然后查看日志。", true},
		{"我先看一下。\n重跑失败的测试。\n再对比两次结果。", true},
		{"我先看一下。\n重跑失败的用例，再检查日志里是否有端口冲突。", true},
		{"我先看一下。\n重跑失败的用例，然后修复超时。", true},
		{"我先看一下。\n重跑失败的用例，然后排查报错原因。", true},
		{"我先看一下。\n重跑失败的用例，再看看是哪个用例超时。", true},
		// The outcome may be written on the line after the rerun step, and a
		// step may be followed by an outcome line even when the step itself
		// ends right after the connector.
		{"我先看一下。\n重跑失败的测试，再查看日志。\n端口被占用。", false},
		{"我先看一下。\n重跑失败的用例，再查看日志。\n还是红。", false},
		{"我先看一下。\n重跑失败的测试。\n然后查看日志。\n还是红。", false},
		{"我先看一下。\n重跑失败的用例，再查看日志。\n日志里没有端口冲突。", false},
		// After a rerun, a finding uses wording outside the verdict list: 为,
		// a colon, 在, 没有/无, 已, 确实, or a perfective 后 after the step
		// verb. It keeps 失败, so the reply is delivered as main did.
		{"我先看一下。\n重跑失败的用例，然后确认为端口冲突。", false},
		{"我先看一下。\n重跑失败的用例，然后定位原因为端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后排查原因：端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，再查看日志：端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志没有异常。", false},
		{"我先看一下。\n重跑失败的测试，然后检查端口已释放。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志无异常。", false},
		{"我先看一下。\n重跑失败的测试，然后修复后全绿。", false},
		{"我先看一下。\n重跑失败的用例，然后确认问题在配置文件。", false},
		{"我先看一下。\n重跑失败的用例，然后确认原因确实是缓存。", false},
		{"我先看一下。\n重跑失败的测试，然后查到问题在配置文件。", false},
		// The same markers in an ordinary "然后…" step are part of the step:
		// 为 after a step that transforms its object or in 为何, 在 opening a
		// place, 已/无/没有 qualifying the object before 的, a colon listing
		// what to look at, or 完 followed by the next step.
		{"我先看一下。\n然后整理为表格。", true},
		{"我先看一下。\n整理为表格。", true},
		{"我先看一下。\n然后修改为异步调用。", true},
		{"我先看一下。\n然后更新为最新版本。", true},
		{"我先看一下。\n然后汇总为一份报告。", true},
		{"我先看一下。\n然后分析为何超时。", true},
		{"我先看一下。\n然后检查已有的测试用例。", true},
		{"我先看一下。\n然后记录在文档里。", true},
		{"我先看一下。\n然后查看在 main 分支上的提交记录。", true},
		{"我先看一下。\n然后修复在 Windows 上的路径问题。", true},
		{"我先看一下。\n然后检查无用的依赖。", true},
		{"我先看一下。\n然后核对没有提交的改动。", true},
		{"我先看一下。\n然后查看现在的配置：端口和超时。", true},
		{"我先看一下。\n然后检查完依赖再升级。", true},
		// After a rerun these steps are still the plan.
		{"我先看一下。\n重跑失败的测试，然后整理为表格。", true},
		{"我先看一下。\n重跑失败的测试，然后修改为异步调用。", true},
		{"我先看一下。\n重跑失败的测试，然后分析为何超时。", true},
		{"我先看一下。\n重跑失败的测试，然后检查已有的测试用例。", true},
		{"我先看一下。\n重跑失败的测试，然后记录在文档里。", true},
		{"我先看一下。\n重跑失败的测试，然后检查无用的依赖。", true},
		{"我先看一下。\n重跑失败的测试，然后核对没有提交的改动。", true},
		{"我先看一下。\n重跑失败的测试，然后检查完依赖再升级。", true},
		{"我先看一下。\n重跑失败的测试，然后确认没有遗漏的文件。", true},
		{"我先看一下。\n重跑失败的测试，然后检查一下已有的测试用例。", true},
		{"我先看一下。\n重跑失败的测试，然后核对所有没有提交的改动。", true},
		{"我先看一下。\n重跑失败的测试，然后检查已经存在的配置文件。", true},
		{"我先看一下。\n重跑失败的测试，然后更新为最新版本。", true},
		{"我先看一下。\n重跑失败的测试，然后汇总为表格。", true},
		{"我先看一下。\n重跑失败的测试，然后调整为异步调用。", true},
		{"我先看一下。\n重跑失败的测试，然后检查范围：配置文件和测试。", true},
		{"我先看一下。\n重跑失败的测试，然后检查范围:配置文件和测试。", true},
		// A finding that itself holds 的 is still the finding: the state word
		// has a subject in front (日志已无…) or a longer phrase after it, so
		// it is the predicate, not an attribute of the step's object.
		{"我先看一下。\n重跑失败的测试，然后检查日志已无明显的异常。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志没有新的异常。", false},
		{"我先看一下。\n重跑失败的测试，然后查看日志已无多余的连接。", false},
		{"我先看一下。\n重跑失败的测试，然后核对配置无多余的字段。", false},
		{"我先看一下。\n重跑失败的测试，然后检查依赖已无冲突的版本。", false},
		{"我先看一下。\n重跑失败的测试，然后确认日志里已经没有之前的异常。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志无明显异常。", false},
		// 为 after a step that does not transform its object is the verdict.
		{"我先看一下。\n重跑失败的测试，然后分析为端口冲突导致。", false},
		{"我先看一下。\n重跑失败的测试，然后分析为端口冲突导致的超时。", false},
		// A full-width colon is skipped whole, so 为/后 after it are read as
		// after a half-width one.
		{"我先看一下。\n重跑失败的测试，然后确认范围：为端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后确认范围:为端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后定位范围：后全绿。", false},
		{"我先看一下。\n重跑失败的测试，然后定位范围:后全绿。", false},
		// A place or several quantifiers may come before 已/已经 that only
		// qualify the step's object; before 没有/无 a place makes an
		// existential finding ("日志里没有新的异常").
		{"我先看一下。\n重跑失败的测试，然后检查项目里已有的配置。", true},
		{"我先看一下。\n重跑失败的测试，然后核对所有这些没有提交的改动。", true},
		{"我先看一下。\n重跑失败的测试，然后检查一遍所有已有的测试用例。", true},
		{"我先看一下。\n重跑失败的测试，然后查看日志里已经存在的错误。", true},
		{"我先看一下。\n重跑失败的测试，然后检查仓库中已有的分支。", true},
		{"我先看一下。\n重跑失败的测试，然后核对 main 分支上已有的提交。", true},
		{"我先看一下。\n重跑失败的测试，然后核对这些已有的配置项。", true},
		{"我先看一下。\n重跑失败的测试，再查看日志里已有的报错。", true},
		{"我先看一下。\n重跑失败的测试，然后检查日志里没有新的异常。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志里无多余的连接。", false},
		{"我先看一下。\n重跑失败的测试，然后确认项目里已无冲突的配置。", false},
		{"我先看一下。\n重跑失败的测试，然后确认仓库中已经没有冲突的文件。", false},
		{"我先看一下。\n重跑失败的测试，然后检查日志已经有新的报错。", false},
		{"我先看一下。\n重跑失败的测试，然后查看日志里已经有新的报错。", false},
		// 为 after an analysing verb names the form the step produces unless
		// it names a cause; after a judging verb it is the verdict.
		{"我先看一下。\n重跑失败的测试，然后分析为三大类。", true},
		{"我先看一下。\n重跑失败的测试，然后对比为表格。", true},
		{"我先看一下。\n重跑失败的测试，然后分析为几个阶段。", true},
		{"我先看一下。\n重跑失败的测试，然后比较为两列。", true},
		{"我先看一下。\n重跑失败的测试，然后汇总为三大类。", true},
		{"我先看一下。\n重跑失败的测试，然后整理为端口冲突导致的问题清单。", true},
		{"我先看一下。\n然后分析为三大类。", true},
		{"我先看一下。\n然后对比为表格。", true},
		{"我先看一下。\n重跑失败的测试，然后分析为端口冲突引起。", false},
		{"我先看一下。\n重跑失败的测试，然后分析为内存泄漏引发的崩溃。", false},
		{"我先看一下。\n重跑失败的测试，然后对比为配置错误所致。", false},
		{"我先看一下。\n重跑失败的测试，然后定位为端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，然后排查为缓存问题。", false},
		{"我先看一下。\n重跑失败的测试，然后检查为配置错误。", false},
		{"我先看一下。\n重跑失败的测试，然后对比为两次结果相同。", false},
		// "在 X 上的" places the step's object.
		{"我先看一下。\n重跑失败的测试，然后修复在 Windows 上的路径问题。", true},
		{"我先看一下。\n重跑失败的测试，然后修复在 macOS 上的编译问题。", true},
		{"我先看一下。\n重跑失败的测试，然后修复在测试环境里的权限问题。", true},
		// A colon after a scope noun that lists bare names is part of the
		// step; one that states something is the finding.
		{"我先看一下。\n重跑失败的测试，然后查看现在的配置：端口和超时。", true},
		{"我先看一下。\n重跑失败的测试，然后查看当前的设置：端口和超时。", true},
		{"我先看一下。\n重跑失败的测试，然后核对这些参数：并发和重试次数。", true},
		{"我先看一下。\n重跑失败的测试，然后查看日志：端口冲突和超时。", false},
		// The enumeration comma 、 joins the listed parts as well; a part
		// that names a state ("端口冲突") still states the finding.
		{"我先看一下。\n重跑失败的用例，然后检查现在的配置：端口、超时、并发。", true},
		{"我先看一下。\n重跑失败的测试，然后查看配置：端口、重试次数。", true},
		{"我先看一下。\n重跑失败的测试，然后核对参数：并发、超时。", true},
		{"我先看一下。\n重跑失败的测试，然后查看日志：端口、超时。", true},
		{"我先看一下。\n重跑失败的测试，然后查看配置：端口、重试次数、并发上限。", true},
		{"我先看一下。\n重跑失败的测试，然后查看日志：端口冲突、超时。", false},
		{"我先看一下。\n重跑失败的测试，然后查看现在的配置：端口冲突、超时。", false},
		// Every listed part naming a bare state ("报错、超时") reports what
		// the step found; a list that names an aspect besides a state
		// ("端口、超时", "并发、超时" above) stays part of the plan.
		{"我先看一下。\n重跑失败的测试，然后查看日志：报错、超时。", false},
		{"我先看一下。\n重跑失败的测试，然后核对参数：报错和超时。", false},
		{"我先看一下。\n重跑失败的测试，然后查看现在的配置：端口已占用。", false},
		{"我先看一下。\n重跑失败的测试，然后查看现在的配置：超时太短。", false},
		{"我先看一下。\n重跑失败的测试，查看现在的配置：端口和超时都正常。", false},
		{"我先看一下。\n重跑失败的测试，然后查看现在的配置：端口被占用和超时。", false},
		// A step may follow the rerun after a comma without a connector; an
		// outcome there is still delivered.
		{"我先看一下。\n重跑失败的测试，整理为表格。", true},
		{"我先看一下。\n重跑失败的测试，查看日志。", true},
		{"我先看一下。\n重跑失败的用例，修复报错。", true},
		{"我先看一下。\n重跑失败的测试后整理为表格。", true},
		{"我先看一下。\n重跑失败的用例后，查看日志。", true},
		{"我先看一下。\n重跑失败的测试，汇总为一份报告。", true},
		{"我先看一下。\n重跑失败的测试，检查一下已有的测试用例。", true},
		{"我先看一下。\n重跑失败的测试，端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，还是红。", false},
		{"我先看一下。\n重跑失败的测试，全部通过。", false},
		{"我先看一下。\n重跑失败的测试，结果一样。", false},
		{"我先看一下。\n重跑失败的测试，3 个通过。", false},
		{"我先看一下。\n重跑失败的测试，确认为端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，查看日志：端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，修复了报错。", false},
		{"我先看一下。\n重跑失败的测试，修复后全绿。", false},
		{"我先看一下。\n重跑失败的测试，排查出端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，定位到超时配置太短。", false},
		{"我先看一下。\n重跑失败的测试，查看日志发现端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，查看日志确认是端口冲突。", false},
		{"我先看一下。\n重跑失败的测试，查看日志，端口被占用。", false},
		{"我先看一下。\n重跑失败的测试，日志显示连接超时。", false},
		{"我先看一下。\n重跑失败的测试，日志里没有异常。", false},
		{"我先看一下。\n重跑失败的测试，检查日志没有异常。", false},
		{"我先看一下。\n重跑失败的用例后，仍然报错。", false},
		{"我先看一下。\n重跑失败的用例后，确认为端口冲突。", false},
		// The same steps without a finding still continue the plan; 出/完
		// inside a step's object is part of the noun ("检查输出", "完整日志").
		{"我先看一下。\n重跑失败的测试，然后检查输出。", true},
		{"我先看一下。\n重跑失败的测试，然后查看完整日志。", true},
		{"我先看一下。\n重跑失败的用例，再查看日志。\n再修复报错。", true},
		{"我先看一下。\n重跑失败的测试。\n- 查看日志\n- 修复报错", true},
		{"我先看一下。\n重跑失败的用例，然后确认为端口冲突。\n端口被占用。", false},
		{"我先看一下。\n项目里有失败的用例。", false},
		{"我先总结一下，项目里有 4 个 LOOP。", false},
		{"我先总结一下，然后列出原因。", true},
		// A result word the step acts on (把结果…, 输出…结果, 等…完成) or an
		// imperative 显示 keeps the step on the plan side.
		{"我先看一下。\n把结果整理成表格。", true},
		{"我先看一下。\n把结果发给你。", true},
		{"我先看一下。\n输出最终结果。", true},
		{"我先看一下。\n对比两次运行的结果。", true},
		{"我先看一下。\n把结论写进文档。", true},
		{"我先看一下。\n显示所有成员。", true},
		{"我先看一下。\n稍后给出结论。", true},
		{"我先看一下。\n等待构建结束，再给出结论。", true},
		{"我先看一下。\n显示最近 3 次提交。", true},
		{"我先看一下。\n返回最近 3 条记录。", true},
		{"我先看一下。\n返回最近 3 条记录时出错了。", false},
		{"我先看一下。\n等构建完成。", true},
		{"我先看一下。\n等待 CI 完成。", true},
		{"我先看一下。\n导出结果到 CSV。", true},
		{"我先看一下。\n保存结果到文件。", true},
		{"我先看一下。\n上传结果。", true},
		{"我先看一下。\n打印结果。", true},
		{"我先看一下。\n回复结论。", true},
		{"我先看一下。\n返回结果。", true},
		{"我先看一下。\n接口返回结果为空。", false},
		{"我先看一下。\n返回结果是空的。", false},
		{"我先看一下。\n导出的结果在 CSV 里。", false},
		{"我先看一下。\n导出结果为 3 行。", false},
		{"我先看一下。\n接口返回 404。", false},
		{"我先看一下。\n结果显示 3 个失败。", false},
		{"我先看一下。\n对比结果一致。", false},
		{"我先看一下。\n对比结果：两个分支相同。", false},
		{"我先看一下。\n日志显示连接超时。", false},
		{"我先看一下。\n显示的是旧版本。", false},
		{"我先看一下。\n页面显示 5 个成员。", false},
		{"我先看一下。\n输出结果是空的。", false},
		{"我先看一下。\n构建已经完成。", false},
		{"我先看一下。\n部署完成。", false},
		{"我先看一下。\n构建等了很久才完成。", false},
		{"我先看一下。\n把结果看完了，都没问题。", false},
		// A short verdict after the opener is the answer.
		{"我先看一下。\n重启服务就能恢复。", false},
		{"我先看一下。\n稍后会自动恢复。", false},
		{"我先看一下。\n改完记得重新部署。", false},
		{"我先看一下。\n配置文件位于 config 目录。", false},
		{"我先看一下。\n接口有问题。", false},
		{"我先看一下。\n依赖已是最新。", false},
		{"我先看一下。\n问题出在缓存。", false},
		{"我先看一下。\n问题不大。", false},
		{"Let me first check the repo.\nOpen the config file.", true},
		{"我先看一下。\n配置文件在 config/app.yaml。", false},
		{"我先看一下。\n两个小组的成员完全一样。", false},
		{"我先看一下。\n是 alice 改的配置。", false},
		{"我先看一下。\n配置没改过。", false},
		{"我先看一下。\n负责人是 bob。", false},
		{"我先看一下。\n两个服务都在线。", false},
		{"我先看一下。\n建议用方案 A。", false},
		{"我先看一下。\n应该是网络问题。", false},
		{"我先看一下。\n总体上没什么问题。", false},
		{"我先看一下。\n分支 v2 落后 main 5 个提交。", false},
		{"我先看一下。\n仓库为空。", false},
		{"我先看一下。\n只需改一行。", false},
		{"我先看一下。\n由 bob 负责。", false},
		{"我先看一下。\n等待审批中。", false},
		{"我先看一下。\n缓存过期导致的。", false},
		{"我先总结一下：\n合并前需要补测试。", false},
		{"我先说结论：\n可以合并。", false},
		{"我先说结论。\n修改超时配置即可。", false},
		{"我先说结论：", true},
		{"Let me first check the file.\nThe config is at app.yaml.", false},
		{"稍等，我先检查", true},
		{"我先看看 store.py。\n接下来我会补测试。", true},
		{"我先读代码。\n\n接下来我将运行测试。", true},
		{"我先了解一下需求。", true},
		{"我先看看为什么测试挂了。", true},
		{"我先检查了配置，项目用 MariaDB。", false},
		// Multi-line plans: numbered or bulleted steps and "然后…" lines
		// continue the plan.
		{"我先查看项目里的 LOOP：\n1. 读取工作流配置\n2. 汇总节点状态", true},
		{"我先查看项目里的 LOOP。\n1. 读取工作流配置\n2. 汇总节点", true},
		{"我先检查一下当前仓库。\n- 读取配置文件\n- 运行测试", true},
		{"稍等，我先确认环境。\n然后读取 store.py。", true},
		{"Let me first check the repository:\n1) read the config\n2) run the tests", true},
		{"我先按下面的步骤处理：\n① 读取 README\n② 汇总结论", true},
		{"我先查看仓库：\n- 读取配置\n- 查了 README，项目用 Go 写成", false},
		// Prose steps that neither open with a whitelisted prefix nor use a
		// list: "先确认分支，再读取提交记录。".
		{"我先看一下仓库：\n先确认分支，再读取提交记录。", true},
		{"我先看一下仓库。\n首先读取配置文件，然后运行测试。", true},
		{"我先看一下仓库。\n先读取配置文件，再运行测试。", true},
		{"我先看一下仓库。\n具体步骤：读取配置、运行测试。", true},
		{"我先看一下仓库。\n第一步：读取配置文件。", true},
		{"我先看一下仓库。\n检查范围：配置文件和测试。", true},
		{"我先看一下仓库。\n检查范围：配置文件和测试。\n先运行测试，再读取配置。", true},
		// A prose line that reports a result is an answer, not a step.
		{"我先看一下仓库。\n仓库默认分支是 main，最近提交在 11 月 26 日。", false},
		{"我先看一下仓库。\n项目里有 4 个 LOOP，均正常运行。", false},
		{"我先看一下仓库。\n共有 2 个成员：alice、bob。", false},
		{"我先看一下仓库。\n先确认分支，再读取提交记录。\n最近提交是 abc1234。", false},
		{"我先看一下仓库。\n先看看仓库，查了 README。", false},
		// A line stating a verdict is an answer unless it is still to be
		// checked; English verbs count only as whole words.
		{"我先跑测试。\n测试全过。", false},
		{"我先跑测试。\n单元测试都通过，lint 也干净。", false},
		{"我先看下日志。\n接口没问题。", false},
		{"我先跑测试。\n- 单元测试全过\n- lint 干净", false},
		{"我先跑测试。\n然后测试全过。", false},
		{"Let me first check the file.\nIt reads the config on start.", false},
		{"我先检查配置。\n跑一遍测试看看有没有异常。", true},
		{"我先跑测试。\n确认单元测试都通过。", true},
		{"我先跑测试。\n先运行测试，再检查 lint 是否干净。", true},
		{"我先跑测试。\n- 确认测试全部通过\n- 看看日志有没有问题", true},
		{"Let me first check the file.\nThen read the config and run the tests.", true},
		// 通过 as "via" and 干净 as a complement are steps, not verdicts;
		// plan lead-ins still open a step that names a state or a count.
		{"我先看一下仓库：\n先读取配置，再通过 API 拉取提交记录。", true},
		{"稍等，我先确认环境。\n然后通过数据库查看运行记录。", true},
		{"我先整理一下工作区。\n先删掉临时文件，再清理干净，最后运行测试。", true},
		{"我先看一下仓库。\n先读取 README，再把临时文件清理干净。", true},
		{"让我先看一下仓库：\n先把测试目录清理干净，再运行测试。", true},
		{"我先看一下环境。\n先确认服务是否正常，再读取日志。", true},
		{"我先看一下仓库：\n先查看最近的 3 次提交，再汇总变更。", true},
		{"我先看一下仓库。\n重点关注 store.py 和 handler 的调用关系。", true},
		// A lead-in followed by a result before any action reports findings.
		{"我先看下 PR 的改动。\n检查结果：共 3 处问题，都在 store.py。", false},
		{"我先看一下。\n目标分支是 main，共 3 个提交，最近一次是修复登录。", false},
		{"我先汇总一下。\n最后结论：可以合并。", false},
		{"我先说下范围。\n范围只有 internal/httpapi 一个包。", false},
		{"我先看下日志。\n计划任务每天 9 点跑，最近一次成功。", false},
		{"我先看一下仓库。\n最后汇总结果。", true},
		{"我先看一下仓库。\n目标：把登录修好。", true},
		{"我先跑测试。\n测试都通过，可以合并。", false},
		{"我先跑测试。\n单测都通过。", false},
		// The verdict's subject is not a check intent of its own.
		{"我先看一下仓库。\n检查通过，工作区干净。", false},
		{"我先看一下仓库。\n校验通过。", false},
		{"我先看一下仓库。\n确认检查通过。", true},
		{"我先看一下仓库。\n检查测试是否通过。", true},
		{"Let me first look around.\nCheck the config, then run the tests.", true},
		// Steps written without a whitelisted lead-in still plan when an
		// action comes before any count or result; purpose clauses (让/确保/
		// 保证/直到 … 通过|干净|没问题) are goals, not verdicts; 检查 before a
		// "via" 通过 is the step's verb; 了 inside an embedded question is
		// what the step looks into.
		{"我先看一下仓库。\n重点关注最近 3 次提交。", true},
		{"我先看一下团队。\n查看两个小组的成员。", true},
		{"我先看一下测试。\n先看看为什么测试挂了，再修复。", true},
		{"我先看一下改动。\n然后看看改了哪些文件。", true},
		{"我先看一下仓库。\n目前只需要读取配置和日志。", true},
		{"我先看一下接口。\n把返回值和文档逐项核对。", true},
		{"我先确认一下。\n读一下 v2 的配置。", true},
		{"我先看一下报错的用例。\n然后修改代码，让测试通过。", true},
		{"我先整理一下。\n先改代码，确保 lint 干净。", true},
		{"我先看一下接口。\n修改后确保接口没问题。", true},
		{"我先看一下报错。\n先修复报错，保证构建通过。", true},
		{"我先看一下。\n确保 lint 干净。", true},
		{"我先看一下。\n确保接口没问题。", true},
		{"我先看一下。\n保证构建通过。", true},
		{"Let me first check the build.\nMake sure the tests pass.", true},
		{"我先修一下。\n- 改配置\n- 跑测试直到全部通过", true},
		{"我先看一下数据。\n先检查通过 API 拿到的数据，再对比数据库。", true},
		{"我先看一下流程。\n检查通过 MCP 调用工具的流程。", true},
		{"我先看一下提交。\n然后检查通过 webhook 推送的事件。", true},
		{"我先看一下。\n看看日志里有没有报错。", true},
		{"我先查一下。\n对比 main 和 dev 两个分支的差异。", true},
		{"我先看一下。\n- 看看改了哪些文件\n- 运行测试", true},
		// Lines reporting what was found stay answers.
		{"我先跑一下检查。\n测试都通过，可以合并。", false},
		{"我先跑一下检查。\n检查通过，工作区干净。", false},
		{"我先跑一下检查。\n检查结果：共 3 处告警，都在 store 包。", false},
		{"我先查一下仓库。\n首先，仓库有两个分支：main 和 dev。", false},
		{"我先查一下。\n最后结论：可以合并。", false},
		{"我先查一下。\n查到 3 个失败用例，都在 store 包。", false},
		{"我先查一下。\n找到两个仓库：demo 和 web。", false},
		{"我先看一下。\n查看了日志，没有异常。", false},
		{"我先看一下。\n看了下日志，接口返回 200。", false},
		{"我先查一下。\n读取到的配置是 v2。", false},
		{"我先看一下。\n日志显示接口超时。", false},
		{"我先看一下仓库。\n仓库里没有 README。", false},
		{"我先查一下。\n确认过了，配置没问题。", false},
		{"我先跑一下测试。\n运行结果：2 个失败。", false},
		{"我先跑一下测试。\n测试结果如下：\n- 2 个失败", false},
		{"我先查一下。\n先检查完了再说。", false},
		{"我先看一下测试。\n测试失败 3 个，都在 store 包。", false},
		{"我先看一下测试。\n测试挂在网络超时。", false},
		{"我先看一下日志。\n11 月 26 日的任务失败了两次。", false},
		{"我先看一下仓库。\n仓库有 2 个分支，查看 main 即可。", false},
		{"我先看一下。\n日志里先看报错，再读配置。", true},
		// A lead-in opens a step even when its action comes after a count or
		// a result word; only the forms that report what was found end the
		// plan (a header, a stated total, a closing status).
		{"我先看一下。\n最后给出结论。", true},
		{"我先确认一下。\n步骤：1. 读取配置；2. 运行测试。", true},
		{"我先整理一下。\n先把结果整理成表格。", true},
		{"我先看一下。\n先拉取最新的 5 条记录。", true},
		{"Let me first check the repo.\nStep 1: read the config.", true},
		{"我先看一下。\n先跟目前线上的配置做对比。", true},
		{"我先看一下。\n先打印返回值，再核对文档。", true},
		{"我先看一下。\n首先在 11 月 30 日之前确认窗口。", true},
		{"我先看一下。\n先在两个分支上分别跑测试。", true},
		{"我先看一下。\n最后把结论写进文档。", true},
		{"我先看一下。\n第一步：把 2 个服务的日志拉下来。", true},
		{"我先看一下。\n最后输出结果。", true},
		{"Let me first check the repo.\nFirst, pull the 3 latest runs.", true},
		{"我先看一下。\n先看看有没有 3 个以上的报错。", true},
		{"我先看一下。\n最后，测试全部成功。", false},
		{"我先看一下。\n首先，接口返回正常。", false},
		// A 到 the next step waits for is a precondition, not something
		// found; 报错/异常/超时 right after an action are its object; 干净
		// right after its verb or closing a 把 clause, and 通过 before 为止,
		// are the state a step is to reach.
		{"我先看一下。\n读到文件末尾后统计行数。", true},
		{"我先看一下。\n查到对应提交后回滚。", true},
		{"我先看一下。\n拿到 token 后调用接口。", true},
		{"我先看一下。\n等拿到权限再部署。", true},
		{"我先看一下。\n拿到结果后整理成表格。", true},
		{"我先看一下。\n找到入口函数后再加日志。", true},
		{"我先看一下。\n收到回调之后更新状态。", true},
		{"我先看一下。\n先修复报错。", true},
		{"我先看一下。\n最后排查异常。", true},
		{"我先看一下。\n先看日志，再定位报错。", true},
		{"我先看一下。\n首先复现超时，然后修复。", true},
		{"我先看一下。\n先下载日志，再分析报错。", true},
		{"我先看一下。\n先处理超时。", true},
		{"我先看一下。\n先定位这个报错。", true},
		{"我先看一下。\n先把环境清干净，再跑测试。", true},
		{"我先看一下。\n然后把分支整理干净。", true},
		{"我先看一下。\n先把工作区改干净再提交。", true},
		{"我先看一下。\n修到测试全部通过为止。", true},
		{"我先看一下。\n- 把临时文件删干净", true},
		// Any verb with the completive 到, and a completion followed by 后/
		// 再/才, names what the next step waits for.
		{"我先看一下。\n扫描到本地目录后比较差异。", true},
		{"我先看一下。\n下载完成后运行脚本。", true},
		{"我先看一下。\n上传完成后对比差异。", true},
		{"我先看一下。\n导入完成后重启服务。", true},
		{"我先看一下。\n同步完成后再部署。", true},
		{"我先看一下。\n构建完成后跑测试。", true},
		{"我先看一下。\n部署完成后验证接口是否正常。", true},
		{"我先看一下。\n安装完毕后再启动。", true},
		{"我先看一下。\n部署完成后接口返回 200。", false},
		{"我先看一下。\n检查到一半后报错。", false},
		// The same words still report what was found.
		{"我先看一下。\n查到 3 个失败用例。", false},
		{"我先看一下。\n找到两个仓库：api 和 web。", false},
		{"我先看一下。\n读取到的配置是 v2。", false},
		{"我先看一下。\n拿到了 token，接口返回 200。", false},
		{"我先看一下。\n查到原因后发现是配置错误。", false},
		{"我先看一下。\n查到后端日志里有 3 处报错。", false},
		{"我先看一下。\n最近一次成功。", false},
		{"我先看一下。\n接口超时。", false},
		{"我先看一下。\n测试全部通过。", false},
		{"我先看一下。\n构建报错。", false},
		{"我先看一下。\n日志里有 2 处报错。", false},
		{"我先看一下。\n工作区已经干净。", false},
		{"我先看一下。\n改动干净。", false},
		{"我先看一下。\n首先，部署报错。", false},
		{"我先看一下。\n最后，修复失败。", false},
		{"我先看一下。\n到目前为止测试全部通过。", false},
		{"", false},
		{"   \n\n  ", false},
	}
	for _, tc := range cases {
		if got := assistantProgressOnly(tc.text, nil); got != tc.progress {
			t.Errorf("assistantProgressOnly(%q) = %v, want %v", tc.text, got, tc.progress)
		}
	}
}

// A continuation is judged by its own output. The first run ended with only
// a plan after its tools; the continuation answers without tools. Joined with
// that plan, the answer read as more of it and was retried until 502 (Studio)
// or rejected (Bot).
func TestAssistantContinuationAnswerIsJudgedOnItsOwn(t *testing.T) {
	const answer = `- LOOP：后端研发\n- 状态：运行中`
	script := func(counter string) string {
		return `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0"; exit 0; fi
n=0
if [ -f '` + counter + `' ]; then read -r n < '` + counter + `'; fi
n=$((n + 1))
echo "$n" > '` + counter + `'
if [ "$n" -gt 1 ]; then
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"text","text":"` + answer + `"}]}}
{"type":"result","result":"` + answer + `"}
JSON
exit 0
fi
cat <<'JSON'
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"list-1","name":"mcp__agentflow__workflows_list","input":{}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"list-1","content":"[]"}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"我先查看项目里的 LOOP。\n在 v2 分支上跑测试。"}]}}
{"type":"result","result":"我先查看项目里的 LOOP。\n在 v2 分支上跑测试。"}
JSON
`
	}
	t.Run("studio generation", func(t *testing.T) {
		h, user := workbenchFixture(t)
		h.titleSummary = func(context.Context, domain.User, string) (string, error) { return "", nil }
		dir := t.TempDir()
		counter, bin := filepath.Join(dir, "calls"), filepath.Join(dir, "codebuddy")
		if err := os.WriteFile(bin, []byte(script(counter)), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
		h.generate = nil
		c, rec := workbenchContext(user, "POST", "/api/assistant/generations", bytes.NewBufferString(`{"projectId":"workbench","sessionId":"continued","clientRequestId":"continued-1","messages":[{"role":"user","content":"查看已有 LOOP 并给出结果"}]}`))
		h.startGeneration(c)
		if rec.Code != 202 {
			t.Fatalf("start: %s", rec.Body.String())
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			g, _ := h.repo.AssistantGeneration(user.ID, "continued")
			if g.Status != "running" {
				calls, _ := os.ReadFile(counter)
				if g.Status != "completed" || strings.TrimSpace(string(calls)) != "2" || !strings.Contains(string(g.Reply), "后端研发") {
					t.Fatalf("calls=%s status=%s error=%s reply=%s", strings.TrimSpace(string(calls)), g.Status, g.Error, g.Reply)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("generation timed out")
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	t.Run("bot", func(t *testing.T) {
		stubCLIModelDiscovery(t)
		_, h, bot := botFixture(t)
		dir := t.TempDir()
		counter, bin := filepath.Join(dir, "calls"), filepath.Join(dir, "codebuddy")
		if err := os.WriteFile(bin, []byte(script(counter)), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AGENTFLOW_CODEBUDDY_BIN", bin)
		reply, err := h.generateBotReply(context.Background(), bot, domain.BotConversation{SessionID: "bot-continued", ChatType: "single"}, nil, domain.BotInteraction{SenderID: "new-wecom-user", Content: "项目里的 LOOP"})
		calls, _ := os.ReadFile(counter)
		if err != nil || strings.TrimSpace(string(calls)) != "2" || !strings.Contains(reply, "后端研发") {
			t.Fatalf("calls=%s err=%v reply=%q", strings.TrimSpace(string(calls)), err, reply)
		}
	})
}

// A colon is skipped by its width: after a full-width "：" the object is read
// exactly as after a half-width ":". The same table pins how a colon list and
// 为 after each kind of verb are read.
func TestAssistantStepFindingInColonWidth(t *testing.T) {
	for _, tc := range []struct {
		verb, object string
		want         bool
	}{
		{"确认", "范围:为端口冲突", true},
		{"确认", "范围：为端口冲突", true},
		{"确认", "范围:后全绿", true},
		{"确认", "范围：后全绿", true},
		{"检查", "范围:配置文件和测试", false},
		{"检查", "范围：配置文件和测试", false},
		{"修改", "范围：后确保接口没问题", false},
		{"修改", "范围:后确保接口没问题", false},
		// A colon after a scope noun that lists bare names, either width.
		{"查看", "现在的配置：端口和超时", false},
		{"查看", "现在的配置:端口和超时", false},
		{"查看", "日志：端口冲突和超时", true},
		{"查看", "现在的配置：超时太短", true},
		{"查看", "现在的配置：端口已占用", true},
		// The enumeration comma 、 joins the listed parts as well; a part
		// that names a state ("端口冲突") still states the finding.
		{"查看", "现在的配置：端口、超时、并发", false},
		{"查看", "日志:端口、超时", false},
		{"查看", "参数：并发、重试次数", false},
		{"查看", "日志：端口冲突、超时", true},
		{"查看", "现在的配置：端口冲突、超时", true},
		// 为 after an analysing verb is a verdict only when it names a cause.
		{"分析", "为三大类", false},
		{"对比", "为表格", false},
		{"分析", "为端口冲突导致", true},
		{"确认", "为端口冲突", true},
		{"整理", "为端口冲突导致的问题清单", false},
	} {
		if got := assistantStepFindingIn(tc.verb, tc.object); got != tc.want {
			t.Errorf("assistantStepFindingIn(%q, %q) = %v, want %v", tc.verb, tc.object, got, tc.want)
		}
	}
}

// A colon or 、 list made only of state names reports what the run found and
// is the answer. Reviewing head 61670b95 showed the list was still read as a
// plan for every state besides 报错/超时/失败, so "查看日志：报错、卡住" was
// retried and the answer was lost.
func TestAssistantProgressOnlyJudgesStateListsAsFindings(t *testing.T) {
	for _, line := range []string{
		"查看日志：报错、卡住。",
		"查看日志：超时、卡死。",
		"查看日志：内存溢出、超时。",
		"查看日志：内存溢出、连接重置。",
		"查看日志：超时、重启。",
		"查看日志：报错、OOM。",
		"查看日志：空指针、超时。",
		"查看日志：报错、超时、卡住。",
		"查看日志：卡住。",
		"查看日志、卡住。",
		"查看日志、内存溢出。",
		"然后查看日志：报错、卡住。",
		"然后查看日志、内存溢出。",
	} {
		if assistantProgressOnly("我先看一下。\n"+line, nil) {
			t.Errorf("state list %q was judged a plan", line)
		}
	}
	for _, line := range []string{
		"查看日志：端口、超时。",
		"查看日志：端口、超时、并发。",
		"查看日志：端口、重试次数。",
		"查看现在的配置：端口和超时。",
		"查看日志、修复报错。",
		"查看日志、排查超时。",
		"查看日志、修复报错、排查超时。",
		"然后查看日志：端口、超时。",
		"然后查看日志、修复报错。",
	} {
		if !assistantProgressOnly("我先看一下。\n"+line, nil) {
			t.Errorf("aspect list %q was judged the answer", line)
		}
	}
	for _, tc := range []struct {
		object, list string
		want         bool
	}{
		{"日志", "报错、卡住", false},
		{"日志", "超时、重启", false},
		{"日志", "内存溢出、连接重置", false},
		{"日志", "端口、超时", true},
		{"现在的配置", "端口、超时、并发", true},
	} {
		if got := assistantStepColonLists(tc.object, tc.list); got != tc.want {
			t.Errorf("assistantStepColonLists(%q, %q) = %v, want %v", tc.object, tc.list, got, tc.want)
		}
	}
}

// The state-list answer goes through the real chat path: a Cursor-style
// joined result repeats the plan before the tool call, and the turn must be
// delivered once instead of being retried as a progress note.
func TestAssistantJoinedStateListAnswerIsNotRetried(t *testing.T) {
	runMultiLinePlanCase(t, "joined-state-list-answer", `我先看一下。\n查看日志：报错、卡住。`, "1", "报错、卡住")
	runMultiLinePlanCase(t, "joined-state-list-restart", `我先看一下。\n查看日志：超时、重启。`, "1", "超时、重启")
}

// A 、 list whose first item is itself a state is the object of the leading
// verb (修复/排查/检查), so the line is still a plan and must be retried;
// reviewing c77d600 showed these were delivered as the answer.
func TestAssistantPlanStateListsAreStillPlans(t *testing.T) {
	for _, line := range []string{
		"修复报错、卡死。",
		"排查死锁、内存泄漏。",
		"1. 修复空指针、超时",
		"检查超时、重试次数。",
	} {
		if !assistantProgressOnly("我先看一下。\n"+line, nil) {
			t.Errorf("plan state list %q was judged the answer", line)
		}
	}
	// The same lines through the real chat() path: the plan must be retried
	// once (calls=2) and the second reply delivered.
	answer := "项目里有四个 LOOP，均在正常运行。"
	runMultiLinePlanCase(t, "plan-state-list-fix-errors", `我先看一下。\n修复报错、卡死。`, "2", answer)
	runMultiLinePlanCase(t, "plan-state-list-deadlock", `我先看一下。\n排查死锁、内存泄漏。`, "2", answer)
	runMultiLinePlanCase(t, "plan-state-list-numbered", `我先看一下。\n1. 修复空指针、超时`, "2", answer)
}
