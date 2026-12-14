package reply

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func announcementRest(line string) string {
	loc := announcementBreak.FindStringIndex(line)
	if loc == nil {
		return ""
	}
	return strings.TrimSpace(line[loc[1]:])
}

var announcementBreak = regexp.MustCompile(`[：:，,。]`)

// announcementPlansAhead reports whether what follows the answer
// announcement on its line is only the next steps, as "再展开原因。" in
// "我先说结论，再展开原因。" or "然后继续排查日志。" in "我先说一下结论，然后
// 继续排查日志。": the answer itself has not been written yet. A colon
// introduces the answer ("我先说结论：再等等就好。"), and every clause must
// be such a step, so "我先说结论，再说原因：缓存过期。" carries the answer.
func announcementPlansAhead(line string) bool {
	loc := announcementBreak.FindStringIndex(line)
	if loc == nil {
		return false
	}
	if brk := line[loc[0]:loc[1]]; brk == "：" || brk == ":" {
		return false
	}
	rest := strings.TrimSpace(line[loc[1]:])
	for rest != "" {
		clause, next := rest, ""
		if loc := announcementBreak.FindStringIndex(rest); loc != nil {
			clause, next = rest[:loc[0]], rest[loc[1]:]
		}
		clause, next = strings.TrimSpace(clause), strings.TrimSpace(next)
		if clause != "" {
			if _, listed := cutAssistantListMarker(clause); listed || !planStep(clause) {
				return false
			}
		}
		rest = next
	}
	return true
}

// progressSentence reports whether a line announces what the model
// is about to do. "我先查了…" reports what it did and is not a plan.
func progressSentence(text string) bool {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"稍等", "请稍等", "好的，我先", "我先", "让我先", "接下来我会", "接下来我将", "我会先", "I'll first", "Let me first"} {
		if rest, ok := strings.CutPrefix(text, prefix); ok {
			return !reportsDoneWork(rest)
		}
	}
	return false
}

// answerOpening follows "我先" in a line that introduces the answer
// written below it, as in "我先说结论：" or "我先总结一下：".
var answerOpening = regexp.MustCompile(`^(?:我先|让我先|我会先)?(?:说|讲|给|报告|汇报|总结|概括|回答|简单说)(?:一下)?(?:结论|结果|答案|现状)?\s*[：:，,。]?\s*$|^(?:我先|让我先)(?:说|讲|给出?|汇报)(?:一下)?(?:结论|结果|答案)`)

func announcesAnswer(line string) bool {
	// Identify the announcement independently of the inline answer after it.
	if loc := announcementBreak.FindStringIndex(line); loc != nil {
		line = line[:loc[0]]
	}
	for _, prefix := range []string{"好的，我先", "我先", "让我先", "我会先"} {
		if rest, ok := strings.CutPrefix(line, prefix); ok {
			return answerOpening.MatchString(rest) || answerOpening.MatchString(line)
		}
	}
	return false
}

// planStep reports whether a line after a plan opening continues
// it: a "然后…" step or a list item naming a step still to take.
func planStep(line string) bool {
	if rest, ok := cutAssistantListMarker(line); ok {
		return rest != "" && !reportsDoneWork(rest) && !planStatesVerdict(rest) && !stepListsFinding(rest)
	}
	for _, prefix := range []string{"然后", "接着", "随后", "之后", "再", "Then", "Next"} {
		if rest, ok := strings.CutPrefix(line, prefix); ok {
			return !reportsDoneWork(rest) && !planStatesVerdict(rest) && !stepListsFinding(rest)
		}
	}
	return false
}

// stepOpener opens the clause of a step that follows a connector,
// as in "然后确认为端口冲突" or "再查看日志：端口冲突".
var stepOpener = regexp.MustCompile(`^(?:重新)?(?:查看|查一下|查查|查|检查|核对|核查|对比|比对|比较|修复|修改|修正|修|定位|排查|整理|分析|汇总|收集|读取|阅读|看看|看下|看一下|看|确认|验证|复查|复核|调查|追查|记录|更新|调整|补充|补上|重跑|重试|重新运行|重新执行)`)

// stepQuestion asks about a state ("然后确认是否全部通过"), so
// what follows the question verb is not a finding.
var stepQuestion = regexp.MustCompile(`是否|有没有|能否|能不能|会不会|吗|什么|哪[个些里]?|为什么|为何|怎么|多少|谁|了没`)

