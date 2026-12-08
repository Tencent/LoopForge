package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

func clarifySessionBase() string {
	if override := strings.TrimSpace(os.Getenv("AGENTFLOW_CLARIFY_SESSION_DIR")); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".agentflow", "clarify-sessions")
}

func clarifyCLIHome(userID int64) string {
	return filepath.Join(clarifySessionBase(), strconv.FormatInt(userID, 10), "home")
}

// clarifyAgentCLIRoot is the session root (runAssistantCLI) of the
// responsible user's clarifications on CLIs other than CodeBuddy.
func clarifyAgentCLIRoot(userID int64) string {
	return filepath.Join(clarifySessionBase(), strconv.FormatInt(userID, 10), "agent-cli")
}

// canResumeClarifyAgentCLISession reports whether the clarification session
// has a native session of engine recorded under root for this user.
func canResumeClarifyAgentCLISession(root, engine, sessionID string, sessionUserID, userID int64) bool {
	if sessionUserID != 0 && sessionUserID != userID || strings.TrimSpace(sessionID) == "" {
		return false
	}
	native, _ := readAgentCLISession(root, engine, sessionID)
	return agentCLISessionValid(native)
}

// Older assessments have no owner metadata. Only resume those when the
// conversation actually exists inside the current responsible user's HOME.
func canResumeClarifySession(homeDir, sessionID string, sessionUserID, userID int64) bool {
	if sessionUserID != 0 && sessionUserID != userID {
		return false
	}
	if sessionID == "" || strings.ContainsAny(sessionID, `/\\*?[]`) || sessionID == "." || sessionID == ".." {
		return false
	}
	files, err := filepath.Glob(filepath.Join(homeDir, ".codebuddy", "projects", "*", sessionID+".jsonl"))
	if err != nil {
		return false
	}
	for _, file := range files {
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return true
		}
	}
	return false
}

// CodeBuddy can report a missing resume conversation but still exit with 0.
// Inspect error envelopes as well as the OS exit status so the caller can
// rebuild the conversation from stored history instead of retrying resume.
func clarifySessionOutputError(output string) error {
	for _, line := range strings.Split(output, "\n") {
		var event struct {
			Type    string `json:"type"`
			IsError bool   `json:"is_error"`
		}
		if json.Unmarshal([]byte(line), &event) != nil || (event.Type != "error" && !(event.Type == "result" && event.IsError)) {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "sessionnotfounderror") || strings.Contains(lower, "no conversation found with session id") {
			return fmt.Errorf("澄清会话不存在，无法续接")
		}
	}
	return nil
}

func clarifyWorkspaceDir(userID int64, key string) string {
	key = filepath.Base(strings.TrimSpace(key))
	if key == "" || key == "." || key == ".." {
		key = "draft"
	}
	return filepath.Join(clarifySessionBase(), strconv.FormatInt(userID, 10), "ws", key)
}

func ensureClarifySessionDirs(userID int64) error {
	return os.MkdirAll(filepath.Join(clarifyCLIHome(userID), "tmp"), 0o700)
}

func ensureClarifyWorkspace(userID int64, key string) (string, error) {
	dir := clarifyWorkspaceDir(userID, key)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func resetClarifyWorkspaceLinks(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(path)
		}
	}
}

