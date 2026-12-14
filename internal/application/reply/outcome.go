package reply

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func planProse(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return false
	}
	if reportsDoneWork(strings.TrimSpace(line)) || planHasPerfective(line) || planStatesVerdict(line) || planReportHeader.MatchString(line) {
		return false
	}
	// "查看日志：报错、卡住。" names what the log showed, not the parts of
	// the log the step will check.
	if stepListsFinding(line) {
		return false
	}
	// A goal ("确保 lint 干净", "保证构建通过") names the state a step is to
	// reach, not one already found.
	for _, goal := range planGoal {
		if strings.HasPrefix(line, goal) {
			return true
		}
	}
	if planTargetIn(line) {
		return true
	}
	// "拿到 token 后调用接口", "扫描到本地目录后比较差异" or "等拿到权限再
	// 部署" names what a step waits for: the 到 is a precondition, not
	// something found. "部署完成后接口返回 200" turns out to report what
	// followed, so it is no plan either.
	if plan, matched := planStatesPrecondition(line); matched {
		if !plan {
			return false
		}
		return !planStatesTotal(line) && !planStatesStatus(line)
	}
	// A plan lead-in ("先…", "最后…", "第一步：…", "Step 1: …") opens a step
	// unless the line is one of the forms that report what was found: a
	// report header, a stated total, a status that closes a clause, a
	// verdict or work already done. Its action may come after a count or a
	// result word, as in "先拉取最新的 5 条记录" or "最后给出结论。".
	for _, lead := range planLeadIn {
		if strings.HasPrefix(line, lead) {
			return !planStatesTotal(line) && !planStatesStatus(line)
		}
	}
	if command := planCommand.FindString(line); command != "" {
		object := strings.TrimSpace(line[len(command):])
		if strings.HasSuffix(command, "比较") && planComparisonDegree.MatchString(object) {
			return false
		}
		return !planCommandReport.MatchString(object) &&
			!planStatesTotal(line) && !planStatesStatus(line) &&
			planResultStart(line, false) == len(line)
	}
	// An action word names a step only before any result it might be
	// reporting ("接口看着正常" reports the state 正常). A line with a count
	// or date is a step only when it opens with the action, as in "重点关注
	// 最近 3 次提交" or "读一下 v2 的配置"; "项目里有 4 个 LOOP，都在运
	// 行。" reports what was found.
	if planCJKNumber.MatchString(line) || planDigitsOrDate.MatchString(line) {
		// A count can limit the requested list rather than report a result.
		if loc := planListRange.FindStringIndex(line); loc != nil {
			object := line[loc[1]:]
			return !planStatement.MatchString(object) && !planStatesStatus(object) &&
				planResultStart(object, false) == len(object)
		}
		return planOpensWithAction(line) && planNamesAction(line[:planResultStart(line, true)])
	}
	return planNamesAction(line[:planResultStart(line, false)])
}

// planBareStep reports whether a line after a plan opening that
// names no known action or lead-in still continues the plan. Steps take
// open-ended verbs ("重启服务", "部署到测试环境", "统计各成员的提交数"), so
// instead of listing them all, such a line is a step unless it states
// something: work already done, a verdict, a total or status, a result word,
// or a statement such as "配置没改过", "负责人是 bob" or "这个连接比较慢".
// List items and "然后…" steps are judged by planStep alone.
func planBareStep(line string) bool {
	line = strings.TrimSpace(line)
	first, _ := utf8.DecodeRuneInString(line)
	if !unicode.Is(unicode.Han, first) || utf8.RuneCountInString(line) > planBareStepMax {
		return planBareStepEN(line)
	}
	if _, ok := cutAssistantListMarker(line); ok {
		return false
	}
	if reportsDoneWork(line) || planHasPerfective(line) || planStatesVerdict(line) ||
		planReportHeader.MatchString(line) || planStatesTotal(line) || planStatesStatus(line) {
		return false
	}
	if stepListsFinding(line) {
		return false
	}
	// planProse already accepts a precondition that plans a step;
	// the rest report what followed it.
	if _, matched := planStatesPrecondition(line); matched {
		return false
	}
	// Digits, dates and versions report what was found ("拉取最新代码耗时 5
	// 秒"); a step that names one is accepted by planProse when it
	// opens with a known action or scope ("在 v2 分支上跑测试"). A count in
	// words after the verb ("合并两个分支", "回滚最近一次提交") names the
	// object; one that opens the line ("两个服务都在线") is its subject.
	if planResultStart(line, false) < len(line) || planDigitsOrDate.MatchString(line) {
		return false
	}
	if loc := planCJKNumber.FindStringIndex(line); loc != nil && loc[0] == 0 {
		return false
	}
	line = planStatementNoise.Replace(line)
	line = planAttributive.ReplaceAllString(line, "$1")
	return !planStatement.MatchString(line)
}

