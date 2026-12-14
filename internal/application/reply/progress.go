package reply

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// In an imperative, "failed" may describe the tests to rerun. The exception
// is preserved only for a standalone instruction or its next planned step.
// A trailing outcome ("重跑失败的用例后还是报错") must be delivered.
var rerunFailedTarget = regexp.MustCompile(`(?m)^([ \t]*(?:(?:然后|接着|随后|先|再)[ \t]*)?(?:重跑|重试|重新运行|重新执行))[ \t]*(?:有失败的|失败的)[ \t]*(测试用例|用例|测试|任务|检查)([ \t]*[。.!！]?[ \t]*$|(?:后[，,]?|[，,])[ \t]*(再|然后|接着|随后)?)`)

// stripAssistantRerunFailedTarget drops "失败的" from a rerun instruction so
// the blocker list does not read it as a failure report. It does so only when
// what follows is clearly the next step ("重跑失败的用例，再查看日志。"); any
// other continuation ("重跑失败的测试，再次超时。", "…，然后定位到超时配置太
// 短。") keeps 失败, so the reply is delivered as main did. A standalone
// instruction keeps the exception only when it ends the reply or the next
// line is itself a step: "重跑失败的测试。\n还是红。" reports the outcome.
func stripAssistantRerunFailedTarget(text string) string {
	matches := rerunFailedTarget.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		// The instruction either ends its line or goes on after 后 or a
		// comma, with or without a connector: "重跑失败的测试，然后整理为
		// 表格", "重跑失败的测试，整理为表格".
		if tail := text[m[6]:m[7]]; strings.ContainsAny(tail, "，,") || strings.Contains(tail, "后") {
			rest, after := text[m[7]:], ""
			if loc := rerunSentenceEnd.FindStringIndex(rest); loc != nil {
				after = rest[loc[1]:]
				rest = rest[:loc[0]]
			}
			rest = strings.TrimSpace(rest)
			connector := ""
			if m[8] >= 0 {
				connector = text[m[8]:m[9]]
			}
			// A step on this clause does not make the rerun a plan when the
			// next line already reports the outcome ("…再查看日志。\n端口被占用。").
			if !rerunConnectsStep(connector, rest) || !rerunStandaloneStep(after) {
				continue
			}
		} else if !rerunStandaloneStep(text[m[1]:]) {
			continue
		}
		b.WriteString(text[last:m[0]])
		b.WriteString(text[m[2]:m[3]])
		b.WriteString(text[m[4]:m[5]])
		b.WriteString(text[m[6]:m[7]])
		last = m[1]
	}
	b.WriteString(text[last:])
	return b.String()
}

// rerunStandaloneStep reports whether what follows a rerun
// instruction is still the plan: no text at all, or every further line names
// the next step. "重跑失败的测试。\n然后查看日志。" stays a plan;
// "重跑失败的测试。\n然后查看日志。\n还是红。" reports the outcome.
func rerunStandaloneStep(after string) bool {
	for line := range strings.SplitSeq(after, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if rest, ok := cutAssistantListMarker(line); ok {
			line = rest
		}
		line = strings.TrimRight(line, "。.!！；;")
		if !rerunPlanClauses(line) {
			return false
		}
	}
	return true
}

// rerunOutcome opens what follows a connector when it reports how
// the rerun went rather than naming the next step: "再次超时", "然后又卡住",
// "接着发现还是报错".
var rerunOutcome = regexp.MustCompile(`^(?:次|一次|又|也|还|仍|依然|依旧|照样|同样|发现|结果|就|却|竟|全部|都)`)

// rerunSentenceEnd ends the clause after a connector that
// rerunConnectsStep judges.
var rerunSentenceEnd = regexp.MustCompile(`[。.!！；;\n]`)

// rerunOutcomeWord reports how the rerun went wherever it appears
// in the clause: "再跑还是红", "再查日志发现是端口冲突".
var rerunOutcomeWord = []string{"还是", "仍", "依然", "依旧", "照样", "又", "再次", "发现", "表明", "原来", "变绿", "变红"}