// stepComplement turns a step verb into a finding: "定位到",
// "排查出", "查了". It must follow the verb directly, and 出/完 inside a
// noun ("检查输出", "查看完整日志", "查看完成情况") is part of the object.
var stepComplement = regexp.MustCompile(`^(?:到|下来|了|出[^输错]|完[^整成])`)

// stepJudgeVerb opens a step that judges what it looks at, so a
// 为 right after it states the verdict ("确认为端口冲突", "定位为超时",
// "排查为缓存问题"). After a step verb that transforms its object 为 names
// the target ("整理为表格", "修改为异步调用", "更新为最新版本").
var stepJudgeVerb = regexp.MustCompile(`^(?:重新)?(?:查看|查一下|查查|查|检查|核对|核查|定位|排查|看看|看下|看一下|看|确认|验证|复查|复核|调查|追查)$`)

// stepAnalyseVerb takes 为 either way: "分析为三大类" and "对比为
// 表格" name the form the step produces, "分析为端口冲突导致" states what
// the analysis found. Only a cause (stepCause) makes it a verdict.
var stepAnalyseVerb = regexp.MustCompile(`^(?:重新)?(?:分析|对比|比对|比较)$`)

// stepCause closes a verdict that names what caused the outcome:
// "分析为端口冲突导致", "分析为端口冲突导致的超时", "分析为配置错误所致".
var stepCause = regexp.MustCompile(`导致|引起|造成|所致|引发|致使`)

// stepFindingSubject names what a finding is about, so 为 or 在
// after it states the finding ("定位原因为端口冲突", "确认问题在配置文件").
// Without such a subject 在 opens a place in the step's own object
// ("记录在文档里", "修复在 Windows 上的路径问题").
var stepFindingSubject = regexp.MustCompile(`(?:原因|根因|问题|结果|结论|故障|错误|报错|异常|症结|瓶颈|bug|Bug|BUG)(?:出|就|应该|应当|主要)?(?:为|在)`)

// stepStateWord states a state when it is the predicate of the
// clause ("检查日志没有异常", "检查端口已释放", "检查日志已无明显的异常").
// 无法 is not a state, and 并无 is matched as 无.
var stepStateWord = regexp.MustCompile(`没有|已经|已|无`)

// stepObjectLead may open a step's object before a state word that
// qualifies it, any number of times: "检查一下已有的测试用例", "核对所有这些
// 没有提交的改动", "检查一遍所有已有的测试用例".
var stepObjectLead = regexp.MustCompile(`^(?:一下|一遍|一次|下|遍|所有|全部|这些|那些|这个|那个|各个|每个|\s)*$`)

// stepObjectPlace is a place in front of the state word ("项目里",
// "日志里", "仓库中", "main 分支上"). It may open an object qualified by
// 已/已经 ("检查项目里已有的配置", "查看日志里已经存在的错误"), but before
// 没有/无 it makes an existential finding ("检查日志里没有新的异常").
var stepObjectPlace = regexp.MustCompile(`^(?:一下|一遍|一次|下|遍|所有|全部|这些|那些|各个|每个|\s)*(?:在\s*)?[^，,、。；;：:！!？?\s]+(?:\s+[^，,、。；;：:！!？?\s]+)*?(?:里面|里|中|上|内)(?:一下|一遍|所有|全部|这些|那些|各个|每个|\s)*$`)

// stepQualifierSpan is how far, in runes, the 的 of an attribute
// may follow its state word: "已有的", "无用的", "没有提交的", "已经存在的".
const stepQualifierSpan = 3