// materializeClarifyRepo places a real directory tree at dest so CodeBuddy
// Read/Grep/Glob can see the files. Out-of-tree symlinks are invisible to those
// tools even when they point at a valid cache checkout.
//
// First turns (refresh=true) recopy from src. Later turns reuse an existing
// real directory. Leftover symlinks from older sessions are always replaced.
func materializeClarifyRepo(src, dest string, refresh bool) error {
	src = filepath.Clean(strings.TrimSpace(src))
	dest = filepath.Clean(strings.TrimSpace(dest))
	if src == "" || dest == "" {
		return fmt.Errorf("empty clarify repo path")
	}
	if src == dest {
		return fmt.Errorf("clarify repo source and destination are the same")
	}
	info, err := os.Lstat(dest)
	if err == nil {
		isLink := info.Mode()&os.ModeSymlink != 0
		if !isLink && info.IsDir() && !refresh {
			return nil
		}
		if err := os.RemoveAll(dest); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return cloneClarifyTree(src, dest)
}

func cloneClarifyTree(src, dest string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("clarify repo source is not a directory: %s", src)
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := dest
		if rel != "." {
			target = filepath.Join(dest, rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.Link(path, target); err == nil {
			return nil
		}
		return copyClarifyFile(path, target)
	})
}

func copyClarifyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o600
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

type clarifyCommandOpts struct {
	Bin, Model, Prompt, RunID, SessionID string
	Resume                               bool
	Native                               bool
	MCPConfig, Settings                  string
	SubmitOnly                           bool
}

func prepareClarifyCommand(bin, model, prompt, runID, sessionID string, resume bool) (runtime.CommandSpec, error) {
	return prepareClarifyCommandWith(clarifyCommandOpts{Bin: bin, Model: model, Prompt: prompt, RunID: runID, SessionID: sessionID, Resume: resume, Native: true})
}

func prepareClarifyCommandWith(opts clarifyCommandOpts) (runtime.CommandSpec, error) {
	args := []string{"-p", "--max-turns", "500", "--output-format", "stream-json", "--include-partial-messages"}
	if strings.TrimSpace(opts.MCPConfig) != "" {
		args = append(args, "--mcp-config", opts.MCPConfig, "--strict-mcp-config")
		if strings.TrimSpace(opts.Settings) != "" {
			args = append(args, "--settings", opts.Settings)
		}
	}
	inv := runtime.InvocationOptions{RunID: opts.RunID, NodeID: "clarify"}
	if opts.Resume && strings.TrimSpace(opts.SessionID) != "" {
		inv.ResumeSessionID = opts.SessionID
	} else if strings.TrimSpace(opts.SessionID) != "" {
		args = append(args, "--session-id", opts.SessionID)
	}
	ex := domain.ExecutorDefinition{Kind: "codebuddy", Binary: opts.Bin, Model: opts.Model, Args: args}
	command, err := runtime.PrepareProviderCommand(ex, opts.Prompt, "local", inv)
	if err != nil {
		return runtime.CommandSpec{}, err
	}
	command.Argv = applyNativeToolSafety(command.Argv, AgentToolClarify)
	if opts.SubmitOnly {
		command.Argv = appendDisallowedTools(command.Argv, "Read,Grep,Glob")
	}
	if strings.TrimSpace(opts.MCPConfig) != "" {
		command = command.WithMCPStartupWait(agentToolSessionMCPStartupWait)
	}
	return runtime.PromptOnStdin(command, opts.Prompt), nil
}

func appendDisallowedTools(argv []string, extra string) []string {
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return argv
	}
	for i, arg := range argv {
		if arg == "--disallowedTools" && i+1 < len(argv) {
			cur := strings.TrimSpace(argv[i+1])
			if cur == "" {
				argv[i+1] = extra
			} else {
				argv[i+1] = cur + "," + extra
			}
			return argv
		}
	}
	return append(argv, "--disallowedTools", extra)
}

func captureClarifySessionID(line string) string {
	var event map[string]any
	if json.Unmarshal([]byte(line), &event) != nil {
		return ""
	}
	sid, _ := event["session_id"].(string)
	return strings.TrimSpace(sid)
}

func clarifyMessageText(lang locale.Language, message string) string {
	message = strings.TrimSpace(message)
	switch message {
	case domain.ClarificationKickoff:
		return lang.Text(domain.ClarificationKickoff, "Review the work item's description and relevant code, then identify the key information still missing.")
	case "请基于已有澄清结论继续检查，还有哪些重要信息需要补充？":
		return lang.Text(message, "Review the existing clarification and identify any important information still missing.")
	}
	return message
}

// clarifyResumeTurnPrompt re-anchors every resumed round on the original
// work item: long sessions otherwise drift toward whatever the latest answer
// or the code just read happened to mention.
func clarifyResumeTurnPrompt(lang locale.Language, title, message string, assistantRounds int) string {
	msg := strings.TrimSpace(message)
	if msg == "" {
		msg = lang.Text("请基于会话里已有信息继续澄清。", "Continue clarifying with the information already in this conversation.")
	}
	var b strings.Builder
	b.WriteString(lang.Text("这是用户对本轮澄清的回复。结合会话中已读过的代码、原单、评论和对话继续，不要重复已问过的问题，不要再读已经成功读过的同一原单/评论/文档。",
		"This is the user's answer to the last clarification round. Continue from the code, source work item, comments, and conversation already reviewed. Do not repeat questions or refetch an item, comments, or document you already read. Write all progress updates, questions, options, and the summary in English."))
	if title = strings.TrimSpace(title); title != "" {
		fmt.Fprintf(&b, lang.Text("\n范围锚点：本次只澄清「%s」本身，遵守首轮约定的范围规则；用户回答若带出这条需求以外的新诉求，不要沿着追问，写进 summary 的「不在本次范围」并建议另建需求。",
			"\nScope: clarify only %q and follow the original scope rules. If the reply brings up a separate request, list it under Out of scope in the summary and suggest opening a separate work item."), title)
	}
	b.WriteString(clarifyRoundBudgetHint(lang, assistantRounds))
	b.WriteString(lang.Text("\n完成后调用 submit_clarification。\n用户：", "\nCall submit_clarification when done.\nUser: "))
	b.WriteString(msg)
	return b.String()
}