// planBareStepMax bounds a bare step: a longer line without a known
// action is more likely an explanation than a step.
const planBareStepMax = 40

// planStatement marks a line that states how things are rather than
// a step to take: a subject such as 这个/当前 opening it, a copula, an
// existence or negation, a location (配置文件在…), a degree adverb before a
// quality, a judgement (应该/可能/看起来/建议), a finding, a need or
// possibility (需要/可以/即可), who owns it (由 bob 负责), an ongoing state
// (运行中/还在排队), an outcome to expect (重启就能恢复, 会自动重启), or a
// comparison or state word. 问题 and 最新 alone are what a step acts on
// ("排查问题根因", "拉取最新代码").
var planStatement = regexp.MustCompile(`^(?:这|那|该|它|其|当前|目前|现在|大部分|大多数|每|总体|整体|全部|都)|是|有|没|不是|不在|不会|不用|不需要|已|正在|\p{Han}在|很|非常|挺|太|比较(?:快|慢|好|差|高|低|多|少|简单|复杂|稳定|清晰|方便)|应该|可能|看起来|看着|似乎|估计|大概|建议|推荐|因为|所以|^说明|说明了|出在|落后|领先|在线|离线|才能|一样|相同|发现|得到|耗时|用时|找到|^问题|需要|只需|无需|不必|即可|可以|只能|能够|导致|仍|还在|暂|为空|就能|就可以|就行|就好|就会|会自动|会恢复|会生效|记得|别忘|位于|开着|关着|不够|^由|^归[^档类纳并还零]|负责[。.!！]?$|中[。.!！]?$`)

// planAttributive matches 有/没有 inside a modifier after a word,
// as in "合并有冲突的分支" or "补齐没有测试的模块": it describes the
// object and states nothing. "接口有问题。" has no 的 modifier and stays a
// statement; "项目里有冲突的文件。" is read as a step and continued, which
// is what main did for every line after a plan opening.
var planAttributive = regexp.MustCompile(`(\p{Han})(?:没有|有)[^，,。；;！!：:的\s]{1,8}的`)

// planStatementNoise holds words that contain a statement mark
// without stating anything: "所有", an embedded yes/no question ("是否",
// "有没有", "改了没有") or a filter ("已合并的 PR").
var planStatementNoise = strings.NewReplacer("所有", "", "是否", "", "是不是", "", "还是", "", "有没有", "", "有无", "", "了没有", "", "了没", "", "已合并", "", "已关闭", "")

// planBareStepVerbEN opens an English imperative step: "Open the
// config file." plans, "It reads the config on start." describes the code.
var planBareStepVerbEN = regexp.MustCompile(`^(?:Open|Compare|Pull|Fetch|Build|Compile|List|Update|Restart|Deploy|Install|Inspect|Search|Find|Verify|Confirm|Look|Rerun|Re-run|Diff|Sync|Merge|Rebase|Grep)\b`)