// stepStateQualifies reports whether the state word at
// object[start:end] only qualifies the step's object ("检查已有的测试用例",
// "检查无用的依赖", "核对所有这些没有提交的改动", "检查项目里已有的配置").
// It does so only when a 的 closes a short attribute right after it, and
// what comes before it is a quantifier or demonstrative
// (stepObjectLead) or, for 已/已经, a place (stepObjectPlace).
// With a subject in front ("检查日志已无明显的异常", "检查日志没有新的异常"),
// an existential after a place ("检查日志里没有新的异常"), another state word
// before 的 ("确认日志里已经没有之前的异常") or a verb phrase ("检查日志已经
// 有新的报错") it is the predicate and states the finding.
func stepStateQualifies(object string, start, end int) bool {
	lead, word := strings.TrimSpace(object[:start]), object[start:end]
	if !stepObjectLead.MatchString(lead) {
		if !strings.HasPrefix(word, "已") || stepStateWord.MatchString(lead) || !stepObjectPlace.MatchString(lead) {
			return false
		}
	}
	attr, _, ok := strings.Cut(object[end:], "的")
	if !ok || attr == "" || utf8.RuneCountInString(attr) > stepQualifierSpan {
		return false
	}
	// "已有的" qualifies; "已经有新的报错" states what is there now.
	if strings.HasPrefix(attr, "有") && attr != "有" {
		return false
	}
	return !strings.ContainsFunc(attr, unicode.IsSpace) && !strings.ContainsAny(attr, "，,、。；;：:") && !stepStateWord.MatchString(attr)
}

// stepThen opens the next step after a completed action in the same
// clause: "检查完依赖再升级" names an order, not what the check found.
var stepThen = regexp.MustCompile(`再|然后|接着|随后|之后`)

// stepReportsOutcome reports whether a clause after a rerun
// instruction names a step to take ("然后修复报错", "再查看日志") or states
// its outcome ("然后确认为端口冲突", "再查看日志：端口冲突"). It only decides
// whether a rerun keeps 失败: an outcome keeps it, so the reply is delivered
// as main did. Ordinary "然后…" plan steps do not go through it; there the
// same markers are as often part of the step ("然后整理为表格", "然后检查已有
// 的测试用例").
func stepReportsOutcome(rest string) bool {
	rest = strings.TrimSpace(rest)
	rest = rerunStepConnector.ReplaceAllString(rest, "")
	if rest == "" {
		return false
	}
	loc := stepOpener.FindStringIndex(rest)
	if loc == nil {
		return false
	}
	if stepQuestion.MatchString(rest) {
		return false
	}
	object := rest[loc[1]:]
	if object == "" {
		return false
	}
	// "修到测试全部通过为止" names the state a step runs until, and
	// "查到对应提交后回滚" names a precondition for the next step.
	if strings.Contains(rest, "为止") {
		return false
	}
	if plan, matched := planStatesPrecondition(rest); matched && plan {
		return false
	}
	if stepComplement.MatchString(object) {
		return !stepThen.MatchString(object)
	}
	return stepFindingIn(rest[:loc[1]], object)
}

// stepGoalStart follows a perfective 后 that opens a precondition
// the next step is to reach ("修改后确保接口没问题"), not a finding.
var stepGoalStart = []string{"确保", "保证", "验证", "确认", "检查", "再", "继续", "然后", "接着", "随后"}

// stepScopeNoun closes an object whose parts a colon goes on to
// list: "查看现在的配置：端口和超时", "核对这些参数：并发和重试次数",
// "查看日志：端口、超时".
var stepScopeNoun = regexp.MustCompile(`(?:配置|设置|参数|选项|字段|范围|内容|重点|几项|几点|方面|指标|日志)$`)

// stepListSep joins the parts of such a list.
var stepListSep = regexp.MustCompile(`\s*(?:以及|和|及|与|跟|、)\s*`)

// stepListPartState names the state a thing is in ("端口冲突",
// "端口占用") rather than an aspect of the object, so a part carrying it
// states a finding even behind a scope noun that also opens bare names
// ("查看日志：端口冲突" vs "查看日志：端口、超时").
var stepListPartState = regexp.MustCompile(`冲突|异常|占用|死锁|崩溃|挂掉|泄露|泄漏`)

// stepColonLists reports whether a colon after a step's object
// lists the parts the step covers rather than stating what it found: the
// object ends in a scope noun and the colon is followed by two or more bare
// names ("查看现在的配置：端口和超时", "检查现在的配置：端口、超时、并发",
// "查看日志：端口、超时"). "再查看日志：端口冲突", "查看现在
// 的配置：超时太短" and a list of bare state names only ("查看日志：报
// 错、超时") state a finding: names that all state how the run turned out
// report it, while a list that names an aspect besides a state
// ("核对参数：并发、超时") lists what the step goes on to check.
func stepColonLists(object, list string) bool {
	if !stepScopeNoun.MatchString(strings.TrimSpace(object)) {
		return false
	}
	parts := stepListSep.Split(strings.TrimSpace(list), -1)
	if len(parts) < 2 {
		return false
	}
	bareStates := 0
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if !stepListName(part, true) {
			return false
		}
		if stepBareStateName(part) {
			bareStates++
		}
	}
	return bareStates < len(parts)
}