// clarifyRoundBudgetHint nudges the model to conclude once several rounds
// have passed; without a stop condition it keeps finding "new" questions,
// and the only new ones left are about neighbouring features.
func clarifyRoundBudgetHint(lang locale.Language, assistantRounds int) string {
	if assistantRounds < 3 {
		return ""
	}
	return fmt.Sprintf(lang.Text("\n已经澄清了 %d 轮：除非还有不回答就无法开工的缺口，本轮直接给出结论（ready=true），剩余不确定点按现有代码惯例做合理假设并写进 summary。",
		"\nThere have been %d clarification rounds. Unless a missing answer blocks implementation, set ready=true and record reasonable assumptions based on the existing code in summary."), assistantRounds)
}

func clarifyNativeRetryPrompt(lang locale.Language) string {
	return lang.Text("刚才未成功提交有效的澄清结果，本轮尚未结束。请根据工具校验错误修正并重新调用 submit_clarification。ready=false 必须提供具体 questions，不能只有 summary；选择题 options 至少包含两个不同选项，开放填写题设 freeText=true、options=[]。如果其实已经没有阻塞开工的缺口，就提交 ready=true 并给出 summary。",
		"The last submission was invalid and this round is still open. Correct the arguments using the tool validation feedback and call submit_clarification again. Write all questions, options, and summary text in English. With ready=false, supply specific questions. Choice questions require at least two distinct options. For open answers use freeText=true and options=[]. If nothing blocks implementation, submit ready=true with a summary.")
}

func isClarifyProtocolObject(v any) bool {
	m, ok := v.(map[string]any)
	if !ok || m == nil {
		return false
	}
	if _, ok := m["summary"]; ok {
		return true
	}
	if _, ok := m["questions"]; ok {
		return true
	}
	if _, ok := m["ready"]; ok {
		return true
	}
	if _, ok := m["mcpCalls"]; ok {
		return true
	}
	return false
}

func classifyClarifyProtocolError(err error) string {
	if err == nil {
		return "ok"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "未返回 JSON"):
		return "invalid_json"
	case strings.Contains(msg, "缺少 summary"):
		return "ready_missing_summary"
	case strings.Contains(msg, "既没有 questions"):
		return "empty_questions"
	case strings.Contains(msg, "问题文本为空"):
		return "empty_question_text"
	default:
		return "invalid_schema"
	}
}

func clarifySystemPrompt(lang locale.Language, intro, mcpStep, focus string) string {
	if lang == locale.English {
		return fmt.Sprintf(`%s
1. Use Read/Grep/Glob to examine the code in the current workspace and identify the existing behavior and where the change belongs.
%s
3. Focus on %s. Use the code, source work item, comments, and conversation to identify missing information that blocks implementation.
4. Call submit_clarification to finish the round.

Scope rules:
- The title and description under Work item define the scope. Clarify only the information needed to complete that work item.
- Read the code to identify where the requested change belongs and verify existing behavior. Leave neighboring features, unrelated defects, improvements, and future extensions out of your questions and options.
- Record relevant requests outside the scope under Out of scope in the summary and suggest a separate work item.
- Use reasonable assumptions based on existing conventions and record them in the summary. Set ready=true when nothing blocks implementation.

Questions and result:
- Ask concrete questions about things named in the work item, using the code where available. Ask only the one to three most important new questions per round.
- With ready=false, include questions. Supply at least two distinct, actionable, in-scope options for choice questions. For open answers use freeText=true, options=[], and multiSelect=false.
- With ready=true, organize summary into In scope, Out of scope, Acceptance criteria, and Assumptions.
- Correct invalid tool arguments and submit again. Use strings for TAPD id, workspace_id, and entry_id.
- Use English for every user-facing progress update, question, option, and summary, regardless of the language of the source material. Preserve identifiers and source quotations when needed.
`, intro, mcpStep, focus)
	}
	return fmt.Sprintf(`%s
1. 用 Read/Grep/Glob 读取当前工作目录代码，定位这条工作项要改的位置和现有实现
%s
3. 围绕%s，基于代码、原单/评论和对话历史判断还缺什么阻塞开工的信息
4. 完成后调用 submit_clarification。只有调用该工具才算结束本轮。

范围规则（最重要）：
- 「## 需求」里的标题和描述就是本次范围的边界。只澄清把这一条需求做完所必需的信息，不负责规划整个模块或项目
- 读代码是为了定位改动点、确认现有行为，不是为了寻找还能顺带做的事。代码里看到的相邻功能、历史问题、可优化点、未来扩展，都不要提问
- 不要提出会扩大范围的问题或选项（例如「是否同时支持 X」「要不要顺便改 Y」「其他页面要不要一起改」）。确实值得提醒的相邻事项，只在 summary 的「不在本次范围」里列一句
- 用户回答里带出这条需求以外的新诉求时，不要沿着追问，记入「不在本次范围」并建议另建需求
- 不要为了凑问题而提问：能按现有代码惯例合理假设的细节直接假设，写进 summary；没有阻塞开工的缺口就设 ready=true

问题要具体、基于代码：
- 不问"范围是什么"，而是问"需求说改 X，代码里 X 由 A 处理，是在 A 上改还是新增入口？"——问题必须落在需求原文已经提到的东西上
- 每轮只问 1-3 个最关键的新问题，放入 questions，不要只在 summary 中列出缺口
- ready=false 时必须有问题。选择题 options 至少提供两个不同、具体可操作的选项，选项都应在本需求范围内；需要用户填写路径、数量等内容时使用 freeText=true、options=[]、multiSelect=false，不编造选项
- ready=true 时 summary 按「本次范围 / 不在本次范围 / 验收标准 / 假设」分段给出结论
- 工具校验失败时修正参数并重新提交
- TAPD 的 id、workspace_id、entry_id 必须用字符串
- 思考用中文对用户说正在读代码或原单
`, intro, mcpStep, focus)
}