func planBareStepEN(line string) bool {
	if !planBareStepVerbEN.MatchString(line) || utf8.RuneCountInString(line) > planBareStepMax*2 {
		return false
	}
	return !planDigitsOrDate.MatchString(line) && !planStatementEN.MatchString(line)
}

var planStatementEN = regexp.MustCompile(`(?i)\b(?:is|are|was|were|found|returned|passed|failed)\b`)

// planGoal opens a line that names the state the work is to reach.
var planGoal = []string{"确保", "保证", "务必", "Make sure", "make sure", "Ensure", "ensure"}

// planTotal states how many there are: "共 3 个提交", "范围只有
// internal/httpapi 一个包", "仓库有两个分支".
var planTotal = regexp.MustCompile(`(?:共|只有|仅有|有)[^，,。；;]*?(?:\d+|[一二两三四五六七八九十]+)\s*[个条位项次处份家包件种组台]`)

// planStatus is a state that closes a clause, as in "最近一次成功。"
// or "接口看着正常".
var planStatus = regexp.MustCompile(`(?:成功|正常|失败|异常|报错|超时)(?:了)?(?:[，,。；;！!]|$)`)

// planStatesTotal reports whether line states a total. "看看有没有
// 3 个以上的失败" still checks for one.
func planStatesTotal(line string) bool {
	return planTotal.MatchString(strings.ReplaceAll(line, "有没有", "")) && !planCheckIntentIn(line)
}

// planStatesStatus reports whether line states a status rather than
// one still to be checked ("先确认服务是否正常") or the object of a step
// ("先修复报错", "最后排查异常").
func planStatesStatus(line string) bool {
	if planCheckIntentIn(line) {
		return false
	}
	for _, loc := range planStatus.FindAllStringIndex(line, -1) {
		if !planStatusIsObject(line[:loc[0]], line[loc[0]:loc[1]]) {
			return true
		}
	}
	return false
}

// planStatusNoun is a status that is also a noun a step can act on
// ("修复报错", "处理超时"). 成功/失败/正常 after a verb state its outcome
// ("部署失败", "运行成功"), so they are left out.
var planStatusNoun = []string{"报错", "异常", "超时"}

// planStatusVerb is an action that takes such a noun as its object.
var planStatusVerb = []string{"修复", "修", "排查", "定位", "复现", "分析", "处理", "解决", "查看", "检查", "调查", "跟进", "诊断", "避免", "规避", "消除", "捕获", "收集", "统计", "汇总", "记录", "忽略", "屏蔽", "查", "看", "找"}

// planStatusModifier may stand between the verb and its object, as
// in "定位这个报错" or "处理相关的超时".
var planStatusModifier = []string{"的", "这个", "这些", "那个", "那些", "该", "此", "相关", "所有", "全部", "最新", "最近", "新增"}

func planStatusIsObject(before, status string) bool {
	noun := false
	for _, word := range planStatusNoun {
		if strings.HasPrefix(status, word) {
			noun = true
			break
		}
	}
	if !noun {
		return false
	}
	before = strings.TrimSpace(before)
	for trimmed := true; trimmed; {
		trimmed = false
		for _, modifier := range planStatusModifier {
			if rest, ok := strings.CutSuffix(before, modifier); ok {
				before, trimmed = strings.TrimSpace(rest), true
			}
		}
	}
	for _, verb := range planStatusVerb {
		if strings.HasSuffix(before, verb) {
			return true
		}
	}
	return false
}

// planPrecondition matches a condition the next step waits for, as in
// "拿到 token 后调用接口", "扫描到本地目录后比较差异", "部署完成后验证接口是否
// 正常" or "等拿到权限再部署". It is any verb with the completive 到 or a
// completion (完成/结束/完毕) followed by a temporal 后/再/才.
var planPrecondition = regexp.MustCompile(`(?:\p{Han}到|完成|结束|完毕)[^，,。；;！!：:]*?(?:之后|以后|后|再|才)`)