// stepBareStatePhrase names how a run turned out as a short noun
// phrase ("卡住", "内存溢出", "连接重置", "重启") or as a noun carrying such
// a state ("数据库连接超时", "端口被占用"): a colon or 、 list made only of
// these reports what was found, not the aspects the step will check. The
// list of single verdict words above is not enough here: a reply such as
// "查看日志：报错、卡住" was read as a plan and retried.
var stepBareStatePhrase = regexp.MustCompile(`(?i)^(?:` +
	`\p{Han}{0,4}(?:超时|报错|失败|卡住|卡死|卡顿|卡着|溢出|泄漏|泄露|重置|重启|断开|掉线|阻塞|死锁|挂起|崩溃|异常|错误|占用|冲突|拒绝|耗尽|无响应|未响应|不响应)` +
	`|空指针|宕机|熔断|限流|降级|雪崩|丢包|OOM|panic|crash|hang|hung|stuck|timeout|timed out|error|failed|failure|overflow|reset` +
	`)$`)

// stepBareStateName reports whether part is a bare state word
// ("报错", "超时", "失败", "卡住", "内存溢出") rather than an aspect of the
// object a colon list names ("端口", "并发", "重试次数").
func stepBareStateName(part string) bool {
	for _, word := range rerunVerdictWord {
		if part == word && rerunObjectNoun(word, word) {
			return true
		}
	}
	return stepBareStatePhrase.MatchString(strings.TrimSpace(part))
}

func stepListName(part string, allowVerdictNoun bool) bool {
	if part == "" || utf8.RuneCountInString(part) > stepListPartMax ||
		stepStateWord.MatchString(part) || rerunOutcome.MatchString(part) ||
		strings.ContainsAny(part, "，,。；;：:") || planStatement.MatchString(part) ||
		stepListPartState.MatchString(part) {
		return false
	}
	for _, word := range rerunVerdictWord {
		if strings.Contains(part, word) && !(allowVerdictNoun && strings.HasSuffix(part, word) && rerunObjectNoun(word, word)) {
			return false
		}
	}
	for _, word := range rerunOutcomeWord {
		if strings.Contains(part, word) {
			return false
		}
	}
	return true
}

// stepListsFinding reports whether a step's object lists only what
// the step found rather than the parts it will check: a colon list made of
// states only ("查看日志：报错、卡住", "查看日志：端口冲突、超时") or a 、
// list whose later item is a bare state ("查看日志、内存溢出"). A list that
// names an aspect besides the states ("查看日志：端口、超时") or whose later
// items are further steps ("查看日志、修复报错") is still a plan.
func stepListsFinding(line string) bool {
	line = strings.TrimSpace(line)
	for _, prefix := range []string{"然后", "接着", "随后", "之后", "再", "Then", "Next"} {
		line = strings.TrimPrefix(line, prefix)
	}
	line = strings.TrimSpace(line)
	loc := stepOpener.FindStringIndex(line)
	if loc == nil {
		return false
	}
	object := strings.TrimSpace(strings.TrimRight(line[loc[1]:], "。.!！；;"))
	if object == "" {
		return false
	}
	if i := strings.IndexAny(object, "：:"); i >= 0 {
		before := strings.TrimSpace(object[:i])
		if !stepScopeNoun.MatchString(before) {
			return false
		}
		_, size := utf8.DecodeRuneInString(object[i:])
		return !stepColonLists(before, object[i+size:])
	}
	parts := stepListSep.Split(object, -1)
	if len(parts) < 2 {
		return false
	}
	// When the first item is itself a state, the leading verb governs the
	// states ("修复报错、卡死", "排查死锁、内存泄漏"): the line lists what the
	// step will do, not what it found. Only a plain object followed by a
	// state ("查看日志、内存溢出") reports a finding.
	if first := strings.TrimSpace(parts[0]); stepBareStateName(first) || stepListPartState.MatchString(first) {
		return false
	}
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if part == "" || rerunPlanVerb.MatchString(part) {
			continue
		}
		if stepBareStateName(part) || stepListPartState.MatchString(part) {
			return true
		}
	}
	return false
}