// rerunPlanVerb opens a clause that names the next step after a
// rerun. Anything else after a connector ("再跑一遍也报错", "然后全绿",
// "然后报错消失") is read as the outcome.
var rerunPlanVerb = regexp.MustCompile(`^(?:查看|查一下|查查|查|检查|核对|核查|对比|比对|比较|修复|修改|修正|修|定位|排查|整理|分析|汇总|收集|读取|阅读|看看|看下|看一下|看|确认|验证|复查|复核|调查|追查|记录|更新|调整|补充|补上|重跑|重试|重新运行|重新执行)`)

// rerunVerdictWord states a result unless the clause asks about it
// ("然后确认是否全部通过"): "然后确认是端口冲突", "再检查一遍全部正常".
var rerunVerdictWord = []string{"是", "全部", "都", "正常", "成功", "没问题", "一样", "相同", "通过", "失败", "报错", "超时", "被"}

// rerunQuestion asks what the next step looks for ("再查一下原因是
// 什么", "再看看日志是否正常"), so a verdict word in it is not a result.
var rerunQuestion = regexp.MustCompile(`是否|是不是|有没有|能否|能不能|会不会|吗|什么|哪[个些里]|为什么|为何|怎么|多少`)

// rerunStepConnector opens a later clause of the same plan step.
var rerunStepConnector = regexp.MustCompile(`^(?:然后|接着|随后|之后|再|并且|并|同时)\s*`)

// rerunClauseSep splits a continuation into its comma clauses. The
// enumeration comma 、 does not open a clause of its own: it joins parallel
// steps of the same plan ("然后查看日志、对比配置") or lists the parts a
// colon already announced ("检查现在的配置：端口、超时、并发"). What 、
// joins is judged part by part within its clause instead, so the list's bare
// names never reach the clause verb check as clause fragments.
var rerunClauseSep = regexp.MustCompile(`[，,]`)

// rerunPlanClauses reports whether every comma clause of rest names
// a next step: it opens with a step verb, has no result complement, and
// states no verdict except one it asks about.
func rerunPlanClauses(rest string) bool {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return false
	}
	for _, clause := range rerunClauseSep.Split(rest, -1) {
		clause = strings.TrimSpace(clause)
		clause = rerunStepConnector.ReplaceAllString(clause, "")
		if clause == "" {
			continue
		}
		if !rerunPlanClause(clause) {
			return false
		}
	}
	return true
}

// rerunPlanClause recognizes a step followed by further actions or
// a list of objects. A finding such as "查看日志、端口冲突" ends the plan.
func rerunPlanClause(clause string) bool {
	loc := rerunPlanVerb.FindStringIndex(clause)
	if loc == nil {
		return false
	}
	if rerunOutcome.MatchString(clause) {
		return false
	}
	for _, word := range rerunOutcomeWord {
		if strings.Contains(clause, word) {
			return false
		}
	}
	if rerunQuestion.MatchString(clause) {
		return true
	}
	// The step's own object may name what failed ("修复报错", "定位超时原
	// 因"); only a finding or a verdict after the object is a result.
	if stepReportsOutcome(clause) {
		return false
	}
	object := clause[loc[1]:]
	// The parts a colon lists were already vetted as bare names ("查看现在
	// 的配置：端口和超时").
	if i := strings.IndexAny(object, "：:"); i >= 0 {
		_, size := utf8.DecodeRuneInString(object[i:])
		if stepColonLists(object[:i], object[i+size:]) {
			object = object[:i]
		}
	}
	for i, part := range strings.Split(object, "、") {
		part = strings.TrimSpace(part)
		part = rerunStepConnector.ReplaceAllString(part, "")
		if part == "" {
			continue
		}
		if i == 0 {
			for _, word := range rerunVerdictWord {
				if strings.Contains(part, word) && !rerunObjectNoun(part, word) {
					return false
				}
			}
			continue
		}
		if rerunPlanVerb.MatchString(part) {
			if !rerunPlanClause(part) {
				return false
			}
		} else if !stepListName(part, false) {
			return false
		}
	}
	return true
}