// planEventStart is a past-tense event: "检查到一半后报错" reports
// what happened, it does not plan a step after the 报错.
var planEventStart = []string{"报错", "崩溃", "挂掉", "挂了", "中断", "退出", "卡住", "卡死"}

// planFinding follows a precondition in a report of what it turned
// up: "查到原因后发现是配置错误".
var planFinding = []string{"发现", "显示", "表明", "原因是", "结论", "确认是", "原来"}

// planCheckTarget is an interrogative tail: it asks about the state
// the step checks ("验证接口是否正常") instead of reporting it.
var planCheckTarget = []string{"是否", "有没有", "能否", "会不会"}

func planCheckTargetIn(line string) bool {
	for _, target := range planCheckTarget {
		if strings.Contains(line, target) {
			return true
		}
	}
	return false
}

// planStatesPrecondition reports whether line plans a step after a
// precondition it waits for. matched reports whether the line names such a
// precondition at all, so a caller can rule the line out instead of judging it
// by its action word. Words that start with 后 (后端, 后续…) do not close one.
func planStatesPrecondition(line string) (plan, matched bool) {
	masked := line
	for _, word := range []string{"后端", "后台", "后续", "后面", "后者", "后缀", "后果", "后门", "后来", "再次"} {
		masked = strings.ReplaceAll(masked, word, strings.Repeat("·", utf8.RuneCountInString(word)))
	}
	loc := planPrecondition.FindStringIndex(masked)
	if loc == nil {
		return false, false
	}
	rest := masked[loc[1]:]
	// "部署完成后验证接口是否正常" still asks rather than reports; "查到对
	// 应提交后，确认是 abc123 引入的" reports what the check found.
	if planCheckTargetIn(rest) {
		return true, true
	}
	for _, event := range planEventStart {
		if strings.HasPrefix(strings.TrimSpace(rest), event) {
			return false, true
		}
	}
	for _, finding := range planFinding {
		if strings.Contains(rest, finding) {
			return false, true
		}
	}
	// "拿到 token 后接口返回 200" reports what followed.
	return planResultStart(rest, true) == len(rest), true
}

// planResultStart returns where the first result word of line
// starts, or len(line) if it has none. With counts set, a count or date
// ("3 次", "两个") also starts a result.
func planResultStart(line string, counts bool) int {
	limit := len(line)
	for _, mark := range planResultMark {
		for from := 0; from < limit; {
			i := strings.Index(line[from:], mark)
			if i < 0 {
				break
			}
			i += from
			if !planResultNounAt(line, i) {
				if i < limit {
					limit = i
				}
				break
			}
			from = i + len(mark)
		}
	}
	if loc := planFound.FindStringIndex(line); loc != nil && loc[0] < limit {
		limit = loc[0]
	}
	if counts {
		for _, re := range []*regexp.Regexp{planCJKNumber, planDigitsOrDate} {
			if loc := re.FindStringIndex(line); loc != nil && loc[0] < limit {
				limit = loc[0]
			}
		}
	}
	return limit
}

// planOpensWithAction reports whether line starts with an action,
// after an adverb such as 重点 or 逐项.
func planOpensWithAction(line string) bool {
	for _, adverb := range []string{"重点", "逐项", "逐个", "分别", "也", "还要", "需要"} {
		line = strings.TrimPrefix(line, adverb)
	}
	for _, verb := range planVerb {
		if strings.HasPrefix(line, verb) {
			return true
		}
	}
	return false
}