// stepListPartMax bounds, in runes, one name in such a list.
const stepListPartMax = 8

// stepFindingIn reports whether a step's object states how things
// turned out: "确认为端口冲突", "定位原因为端口冲突", "排查原因：端口冲突",
// "检查日志没有异常", "检查端口已释放", "修复后全绿", "确认问题在配置文件".
// verb is the step verb the object follows. Each marker counts only where it
// states a finding: 为 after a judging verb, after an analysing verb when it
// names a cause, or after a finding subject, 在 after a finding subject, 没有/无/已 as the
// predicate rather than opening a short attribute of the object
// (stepStateQualifies). "整理为表格", "记录在文档里", "检查已有的
// 测试用例" and "检查无用的依赖" are still steps. A colon, half or full
// width, that opens a plan header ("检查范围：配置文件和测试") or lists the
// parts of the object ("查看现在的配置：端口和超时") is part of the step.
func stepFindingIn(verb, object string) bool {
	i := strings.IndexAny(object, "：:")
	if i >= 0 {
		before := object[:i]
		header := false
		for _, lead := range planLeadIn {
			if strings.HasPrefix(strings.TrimSpace(before), lead) {
				header = true
				break
			}
		}
		_, size := utf8.DecodeRuneInString(object[i:])
		if !header && !stepColonLists(before, object[i+size:]) {
			return true
		}
		object = object[i+size:]
	}
	if strings.HasPrefix(object, "后") {
		tail := strings.TrimSpace(object[len("后"):])
		for _, goal := range stepGoalStart {
			if strings.HasPrefix(tail, goal) {
				return false
			}
		}
		return true
	}
	if strings.Contains(object, "确实") {
		return true
	}
	if strings.HasPrefix(object, "为") && (stepJudgeVerb.MatchString(verb) ||
		stepAnalyseVerb.MatchString(verb) && stepCause.MatchString(object)) {
		return true
	}
	if stepFindingSubject.MatchString(object) {
		return true
	}
	for _, loc := range stepStateWord.FindAllStringIndex(object, -1) {
		if object[loc[0]:loc[1]] == "无" && strings.HasPrefix(object[loc[1]:], "法") {
			continue
		}
		if !stepStateQualifies(object, loc[0], loc[1]) {
			return true
		}
	}
	return false
}

var listMarker = regexp.MustCompile(`^(?:[-*•·]|\d{1,2}[.、)）]|[(（]\d{1,2}[)）]|[①-⑳]|[一二三四五六七八九十]{1,3}、)\s*`)

// planLeadIn opens a line that names a step of the plan in prose
// rather than as a list item, as in "首先读取配置文件和测试。" or
// "检查范围：配置文件和测试。".
var planLeadIn = []string{"首先", "先", "第一步", "第二步", "第三步", "最后", "具体步骤", "步骤", "计划", "检查范围", "检查", "目标", "范围", "First", "first", "Step"}

// planVerb is an action a plan step is made of, without the
// perfective 了 ("先确认分支" plans the check; "先确认了分支" reports it).
// 测试 is left out: as a noun it opens reports ("测试失败 3 个", "测试挂在
// 网络超时"), and a step that runs tests names 跑/运行 as well.
var planVerb = []string{"读", "看", "查", "搜", "跑", "运行", "执行", "检查", "确认", "汇总", "整理", "对比", "分析", "验证", "修改", "实现", "记录", "列出", "定位", "复现", "关注", "核对", "排查", "梳理"}

// planVerbEN is the English counterpart of planVerb, matched
// as whole words: "It reads the config on start." describes the code, it does
// not plan a read.
var planVerbEN = regexp.MustCompile(`(?i)\b(?:review|read|check|run|test)\b`)

// planVerdictMark states how things are ("测试全过", "接口没问题", "lint 干净").
// A plan names such a state only as something still to be verified, so a line
// carrying it without a check intent is an answer.
var planVerdictMark = []string{"全过", "都过", "通过", "没问题", "没有问题", "无异常", "没有异常", "干净"}