// rerunObjectNoun reports whether word is the head of the step's
// object ("修复报错", "定位超时原因", "确认失败的用例", "查看日志里已有的报
// 错") rather than a finding ("看一下日志，端口被占用", "检查一遍全部正常").
func rerunObjectNoun(object, word string) bool {
	switch word {
	case "报错", "超时", "失败":
		trimmed := strings.TrimLeft(object, " \t一下遍次")
		return strings.HasPrefix(trimmed, word) || strings.Contains(object, "的"+word)
	}
	return false
}

func rerunReportsOutcome(rest string) bool {
	if rerunOutcome.MatchString(rest) {
		return true
	}
	for _, word := range rerunOutcomeWord {
		if strings.Contains(rest, word) {
			return true
		}
	}
	return !rerunPlanClauses(rest)
}

// rerunConnectsStep reports whether the clause after a rerun
// instruction names the next step. A clause without a connector
// ("重跑失败的测试，整理为表格") is read as if it had one.
func rerunConnectsStep(connector, rest string) bool {
	if rest == "" || rerunReportsOutcome(rest) {
		return false
	}
	if connector == "" {
		connector = "然后"
	}
	// "在 Windows 上的" only places the step's object ("修复在 Windows 上的
	// 路径问题"); its 在 is not a statement that something is somewhere.
	step := stepPlaceAttr.ReplaceAllString(rest, "")
	return planStep(connector+rest) && (planProse(step) || planBareStep(step))
}

// stepPlaceAttr is a place that qualifies a step's object:
// "在 Windows 上的", "在 main 分支上的", "在日志里的".
var stepPlaceAttr = regexp.MustCompile(`在[^，,、。；;：:！!？?]{1,20}?(?:上|里|中|内|下)的`)

// ProgressOnly is a bounded fallback for CLIs without an explicit finish reason.
// Input must already be restricted to the main agent after its final tool call.
func ProgressOnly(message string) bool {
	text := strings.TrimSpace(message)
	if text == "" || len(text) > 2400 || utf8.RuneCountInString(text) > 600 || strings.Contains(text, "```") {
		return false
	}
	text = stripAssistantRerunFailedTarget(text)
	for _, blocker := range []string{"无法", "不能", "失败", "缺少", "不可用", "需要你", "请提供", "请确认", "请选择", "？", "?", "已完成", "已生成", "已创建", "已启动", "已保存", "run-"} {
		if strings.Contains(text, blocker) {
			return false
		}
	}
	// A progress note opens with a plan and only continues it: more plan
	// sentences, "然后…" steps, the list of steps it is about to take, or
	// plain prose steps ("先确认分支，再读取提交记录。"). A line carrying a
	// result (perfective 了, counts, dates, 结论/结果…) is an answer, and an
	// opening that reports work already done ("我先查了…，结论如下。") is the
	// start of an answer, not a plan.
	opened, announced, firm := false, false, false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !opened {
			if !progressSentence(line) {
				return false
			}
			opened, announced = true, announcesAnswer(line)
			firm = announced && answerFirm.MatchString(line)
			// "我先说结论：可以合并。" carries the answer on its opening line;
			// "我先说结论，再展开原因。" only announces it and goes on planning.
			if firm && announcementRest(line) != "" && !announcementPlansAhead(line) {
				return false
			}
			continue
		}
		if announced {
			// "我先说结论：" or "我先总结一下：" followed by more lines opens
			// the answer.
			if firm {
				return false
			}
			// "我先说一下：" opens a list of steps as readily as an answer:
			// a list item continues the plan only when it names a step to
			// take, and any other line is judged as after a plan opening.
			if rest, ok := cutAssistantListMarker(line); ok {
				if !planStep(line) || !(planProse(rest) || planBareStep(rest)) {
					return false
				}
				continue
			}
		}
		if !progressSentence(line) && !planStep(line) && !planProse(line) && !planBareStep(line) {
			return false
		}
	}
	return opened
}

// answerFirm names the answer in an opening that introduces it
// ("我先说结论：", "我先总结一下："); "我先说一下：" or "我先讲一下："
// introduce a plan as readily as an answer.
var answerFirm = regexp.MustCompile(`结论|结果|答案|现状|总结|概括|报告|汇报|回答`)

// announcementRest is what follows the announcement on its own
// line, as "可以合并。" in "我先说结论：可以合并。".