func planResultNounAt(line string, i int) bool {
	for _, noun := range planResultNoun {
		if strings.HasPrefix(line[i:], noun) {
			return true
		}
	}
	clause := line[:i]
	if loc := planClause.FindAllStringIndex(clause, -1); len(loc) > 0 {
		clause = clause[loc[len(loc)-1][1]:]
	}
	clause = strings.TrimSpace(clause)
	switch {
	case strings.HasPrefix(line[i:], "结果") || strings.HasPrefix(line[i:], "结论"):
		// "把结果整理成表格。" or "把结论写进文档。" acts on the result: 把
		// puts it before the verb as the object of the step.
		if strings.Contains(clause, "把") {
			return true
		}
		// "等待 CI 结果。", "查看构建结果。" or "输出最终结果。" waits for,
		// reads or writes the result that closes the line; it reports none.
		// "导出结果到 CSV。" or "把结果发给你。" names where the result goes.
		end := strings.TrimSpace(line[i+len("结果"):])
		return (end == "" || planClauseEnd.MatchString(end) || planResultDestination.MatchString(end)) &&
			planActOnResult.MatchString(clause)
	case strings.HasPrefix(line[i:], "显示"), strings.HasPrefix(line[i:], "返回"):
		// "显示所有成员。" or "返回结果。" opens with the imperative; "日志
		// 显示…" or "接口返回…" reports what something shows or returns.
		return i == 0
	case strings.HasPrefix(line[i:], "完成"):
		// "等构建完成。" or "等待 CI 完成。" waits for the completion.
		return planAwaitStart.MatchString(clause)
	}
	return false
}

// planClauseEnd is the punctuation that may close a clause.
var planClauseEnd = regexp.MustCompile(`^[。.!！]$`)

// planActOnResult opens a clause whose action takes the result that
// closes it as its object.
var planActOnResult = regexp.MustCompile(`^(?:(?:稍后|随后|接着|然后|再)\s*)*(?:等待?|等一下|查看|看看|看一下|拿|获取|收集|输出|给出|发出?|发送|展示|贴出|列出|对比|比较|整理|汇总|核对|分析|记录|写出|写入|汇报|报告|告诉你?|导出|保存|存下?|上传|下载|打印|回复|返回|提交|同步|推送|转发|附上|粘贴|复制|反馈|分享|公布|呈现)`)

// planResultDestination follows a result a step sends somewhere,
// as "到 CSV" in "导出结果到 CSV。"; "结果是…" or "结果为空" report it.
var planResultDestination = regexp.MustCompile(`^(?:到|至|给|进|入)`)

// planAwaitStart opens a clause that waits for something to happen
// ("等构建完成"); "等了很久才完成" reports the wait and carries 了.
var planAwaitStart = regexp.MustCompile(`^(?:等待?|等到|等一下)[^了]*$`)

// planNamesAction reports whether text names a step to take.
func planNamesAction(text string) bool {
	for _, verb := range planVerb {
		if strings.Contains(text, verb) {
			return true
		}
	}
	return planVerbEN.MatchString(text)
}

func cutAssistantListMarker(line string) (string, bool) {
	marker := listMarker.FindString(line)
	if marker == "" {
		return "", false
	}
	return strings.TrimSpace(line[len(marker):]), true
}

// doneWork matches a clause that opens with a short verb carrying the
// perfective 了, as in "查了本项目的代码仓库", "检查了配置", "看了一下". A
// sentence-final 了 further on ("看看为什么测试挂了") is not matched.
var doneWork = regexp.MustCompile(`^[^，,。.：:；;！!\s]{1,3}了`)

func reportsDoneWork(rest string) bool {
	rest = strings.TrimLeft(rest, "，,、 ")
	for _, prefix := range []string{"我先", "我会先", "让我先"} {
		rest = strings.TrimPrefix(rest, prefix)
	}
	done := doneWork.FindString(strings.ReplaceAll(rest, "了解", "理解"))
	if done == "" {
		return false
	}
	// "看看改了哪些文件" looks into what changed; "检查了配置" and "检查完了"
	// report a check.
	verb := strings.TrimSuffix(done, "了")
	for _, intent := range []string{"看看", "看下", "查看", "确认", "检查"} {
		if rest, ok := strings.CutPrefix(verb, intent); ok && rest != "" && !strings.ContainsAny(rest, "完好过到掉") {
			return false
		}
	}
	return true
}