// clarifyReadRoot resolves the directory a clarification's file tools are
// confined to. Symlinks are resolved because the CLIs compare real paths
// (macOS /var is /private/var).
func clarifyReadRoot(workDir string) (string, error) {
	if strings.TrimSpace(workDir) == "" {
		return "", fmt.Errorf("澄清工作目录为空")
	}
	root, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return "", fmt.Errorf("澄清工作目录不可用：%w", err)
	}
	return filepath.Abs(root)
}

// clarifyReadGuard is a CodeBuddy PreToolUse hook that refuses any native
// tool call naming a path outside the read root (argv[1]): CodeBuddy has no
// path-scoped allow rule, and its Read/Grep/Glob otherwise read the whole
// server. Paths resolve through symlinks, so a link in the checkout cannot
// leave it; anything it cannot parse is refused.
// ponytail: it checks the path fields of CodeBuddy's file tools (file_path,
// path, notebook_path, Glob pattern, Grep glob); a new tool taking a path
// under another key would pass. The shell, write and web tools stay denied
// by nativeDisallowedTools.
const clarifyReadGuard = `import json,os,sys
def deny(reason):
    print(json.dumps({"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":reason}}))
    print(reason,file=sys.stderr)
    sys.exit(2)
try:
    root=os.path.realpath(sys.argv[1])
    event=json.load(sys.stdin)
    name=str(event.get("tool_name") or "")
    args=event.get("tool_input") or {}
    if name.startswith("mcp__"):
        sys.exit(0)
    cwd=str(event.get("cwd") or os.getcwd())
    def inside(path):
        path=os.path.realpath(os.path.join(cwd,os.path.expanduser(path)))
        return path==root or path.startswith(root.rstrip(os.sep)+os.sep)
    paths=[cwd]+[args[k] for k in ("file_path","path","notebook_path") if isinstance(args.get(k),str) and args[k]]
    for key in ("glob",) if name=="Grep" else ("pattern",) if name=="Glob" else ():
        pattern=args.get(key)
        if isinstance(pattern,str) and pattern:
            if ".." in pattern.replace("\\","/").split("/"):
                deny("澄清只能读取当前代码目录")
            static=pattern.split("*")[0].split("?")[0].split("[")[0].split("{")[0]
            if static.startswith(("/","~")):
                paths.append(static or "/")
    for path in paths:
        if not inside(path):
            deny("澄清只能读取当前代码目录，拒绝 "+str(path))
except SystemExit:
    raise
except Exception:
    deny("澄清读取检查失败，操作未执行")
`

// writeClarifyReadGuard adds clarifyReadGuard to a CodeBuddy clarification's
// settings so its file tools only read root.
func writeClarifyReadGuard(files agentToolFiles, root string) error {
	script := filepath.Join(files.Dir, "clarify-read-guard.py")
	if err := os.WriteFile(script, []byte(clarifyReadGuard), 0o600); err != nil {
		return err
	}
	settings := nativeToolSettings()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	// -I ignores PYTHON* variables and the user site directory. A missing
	// or crashed python3 is refused by onFailure.
	settings["hooks"] = map[string]any{"PreToolUse": []any{map[string]any{"matcher": ".*", "hooks": []any{map[string]any{
		"type": "command", "command": "python3 -I " + quote(script) + " " + quote(root), "timeout": 30, "onFailure": "block",
	}}}}}
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return os.WriteFile(files.Settings, data, 0o600)
}