// planCheckIntent marks a verdict as still to be verified or
// reached, as in "确认测试都通过", "看看有没有异常", "改代码，让测试通过" or
// "跑测试直到全部通过".
var planCheckIntent = []string{"确认", "检查", "验证", "看看", "看下", "看一下", "是否", "有没有", "能否", "会不会", "让", "确保", "保证", "直到", "使得", "使其"}

// planPassSubject is what 通过 can be a verdict about. "再通过 API
// 拉取提交记录" uses 通过 as "via" and stays a step.
var planPassSubject = []string{"测试", "单测", "用例", "构建", "CI", "ci", "门禁", "lint"}

// planPassActSubject is a check that can also be the verb before a
// "via" 通过: "检查通过，工作区干净。" states the verdict, "检查通过 API 拿到
// 的数据" plans a check. It is the verdict's subject only when 通过 closes
// the clause.
var planPassActSubject = []string{"检查", "审核", "校验"}

// planCleanupVerb precedes 干净 in a step ("把临时目录清理干净")
// rather than describing a state ("lint 也干净").
var planCleanupVerb = []string{"清理", "清空", "清除", "删除", "删掉", "擦", "洗", "扫", "收拾"}

// planCleanComplement is a verb that takes 干净 as its result
// complement right after it ("清干净", "整理干净", "改干净"): the step makes
// something clean. A state is stated with an adverb or a subject instead
// ("工作区已经干净", "lint 也干净").
var planCleanComplement = []string{"清", "理", "扫", "弄", "搞", "洗", "擦", "删", "改", "收拾", "打扫"}

// planCleanGoal reports whether the 干净 at i is the result a step
// is to reach: a complement right after its verb, or the end of a 把
// construction ("把分支整理干净", "把环境弄得干净").
func planCleanGoal(line string, i int) bool {
	before := strings.TrimSuffix(line[:i], "得")
	for _, verb := range planCleanComplement {
		if strings.HasSuffix(before, verb) {
			return true
		}
	}
	clause := before
	if loc := planClause.FindAllStringIndex(clause, -1); len(loc) > 0 {
		clause = clause[loc[len(loc)-1][1]:]
	}
	return strings.Contains(clause, "把")
}

// planTargetIn reports whether line names the state a step runs
// until, as in "修到测试全部通过为止". "到目前为止" dates a report instead.
func planTargetIn(line string) bool {
	for _, since := range []string{"目前为止", "现在为止", "今为止", "此为止"} {
		line = strings.ReplaceAll(line, since, "")
	}
	return strings.Contains(line, "为止")
}

func planStatesVerdict(line string) bool {
	if planTargetIn(line) {
		return false
	}
	if strings.Contains(line, "通过") {
		// The verdict's own subject is not a check intent: "检查通过" states
		// the result, "确认检查通过" still plans to verify it.
		rest, ok := planPassVerdict(line)
		return ok && !planCheckIntentIn(rest)
	}
	if i := strings.Index(line, "干净"); i >= 0 && !planCheckIntentIn(line) {
		for _, verb := range planCleanupVerb {
			if strings.Contains(line[:i], verb) {
				return false
			}
		}
		return !planCleanGoal(line, i)
	}
	if strings.Contains(line, "干净") {
		return false
	}
	if planCheckIntentIn(line) {
		return false
	}
	for _, mark := range planVerdictMark {
		if strings.Contains(line, mark) {
			return true
		}
	}
	return false
}

func planCheckIntentIn(line string) bool {
	for _, intent := range planCheckIntent {
		if strings.Contains(line, intent) {
			return true
		}
	}
	return false
}

// planPassVerdict reports whether 通过 is a verdict: it follows a
// subject it passes ("测试通过", "单测都通过") or closes a clause
// ("测试都通过，可以合并。"). It also returns the line without that verdict
// so the caller can look for a check intent around it.
func planPassVerdict(line string) (string, bool) {
	for i := 0; ; {
		j := strings.Index(line[i:], "通过")
		if j < 0 {
			return line, false
		}
		j += i
		before := line[:j]
		for _, skip := range []string{"全部", "都", "均", "也", "已经", "已"} {
			for strings.HasSuffix(before, skip) {
				before = strings.TrimSuffix(before, skip)
			}
		}
		after := line[j+len("通过"):]
		rest := strings.TrimSpace(after)
		next, _ := utf8.DecodeRuneInString(rest)
		closes := rest == "" || strings.ContainsRune("，,。.；;！!、", next)
		for _, subject := range planPassSubject {
			if strings.HasSuffix(before, subject) {
				return strings.TrimSuffix(before, subject) + after, true
			}
		}
		for _, subject := range planPassActSubject {
			if closes && strings.HasSuffix(before, subject) {
				return strings.TrimSuffix(before, subject) + after, true
			}
		}
		if closes {
			return line[:j] + after, true
		}
		i = j + len("通过")
	}
}

// planResultMark is a word a plan line does not carry: it reports
// what was found (conclusions) instead of what is next.
var planResultMark = []string{"结论", "结果", "如下", "共", "只有", "一致", "返回", "显示", "分别", "已经", "完成", "失败", "正常"}

var planListRange = regexp.MustCompile(`^(?:显示|返回)(?:最近|最新|最早|前|最后)(?:的)?\s*(?:\d+|[一二两三四五六七八九十]+)\s*[条次个项行名份]`)

// planResultNoun is a noun that contains a result mark without
// reporting anything ("把返回值和文档核对" plans a check).
var planResultNoun = []string{"返回值"}

// planFound matches a verb with the completive 到 that reports
// what a step turned up, as in "查到 3 个失败用例", "找到两个仓库" or
// "读取到的配置是 v2".
var planFound = regexp.MustCompile(`\p{Han}?(?:查|找|看|搜|拿|读|取|收|得)到`)

// planReportHeader opens a report under a header such as
// "检查结果：" or "最后结论：", which no plan step uses.
var planReportHeader = regexp.MustCompile(`(?:结论|结果|如下)\s*[：:]`)

// planCJKNumber matches counts written as Chinese numerals, as in
// "项目里有两个 LOOP".
var planCJKNumber = regexp.MustCompile(`[一二两三四五六七八九十][个条位项次]`)

// planDigitsOrDate matches numbers, dates and versions.
// 月/日/号 count only after a numeral: "日志" and "号码" are plain words.
var planDigitsOrDate = regexp.MustCompile(`\d|[一二三四五六七八九十][月日号]`)

// planPerfective matches the perfective 了 that reports a step as
// done. 了解/除了/为了 are plain words, not completions.
var planPerfective = regexp.MustCompile(`了`)

// planQuestion opens an embedded question whose 了 belongs to what
// is being looked into, as in "看看为什么测试挂了" or "看看改了哪些文件".
var planQuestion = []string{"为什么", "为何", "怎么", "哪", "什么", "是否", "有没有", "多少", "谁", "了没", "吗"}

func planHasPerfective(line string) bool {
	for _, word := range []string{"了解", "除了", "为了"} {
		line = strings.ReplaceAll(line, word, "")
	}
	for _, clause := range planClause.Split(line, -1) {
		if !planPerfective.MatchString(clause) {
			continue
		}
		question := false
		for _, word := range planQuestion {
			if strings.Contains(clause, word) {
				question = true
				break
			}
		}
		if !question {
			return true
		}
	}
	return false
}

var planClause = regexp.MustCompile(`[，,。；;！!]`)

// These imperatives can follow a project, branch or object before the verb.
// Digits in that scope (such as "在 v2 分支上") are part of the target.
// A line opening with 对比 starts with the verb itself, not with 对 and a
// scope ("对比两次运行的结果" is not 对 + "比两次运行").
var planCommand = regexp.MustCompile(`^(?:(?:(?:在|把)[^，,。；;：:！？!?\n]+?|对[^比，,。；;：:！？!?\n][^，,。；;：:！？!?\n]*?)(?:跑|运行|执行|检查|验证|核对|列出|对比|比较|拉取|打开|编译)|(?:比较|对比|拉取|打开|编译))`)

// 比较 also modifies adjectives ("比较稳定" describes a result).
var planComparisonDegree = regexp.MustCompile(`^(?:快|慢|好|差|高|低|多|少|简单|复杂|稳定|清晰|方便)(?:[，,。；;！!]|$)`)

// An action used as a noun or followed by a measured outcome reports a result.
var planCommandReport = regexp.MustCompile(`^(?:的|了|器|状态|速度|时间)|(?:耗时|用时|发现|得到|结果(?:是|为))`)

// planProse reports whether a line after a plan opening continues
// the plan in prose: it opens with a plan lead-in or names a step to take,
// and it carries no result of work already done.
