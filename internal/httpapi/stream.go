package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	stdsync "sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/managedcli"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

// streamHandlers 持有 SSE 流式端点与 clarify 会话状态（取消登记、
// 每仓库串行锁）。issues 领域经注入的指针发起 clarify。
type streamHandlers struct {
	*deps
	clarifyMu       stdsync.Mutex
	clarifyCancels  map[string]context.CancelFunc
	clarifyRepoMu   stdsync.Mutex
	clarifyRepoLock map[string]*stdsync.Mutex
	jobs            *clarifyHub
	clarifyRun      clarifyExecFunc
	// predecessor closes when the process this one took over from exits.
	predecessor <-chan struct{}
}

func (h *streamHandlers) streamRun(c *gin.Context) {
	runID := c.Param("id")
	w := c.Writer
	r := c.Request
	updates, cancel, err := h.engine.Subscribe(runID)
	if err != nil {
		c.JSON(404, map[string]string{"error": err.Error()})
		return
	}
	defer cancel()
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
	logsAfter, _ := strconv.ParseInt(c.Query("logsAfter"), 10, 64)
	for {
		select {
		case <-r.Context().Done():
			return
		case run, open := <-updates:
			if !open {
				return
			}
			delta := make([]domain.TelemetryEvent, 0)
			logDelta := make([]domain.LogRecord, 0)
			for _, event := range run.Telemetry {
				if event.Sequence > after {
					delta = append(delta, slimTelemetryEvent(event))
				}
			}
			after = run.TelemetrySequence
			for _, record := range run.Logs {
				if record.Sequence > logsAfter {
					logDelta = append(logDelta, slimLogRecord(record))
				}
			}
			logsAfter = run.LogSequence
			if len(delta) > 80 {
				delta = delta[len(delta)-80:]
			}
			if len(logDelta) > 80 {
				logDelta = logDelta[len(logDelta)-80:]
			}
			run = publicLiveRun(run)
			raw, _ := json.Marshal(map[string]any{"run": run, "telemetryDelta": delta, "logDelta": logDelta})
			_, _ = fmt.Fprintf(w, "id: %d\nevent: run\ndata: %s\n\n", run.Revision, raw)
			c.Writer.Flush()
		case <-ping.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			c.Writer.Flush()
		}
	}
}

type chatClarifyRequest struct {
	ProjectID    string `json:"projectId"`
	RepositoryID string `json:"repositoryId"`
	// RepositoryIDs lists every repository the requirement touches
	// (multi-repository aware); the legacy single repositoryId stays as
	// fallback and mirrors the first entry.
	RepositoryIDs      []string          `json:"repositoryIds,omitempty"`
	BaseBranch         string            `json:"baseBranch,omitempty"`
	RepositoryBranches map[string]string `json:"repositoryBranches,omitempty"`
	Title              string            `json:"title"`
	Description        string            `json:"description"`
	Message            string            `json:"message"`
	Model              string            `json:"model,omitempty"`
	SessionID          string            `json:"sessionId,omitempty"`
	JobID              string            `json:"jobId,omitempty"`
	// ActorUserID runs the analysis as this account (model, Git and MCP
	// access) instead of the requirement's responsible person. Set only by
	// the server, for chat clarification.
	ActorUserID int64 `json:"-"`
	language    locale.Language
	History     []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"history"`
}

func (h *streamHandlers) chatClarify(c *gin.Context) {
	var request chatClarifyRequest
	if !decode(c, &request) {
		return
	}
	if request.ProjectID == "" {
		c.JSON(400, map[string]string{"error": "projectId is required"})
		return
	}
	if _, ok := h.repo.Project(request.ProjectID); !ok {
		c.JSON(400, map[string]string{"error": "project not found"})
		return
	}
	seenRepos := map[string]bool{}
	var repoIDs []string
	for _, id := range append(append([]string(nil), request.RepositoryIDs...), request.RepositoryID) {
		id = strings.TrimSpace(id)
		if id == "" || seenRepos[id] {
			continue
		}
		seenRepos[id] = true
		repoIDs = append(repoIDs, id)
	}
	issue := domain.Issue{
		ProjectID:          request.ProjectID,
		RepositoryIDs:      repoIDs,
		BaseBranch:         request.BaseBranch,
		RepositoryBranches: request.RepositoryBranches,
		Title:              request.Title,
		Description:        request.Description,
	}
	if len(repoIDs) > 0 {
		// Keep the legacy primary alias while analyzing every selected repository.
		issue.RepositoryID = repoIDs[0]
	}
	if issue.BaseBranch != "" || issue.RepositoryBranches != nil {
		ids := issue.EffectiveRepositoryIDs()
		if len(ids) == 0 {
			if project, ok := h.repo.Project(issue.ProjectID); ok && project.DefaultRepositoryID != "" {
				ids = []string{project.DefaultRepositoryID}
			}
		}
		var repositories []domain.Repository
		for _, id := range ids {
			repository, ok := h.repo.Repository(id)
			if !ok || repository.ProjectID != issue.ProjectID {
				c.JSON(400, map[string]string{"error": "repository must belong to issue project"})
				return
			}
			repositories = append(repositories, repository)
		}
		if err := normalizeIssueRepositoryBranches(&issue, repositories); err != nil {
			c.JSON(400, map[string]string{"error": err.Error()})
			return
		}
	}
	if issue.Title == "" {
		issue.Title = request.Message
	}
	if issue.Description == "" {
		issue.Description = request.Message
	}
	hydrateClarifyIssueFromText(&issue, clarifyRequestTexts(request)...)
	h.runChatClarify(c, issue, request)
}

// statDir reports whether path exists and is a directory.
func statDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// resolveCodeBuddyBin locates the codebuddy executable. It first honors an
// explicit override (AGENTFLOW_CODEBUDDY_BIN), then the managed inventory.
// When CodeBuddy is not managed, it checks PATH and well-known install
// locations because the service PATH may omit the user's ~/.local/bin.
func resolveCodeBuddyBin() (string, error) {
	if override := strings.TrimSpace(os.Getenv("AGENTFLOW_CODEBUDDY_BIN")); override != "" {
		if fileExecutable(override) {
			return override, nil
		}
	}
	if root := strings.TrimSpace(os.Getenv("AGENTFLOW_MANAGED_CLI_ROOT")); root != "" {
		inventory, err := managedcli.ReadInventory(root)
		if err != nil {
			return "", fmt.Errorf("读取托管 CodeBuddy 清单失败: %w", err)
		}
		if binary, ok := inventory.BinaryFor("codebuddy"); ok {
			return binary, nil
		}
		providers, err := managedcli.EnabledProviders()
		if err != nil {
			return "", fmt.Errorf("读取托管 CLI 配置失败: %w", err)
		}
		if slices.Contains(providers, "codebuddy") {
			return "", fmt.Errorf("托管 CodeBuddy 尚未安装，请检查 worker 的 CLI 安装状态")
		}
	}
	if p, err := exec.LookPath("codebuddy"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	if strings.TrimSpace(home) == "" {
		home = "/root"
	}
	candidates := []string{filepath.Join(home, ".local", "bin", "codebuddy")}
	for _, dir := range assistantCLIGlobalDirs {
		candidates = append(candidates, filepath.Join(dir, "codebuddy"))
	}
	for _, c := range candidates {
		if fileExecutable(c) {
			return c, nil
		}
	}
	if path, ok := runtime.OnDemandCLIPath("codebuddy"); ok {
		return path, nil
	}
	return "", assistantCLIMissingError{engine: assistantEngineCodeBuddy, binary: "codebuddy"}
}

// fileExecutable reports whether path is a regular file with an executable bit.
func fileExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// clarifyRepoCacheRoot is the base directory holding per-repository checkouts
// used during requirement clarification.
func clarifyRepoCacheRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = "/root"
	}
	return filepath.Join(home, ".agentflow", "clarify-cache")
}

// sanitizeDirName turns an arbitrary repository name into a safe single-path
// segment (letters, digits, dot, dash, underscore), falling back to the id.
func sanitizeDirName(name, fallback string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return fallback
	}
	return out
}

// repoLock returns a per-repository mutex so concurrent clarifications of the
// same repository don't clone/fetch into the same directory simultaneously.
func (h *streamHandlers) repoLock(repoID string) *stdsync.Mutex {
	h.clarifyRepoMu.Lock()
	defer h.clarifyRepoMu.Unlock()
	if h.clarifyRepoLock == nil {
		h.clarifyRepoLock = map[string]*stdsync.Mutex{}
	}
	mu, ok := h.clarifyRepoLock[repoID]
	if !ok {
		mu = &stdsync.Mutex{}
		h.clarifyRepoLock[repoID] = mu
	}
	return mu
}

// prepareClarifyRepo ensures a local checkout of repo exists under the clarify
// cache directory (named after the repository) and, when refresh is true,
// pulls it to the tip of the base branch. It degrades gracefully: on failure
// it reuses an existing (stale) checkout if present, otherwise reports the
// reason so the caller can fall back to /tmp.
var gitCLIColor = regexp.MustCompile(`\x1b\[[0-9;]*m|\[[0-9]{1,3}(?:;[0-9]{1,3})*m`)

func stripGitCLINoise(s string) string {
	return strings.Join(strings.Fields(gitCLIColor.ReplaceAllString(s, "")), " ")
}

// Returns (dir, analyzed, reason).
func (h *streamHandlers) prepareClarifyRepo(ctx context.Context, repo domain.Repository, baseBranch string, responsibleUserID int64, refresh bool) (string, bool, string) {
	lang := locale.FromContext(ctx)
	dirName := sanitizeDirName(repo.Name, repo.ID)
	resolvedBranch := strings.TrimSpace(baseBranch)
	if resolvedBranch == "" {
		resolvedBranch = strings.TrimSpace(repo.DefaultBranch)
	}
	if resolvedBranch == "" {
		resolvedBranch = "master"
	}
	// Resolve the configured default before choosing a cache. Changing a
	// repository's main branch must not reuse its previous branch's checkout.
	cacheKey := repo.ID + "\x00" + resolvedBranch
	ssh := repo.Provider == domain.RepositoryProviderSSH
	if ssh {
		keys := h.repo.GitSSHKeysForRemotes(responsibleUserID, []string{repo.CloneURL})
		key := keys[repo.CloneURL]
		if key == "" {
			return "", false, gitwork.ErrSSHKeyRequired.Error()
		}
		ctx = gitwork.WithSSHKnownHostsLookup(ctx, h.repo.PlatformSSHKnownHosts)
		ctx = gitwork.WithSSHKeys(ctx, keys)
		// A private SSH checkout is never shared across users, changed
		// repository bindings, or a removed or replaced key.
		cacheKey += fmt.Sprintf("\x00%d\x00%s\x00%x", responsibleUserID, repo.CloneURL, sha256.Sum256([]byte(key)))
	}
	identity := sha256.Sum256([]byte(cacheKey))
	dirName += fmt.Sprintf("-%x", identity[:8])
	cacheDir := filepath.Join(clarifyRepoCacheRoot(), dirName)

	mu := h.repoLock(repo.ID)
	mu.Lock()
	defer mu.Unlock()

	hadCheckout := statDir(filepath.Join(cacheDir, ".git"))

	// Reuse an existing checkout without refreshing on later turns.
	if hadCheckout && !refresh && !ssh {
		return cacheDir, true, ""
	}

	credentials := engine.ResolveClarifyGitCredentials(h.repo, responsibleUserID)
	prepCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	if _, err := engine.PrepareClarifyWorkspaceAtBranch(prepCtx, cacheDir, repo, baseBranch, credentials); err != nil {
		if hadCheckout && baseBranch == "" && !ssh {
			// Degrade to the previous (possibly stale) checkout.
			return cacheDir, true, ""
		}
		detail := stripGitCLINoise(err.Error())
		if lang == locale.English && locale.ContainsHan(detail) {
			detail = englishErrorMessage(detail, 400)
		}
		return "", false, lang.Text("仓库代码拉取失败：", "Could not fetch repository code. ") + detail
	}
	return cacheDir, true, ""
}

// clarifyRepositorySource keeps local source analysis credential-free while
// Git checkouts are cloned before selecting a branch. Never switch the user's
// original checkout to the configured main branch.
func clarifyRepositorySource(repository domain.Repository, selectedBaseBranch string) (domain.Repository, bool) {
	if repository.Provider == domain.RepositoryProviderSSH {
		return repository, false
	}
	localPath := strings.TrimSpace(repository.LocalPath)
	if localPath != "" && statDir(localPath) {
		if _, err := os.Stat(filepath.Join(localPath, ".git")); err == nil {
			repository.CloneURL = localPath
			return repository, false
		}
		if strings.TrimSpace(repository.CloneURL) == "" && strings.TrimSpace(selectedBaseBranch) == "" {
			// A plain source directory has no branches; preserve the local
			// snapshot mode only when there is no configured Git source.
			return repository, true
		}
	}
	return repository, false
}

func (h *streamHandlers) runChatClarify(c *gin.Context, issue domain.Issue, request chatClarifyRequest) {
	// Refuse what no responsible user can fix (no kiro-cli here, a bad model
	// id) before a job starts; executeClarify checks personal keys first.
	if err := clarifyPlatformRefusal(request.Model); err != nil {
		c.JSON(400, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(issue.ID) != "" {
		h.handleIssueClarify(c, issue, request)
		return
	}
	h.handleComposerClarify(c, issue, request)
}

// isBugStyleWorkItem reports whether the work item is a bug (Gongfeng issue)
// rather than a requirement; the clarification focus differs.
func isBugStyleWorkItem(issue domain.Issue) bool {
	return strings.EqualFold(issue.Source, "gongfeng") || strings.EqualFold(issue.Kind, "issue")
}

func clarifyAssistantRounds(history []struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}) int {
	n := 0
	for _, item := range history {
		if strings.EqualFold(strings.TrimSpace(item.Role), "assistant") {
			n++
		}
	}
	return n
}

// clarifyUser is the account a clarification analysis runs as.
func (h *streamHandlers) clarifyUser(issue domain.Issue, request chatClarifyRequest) (domain.User, error) {
	if request.ActorUserID == 0 {
		return h.repo.ResponsibleUser(issue)
	}
	user, ok := h.repo.User(request.ActorUserID)
	if !ok || user.ID == 0 {
		return domain.User{}, errors.New("发起澄清的平台账号不可用")
	}
	return user, nil
}

func (h *streamHandlers) executeClarify(ctx context.Context, issue domain.Issue, request chatClarifyRequest, emit func(event string, payload any)) (any, string, map[string]any, error) {
	if emit == nil {
		emit = func(string, any) {}
	}
	lang := locale.FromContext(ctx)
	emitStatus := func(zh, en string) {
		emit("thought", map[string]string{"kind": "status", "text": lang.Text(zh, en)})
	}
	emitStatus("正在准备分析…", "Preparing analysis…")
	responsible, responsibleErr := h.clarifyUser(issue, request)
	if responsibleErr != nil {
		return nil, "", nil, responsibleErr
	}
	// Fail before the tool session and repository checkout, not in the CLI.
	modelID, err := clarifyModelFor(request.Model, responsible)
	if err != nil {
		return nil, "", nil, err
	}
	cli, model := assistantModelEngine(modelID)
	useCodeBuddy := cli == assistantEngineCodeBuddy
	// CodeBuddy and Kiro CLI read the checkout with their own read tools,
	// confined to it (CodeBuddy by a PreToolUse hook, Kiro CLI by fs_read
	// permissions) and resume their native session across answer rounds.
	// Other CLIs read it through the clarify_list_files/clarify_read_file MCP
	// tools and rebuild each round from the transcript.
	kiro := cli == runtime.AgentCLIKiro
	nativeRead := useCodeBuddy || kiro
	var bin, invocationRoot string
	if useCodeBuddy {
		bin, err = resolveCodeBuddyBin()
	} else if !kiro {
		invocationRoot, err = os.MkdirTemp("", "agentflow-clarify-")
	}
	if err != nil {
		return nil, "", nil, err
	}
	if invocationRoot != "" {
		defer os.RemoveAll(invocationRoot)
	}
	extras := clarifyRequestTexts(request)
	hydrateClarifyIssueFromText(&issue, extras...)
	workItemType := lang.Text("需求", "requirement")
	focus := lang.Text("这条需求具体要改什么、改到什么程度、怎样验收", "the exact change, its boundaries, and how to verify it")
	if isBugStyleWorkItem(issue) {
		workItemType = lang.Text("Issue", "issue")
		focus = lang.Text("实际现象、复现条件、期望行为和怎样验证已修复", "the actual behavior, reproduction conditions, expected behavior, and how to verify the fix")
	}
	modelCtx, cancelModel := context.WithCancel(ctx)
	defer cancelModel()
	if err := ensureClarifySessionDirs(responsible.ID); err != nil {
		return nil, "", nil, err
	}
	toolSession, toolFiles, err := h.openClarifyToolSession(modelCtx, responsible, issue, cancelModel)
	if err != nil {
		logAgentToolEvent("session-fallback", "mode=clarify", "err="+truncateRunes(err.Error(), 160))
		return nil, "", nil, err
	}
	defer toolSession.Close()
	defer toolFiles.Cleanup()
	intro := fmt.Sprintf(lang.Text("你是研发工作项分析师，正在澄清一张已有的%s。这是多轮澄清：结合「对话」里已经问过和回答过的内容继续，不要重复已问过的问题。",
		"You are analyzing an existing engineering %s. Continue from the questions and answers in the conversation and avoid repeating questions."), workItemType)
	mcpStep := lang.Text("2. 若下文列出了可用 MCP 工具：必须先用这些工具读取外部原单及其评论；正文或评论里的文档链接在对应工具可用时也要同步读取。不要声称看不到评论或文档。",
		"2. When MCP tools are listed below, read the source work item and its comments first. Follow document links in either when a suitable tool is available.")
	if strings.TrimSpace(issue.ID) == "" {
		intro = lang.Text("你是研发工作项分析师，正在澄清一条尚未建单的需求草稿。这是多轮澄清：结合「对话」里已经问过和回答过的内容继续，不要重复已问过的问题。",
			"You are clarifying an engineering requirement draft before it is filed. Continue from the questions and answers in the conversation and avoid repeating questions.")
		if issue.ExternalRef == nil {
			mcpStep = lang.Text("2. 若下文列出了可用 MCP 工具：描述或对话里出现外部需求、Issue 或文档链接时必须先调用对应工具读取，并同步读评论。没有链接不要为了找原单去 list。不要声称看不到评论或文档。",
				"2. Use any listed MCP tools to read linked requirements, issues, documents, and comments in the description or conversation. Skip the source lookup if there is no link.")
		}
	}
	systemPrompt := clarifySystemPrompt(lang, intro, mcpStep, focus)
	if !nativeRead {
		systemPrompt = strings.Replace(systemPrompt, lang.Text("用 Read/Grep/Glob 读取当前工作目录代码", "Use Read/Grep/Glob to examine the code in the current workspace"),
			lang.Text("用 clarify_list_files 和 clarify_read_file 阅读本轮可用的仓库代码", "Use clarify_list_files and clarify_read_file to examine the available repository code"), 1)
	}
	var prompt strings.Builder
	prompt.WriteString(systemPrompt)
	prompt.WriteString(lang.Text("\n\n## 需求\n标题：", "\n\n## Work item\nTitle: "))
	prompt.WriteString(issue.Title)
	prompt.WriteString(lang.Text("\n描述：", "\nDescription: "))
	prompt.WriteString(issue.Description)
	if len(request.History) > 0 {
		prompt.WriteString(lang.Text("\n\n## 对话（按时间）\n", "\n\n## Conversation (chronological)\n"))
		for _, h := range request.History {
			role := lang.Text("用户", "User")
			if strings.EqualFold(h.Role, "assistant") {
				role = lang.Text("分析师", "Analyst")
			}
			content := clarifyMessageText(lang, h.Content)
			if len(content) > 4000 {
				content = content[:4000] + "…"
			}
			prompt.WriteString(role)
			prompt.WriteString(lang.Text("：", ": "))
			prompt.WriteString(content)
			prompt.WriteString("\n")
		}
	} else if strings.TrimSpace(request.Message) != "" {
		prompt.WriteString(lang.Text("\n\n## 对话\n用户：", "\n\n## Conversation\nUser: "))
		prompt.WriteString(clarifyMessageText(lang, request.Message))
		prompt.WriteString("\n")
	}
	prompt.WriteString(clarifyRoundBudgetHint(lang, clarifyAssistantRounds(request.History)))
	prompt.WriteString(lang.Text("\n请基于以上对话继续澄清，只围绕「## 需求」本身，完成后调用 submit_clarification。",
		"\nContinue from the conversation. Focus on the work item above and call submit_clarification when done."))
	workDir := ""
	repoInfo := map[string]any{"analyzed": false, "reason": lang.Text("该 Issue 未绑定代码仓库", "No repository is linked to this work item.")}
	// Resolve the analysis repository list: repositoryIds (multi-repository
	// aware) with the legacy single repositoryId / project default fallback.
	repoIDs := issue.RepositoryIDs
	if len(repoIDs) == 0 && issue.RepositoryID != "" {
		repoIDs = []string{issue.RepositoryID}
	}
	if len(repoIDs) == 0 {
		if project, ok := h.repo.Project(issue.ProjectID); ok && strings.TrimSpace(project.DefaultRepositoryID) != "" {
			repoIDs = []string{project.DefaultRepositoryID}
		}
	}
	if len(repoIDs) > 0 {
		emitStatus("正在检出代码仓库…", "Checking out repositories…")
	}
	type repoAnalysis struct {
		id, name, dirName, dir, reason string
		analyzed                       bool
	}
	var analyses []repoAnalysis
	var codeBaselines []string
	for _, id := range repoIDs {
		repo, ok := h.repo.Repository(id)
		if !ok {
			analyses = append(analyses, repoAnalysis{id: id, reason: lang.Text("仓库不存在", "Repository not found.")})
			continue
		}
		baseBranch := issue.WorkBranchForRepository(id)
		repo, useLocalSnapshot := clarifyRepositorySource(repo, baseBranch)
		resolvedBranch := baseBranch
		if resolvedBranch == "" {
			resolvedBranch = strings.TrimSpace(repo.DefaultBranch)
		}
		if resolvedBranch != "" && !useLocalSnapshot {
			codeBaselines = append(codeBaselines, repo.Name+": "+resolvedBranch)
			fmt.Fprintf(&prompt, lang.Text("\n\n## 代码基准\n本次需求基于仓库 %s 的 %s 分支继续开发，请依据该分支代码分析。",
				"\n\n## Code baseline\nAnalyze repository %s at branch %s for this work item."), repo.Name, resolvedBranch)
		}
		switch {
		case useLocalSnapshot:
			analyses = append(analyses, repoAnalysis{id: repo.ID, name: repo.Name, dir: repo.LocalPath, analyzed: true})
		case strings.TrimSpace(repo.CloneURL) != "":
			emitStatus("正在检出 "+repo.Name+"…", "Checking out "+repo.Name+"…")
			dir, analyzed, reason := h.prepareClarifyRepo(ctx, repo, baseBranch, responsible.ID, len(request.History) == 0)
			analyses = append(analyses, repoAnalysis{id: repo.ID, name: repo.Name, dir: dir, analyzed: analyzed, reason: reason})
		case repo.LocalPath != "":
			analyses = append(analyses, repoAnalysis{id: repo.ID, name: repo.Name, reason: lang.Text("仓库本地副本不可访问", "The local repository checkout is inaccessible.")})
		default:
			analyses = append(analyses, repoAnalysis{id: repo.ID, name: repo.Name, reason: lang.Text("仓库未配置本地路径或克隆地址", "The repository has no local path or clone URL.")})
		}
	}
	var analyzedRepos []*repoAnalysis
	for i := range analyses {
		if analyses[i].analyzed && analyses[i].dir != "" {
			analyzedRepos = append(analyzedRepos, &analyses[i])
		}
	}
	if len(analyses) > 0 {
		first := analyses[0]
		if first.analyzed {
			repoInfo = map[string]any{"id": first.id, "name": first.name, "analyzed": true}
		} else {
			repoInfo = map[string]any{"id": first.id, "name": first.name, "analyzed": false, "reason": first.reason}
		}
	}
	homeDir := clarifyCLIHome(responsible.ID)
	sessionID := strings.TrimSpace(request.SessionID)
	if sessionID == "" {
		sessionID = strings.TrimSpace(issue.Clarification.SessionID)
	}
	// Other CLIs reconstruct each user turn from the supplied transcript.
	// Only retries within this request reuse their temporary native session.
	if !nativeRead {
		sessionID = ""
	}
	resume := sessionID != ""
	// Kiro CLI keeps its native sessions under its own root, apart from the
	// CodeBuddy HOME.
	cliRoot := clarifyAgentCLIRoot(responsible.ID)
	resumable := func() bool {
		if kiro {
			return canResumeClarifyAgentCLISession(cliRoot, cli, sessionID, issue.Clarification.SessionUserID, responsible.ID)
		}
		return canResumeClarifySession(homeDir, sessionID, issue.Clarification.SessionUserID, responsible.ID)
	}
	if resume && !resumable() {
		emitStatus("分析环境已变化，正在结合已有回答重新分析…", "The analysis environment changed. Restarting with the existing answers…")
		sessionID = ""
	}
	if sessionID == "" {
		sessionID = newAssistantSessionID()
		resume = false
	}
	wsKey := strings.TrimSpace(issue.ID)
	if wsKey == "" {
		wsKey = "draft-" + sessionID
	}
	if !nativeRead {
		paths := make(map[string]string, len(analyzedRepos))
		for _, analysis := range analyzedRepos {
			analysis.dirName = domain.NormalizeRepositoryDirName(domain.RepositoryContext{Name: analysis.name, RepositoryID: analysis.id})
			name := analysis.dirName
			for i := 2; paths[name] != ""; i++ {
				name = fmt.Sprintf("%s-%d", analysis.dirName, i)
			}
			paths[name] = analysis.dir
			analysis.dirName = name
		}
		toolSession.mu.Lock()
		toolSession.clarifyRepos = paths
		toolSession.mu.Unlock()
	} else if len(analyzedRepos) == 1 {
		workDir = analyzedRepos[0].dir
	} else if len(analyzedRepos) > 1 {
		// Multi-repository clarify: copy every analyzed repository into a
		// durable workspace as a real directory. CodeBuddy Read/Grep/Glob do
		// not follow out-of-tree symlinks, so linking the cache is not enough.
		// Resetting leftover links never deletes the caches.
		ws, err := ensureClarifyWorkspace(responsible.ID, wsKey)
		if err != nil {
			workDir = homeDir
		} else {
			resetClarifyWorkspaceLinks(ws)
			usedNames := map[string]bool{}
			refreshMirrors := len(request.History) == 0
			for i := range analyzedRepos {
				a := analyzedRepos[i]
				a.dirName = domain.NormalizeRepositoryDirName(domain.RepositoryContext{Name: a.name, RepositoryID: a.id})
				for n := 2; usedNames[a.dirName]; n++ {
					a.dirName = fmt.Sprintf("%s-%d", a.dirName, n)
				}
				usedNames[a.dirName] = true
				dest := filepath.Join(ws, a.dirName)
				if err := materializeClarifyRepo(a.dir, dest, refreshMirrors); err != nil {
					a.analyzed = false
					a.reason = lang.Text("仓库目录准备失败", "Could not prepare the repository directory.")
					a.dirName = ""
				}
			}
			workDir = ws
		}
	}
	// 拉不到代码时绝不能让 AI 落在 /tmp 里读到无关残留文件并"假装分析过代码"：
	// 1) 换成隔离的空工作目录，物理上杜绝读到垃圾；
	// 2) 在提示词里明确告知无代码可用，禁止声称已读代码，结论需注明未基于代码分析。
	if len(analyzedRepos) == 0 {
		if nativeRead {
			if dir, mkErr := ensureClarifyWorkspace(responsible.ID, wsKey+"-empty"); mkErr == nil {
				workDir = dir
			} else {
				workDir = homeDir
			}
		}
		reason, _ := repoInfo["reason"].(string)
		fmt.Fprintf(&prompt, lang.Text("\n\n## 重要限制\n本次未能读取代码仓库（原因：%s）。不要调用代码读取工具，也不要假设或声称已阅读任何代码；请仅基于需求描述与对话历史进行澄清，并在 summary 开头注明「未基于代码分析」。",
			"\n\n## Repository unavailable\nNo code was available for this round. Reason: %s Skip code-reading tools and clarify using the work item and conversation. Start summary with 'No code was analyzed.'"), reason)
	}
	// Multi-repository analysis: every selected repository is checked out as a
	// real sibling directory in the analysis workspace; the prompt lists each
	// directory plus the repos that could not be prepared.
	if len(analyzedRepos) > 1 {
		var b strings.Builder
		b.WriteString(lang.Text("\n\n## 多仓库分析\n以下仓库已检出供分析：", "\n\n## Repository analysis\nThese repositories are available for analysis:"))
		for _, a := range analyzedRepos {
			if a.dirName != "" {
				if nativeRead {
					fmt.Fprintf(&b, lang.Text("\n- %s: 目录 ./%s", "\n- %s: directory ./%s"), a.name, a.dirName)
				} else {
					fmt.Fprintf(&b, "\n- %s: repository=%s", a.name, a.dirName)
				}
			}
		}
		b.WriteString(lang.Text("\n只澄清本需求实际要改动的仓库；summary 分别说明涉及的每个仓库各自需要什么，不涉及的仓库不必展开。",
			"\nClarify only the repositories that need changes. In summary, describe the changes needed in each affected repository."))
		for _, a := range analyses {
			if a.analyzed && a.dirName != "" {
				continue
			}
			name := a.name
			if name == "" {
				name = a.id
			}
			fmt.Fprintf(&b, lang.Text("\n- %s 未能检出（原因：%s），请勿声称已分析该仓库代码",
				"\n- %s could not be checked out. Reason: %s State that its code was unavailable."), name, a.reason)
		}
		prompt.WriteString(b.String())
	} else if len(analyzedRepos) == 1 && len(analyses) > 1 {
		a := analyzedRepos[0]
		fmt.Fprintf(&prompt, lang.Text("\n\n## 多仓库范围\n本次需求还涉及其他仓库，但仅 %s 成功检出（当前工作目录），其余未能分析，请勿声称已阅读其代码。summary 需说明本需求涉及的其他仓库各自需要什么。",
			"\n\n## Multi-repository scope\nOnly %s could be checked out. Summarize the changes needed in the other affected repositories and state that their code was unavailable."), a.name)
	}
	if !nativeRead && len(analyzedRepos) > 0 {
		prompt.WriteString(lang.Text("\n用 clarify_list_files 获取可分析的仓库名及文件，再用 clarify_read_file 阅读相关代码。",
			"\nUse clarify_list_files to find available repositories and files, then use clarify_read_file to review relevant code."))
	}
	if mcpHint := h.clarifyMCPInstructions(lang, issue, responsible, len(request.History) > 0); mcpHint != "" {
		prompt.WriteString(mcpHint)
	}
	userMsg := prompt.String()
	clarifyID := fmt.Sprintf("clarify-%d", time.Now().UnixNano())
	var credentials runtime.RunCredentials
	if useCodeBuddy {
		credentials = runtime.RunCredentials{
			CodeBuddy:          runtime.CodeBuddyUserCredential(responsible),
			GitHTTPCredentials: h.repo.GitHTTPCredentialSecrets(ctx, responsible.ID),
		}
	}
	turnPrompt := userMsg
	if resume {
		turnPrompt = clarifyResumeTurnPrompt(lang, issue.Title, clarifyMessageText(lang, request.Message), clarifyAssistantRounds(request.History))
		if len(codeBaselines) > 0 {
			turnPrompt += fmt.Sprintf(lang.Text("\n\n本次各仓库代码基准为 %s。请重新确认当前工作目录的代码，不要沿用其他分支的代码结论。",
				"\n\nRepository baselines: %s. Verify the code in the current workspace against these branches."), strings.Join(codeBaselines, lang.Text("；", "; ")))
		}
		if len(analyzedRepos) == 0 {
			reason, _ := repoInfo["reason"].(string)
			turnPrompt += fmt.Sprintf(lang.Text("\n\n本轮未能读取代码仓库（原因：%s）。不要使用 Read/Grep/Glob 或声称已分析当前代码；请仅基于需求与已有回答继续，并在 summary 开头注明「未基于代码分析」。",
				"\n\nNo code was available this round. Reason: %s Continue from the work item and prior answers. Start summary with 'No code was analyzed.'"), reason)
		}
	}
	sessionContext := userMsg
	h.rememberClarifySession(issue.ID, sessionID, responsible.ID)
	if repoInfo == nil {
		repoInfo = map[string]any{}
	}
	repoInfo["sessionId"] = sessionID
	emit("open", map[string]any{"repository": repoInfo, "model": modelID, "sessionId": sessionID})
	emitStatus("正在分析需求…", "Analyzing the work item…")
	emitModelThought := func(event string, payload any) {
		if lang == locale.English {
			if thought, ok := payload.(map[string]string); ok && thought["kind"] == "thinking" && locale.ContainsHan(thought["text"]) {
				return
			}
		}
		emit(event, payload)
	}
	turnOpts := clarifyTurnOpts{Native: true, MCPConfig: toolFiles.MCPConfig, Settings: toolFiles.Settings}
	if nativeRead {
		// File reads stay inside the analysis directory: the requirement text
		// comes from anyone who can file an issue, and the rest of this
		// server's disk (process environment, configuration) holds secrets.
		readRoot, err := clarifyReadRoot(workDir)
		if err != nil {
			return nil, "", repoInfo, err
		}
		if useCodeBuddy {
			if err := writeClarifyReadGuard(toolFiles, readRoot); err != nil {
				return nil, "", repoInfo, err
			}
		}
		turnOpts.ReadRoot = readRoot
	}
	runTurn := func(prompt string, resume bool) (string, string, error) {
		if useCodeBuddy {
			_, raw, captured, err := h.runClarifyTurn(modelCtx, workDir, bin, model, prompt, clarifyID, sessionID, homeDir, resume, credentials, emitModelThought, turnOpts)
			return raw, captured, err
		}
		if kiro {
			return runClarifyAgentCLITurn(modelCtx, workDir, modelID, prompt, sessionID, cliRoot, resume, responsible, emit, turnOpts)
		}
		return runAssistantCLI(modelCtx, assistantCLIRequest{
			Prompt: prompt, SystemPrompt: systemPrompt, Model: modelID, UserID: responsible.ID,
			SessionRoot: invocationRoot, SessionID: sessionID, Resume: resume, Native: true, MCPConfig: toolFiles.MCPConfig,
		}, responsible, func(event assistantStreamEvent) {
			if event.Kind == "tool" && event.Tool != "" {
				emit("thought", map[string]string{"kind": "tool", "tool": event.Tool, "text": lang.Text("正在调用 ", "Calling ") + event.Tool})
			} else if event.Kind == "thinking" && event.Text != "" {
				emitModelThought("thought", map[string]string{"kind": "thinking", "text": redactAssistantSecrets(event.Text, responsible)})
			}
		})
	}
	jsonRetries := 0
	var recoveredParsed any
	var recoveredRaw string
	for {
		turnRaw, captured, err := runTurn(turnPrompt, resume)
		if captured != "" {
			sessionID = captured
			repoInfo["sessionId"] = sessionID
			h.rememberClarifySession(issue.ID, sessionID, responsible.ID)
		}
		// A submitted clarification cancels modelCtx and with it the CLI:
		// that error is no failed resume, and starting over would record a
		// fresh, empty session for the next round.
		if err != nil && resume && modelCtx.Err() == nil {
			// Never reuse the missing/incompatible session ID when starting over.
			sessionID = newAssistantSessionID()
			fallbackPrompt := sessionContext
			if turnPrompt != userMsg && !strings.Contains(sessionContext, turnPrompt) {
				fallbackPrompt = sessionContext + "\n" + turnPrompt
			}
			turnRaw, captured, err = runTurn(fallbackPrompt, false)
			resume = false
			if captured != "" {
				sessionID = captured
				repoInfo["sessionId"] = sessionID
				h.rememberClarifySession(issue.ID, sessionID, responsible.ID)
			}
		}
		if parsed, raw, ok := takeNativeClarification(toolSession, turnRaw); ok {
			return parsed, raw, repoInfo, nil
		}
		if cand, candRaw, ok := recoverNativeClarification(turnRaw); ok && recoveredParsed == nil {
			recoveredParsed, recoveredRaw = cand, candRaw
		}
		if nativeShouldRetryTerminal(modelCtx, err) && jsonRetries < nativeTerminalMaxRetries {
			jsonRetries++
			if toolSession != nil {
				toolSession.SetTerminalOnly()
			}
			turnOpts.SubmitOnly = true
			emitStatus("正在提交澄清结论…", "Submitting clarification…")
			turnPrompt = clarifyNativeRetryPrompt(lang)
			resume = true
			continue
		}
		if recoveredParsed != nil {
			emitStatus("已生成本轮结论…", "Clarification result is ready…")
			return recoveredParsed, recoveredRaw, repoInfo, nil
		}
		if err != nil {
			return nil, "", repoInfo, err
		}
		logAgentProtocolFailure(AgentToolClarify, modelID, "missing_terminal", fmt.Errorf("submit_clarification not called"))
		return nil, "", repoInfo, errors.New(lang.Text("本轮未生成可回答的澄清问题，请重新分析或补充说明后再试",
			"The model returned no usable clarification questions. Try again or add more detail to the work item."))
	}
}

func (h *streamHandlers) rememberClarifySession(issueID, sessionID string, userID int64) {
	if h == nil || h.repo == nil {
		return
	}
	issueID = strings.TrimSpace(issueID)
	sessionID = strings.TrimSpace(sessionID)
	if issueID == "" || sessionID == "" {
		return
	}
	_, _ = h.repo.PatchIssue(issueID, func(issue *domain.Issue) error {
		issue.Clarification.SessionID = sessionID
		issue.Clarification.SessionUserID = userID
		return nil
	})
}

func (h *streamHandlers) runClarifyTurn(ctx context.Context, workDir, cbPath, model, prompt, runID, sessionID, homeDir string, resume bool, credentials runtime.RunCredentials, emit func(event string, payload any), opts clarifyTurnOpts) (any, string, string, error) {
	command, err := prepareClarifyCommandWith(clarifyCommandOpts{
		Bin: cbPath, Model: model, Prompt: prompt, RunID: runID, SessionID: sessionID, Resume: resume,
		Native: opts.Native, MCPConfig: opts.MCPConfig, Settings: opts.Settings, SubmitOnly: opts.SubmitOnly,
	})
	if err != nil {
		return nil, "", sessionID, err
	}
	if strings.TrimSpace(homeDir) != "" {
		command = command.WithPrivateHomeDir(homeDir)
	}
	captured := sessionID
	sink := func(ev domain.TelemetryEvent) {
		if ev.Name != "process.stdout" {
			return
		}
		line := strings.TrimSpace(ev.Message)
		if line == "" || line[0] != '{' {
			return
		}
		if sid := captureClarifySessionID(line); sid != "" {
			captured = sid
		}
		for _, ui := range clarifyStreamEvents(line) {
			emit("thought", ui)
		}
	}
	output, err := runtime.ExecuteLocalCommand(ctx, workDir, command, credentials, sink)
	if err != nil {
		return nil, "", captured, err
	}
	if err := clarifySessionOutputError(output); err != nil {
		return nil, output, captured, err
	}
	return nil, strings.TrimSpace(output), captured, nil
}

// runClarifyAgentCLITurn runs a clarification turn on a CLI other than
// CodeBuddy through the assistant CLI path, in the checkout and on this
// server. It needs MCP (the platform session server, which proxies the
// read-only HTTP MCPs and takes submit_clarification) and the CLI's
// read-only file tools, confined to opts.ReadRoot; Kiro CLI trusts nothing
// else. It returns
// the final text and the platform session ID.
func runClarifyAgentCLITurn(ctx context.Context, workDir, model, prompt, sessionID, root string, resume bool, user domain.User, emit func(event string, payload any), opts clarifyTurnOpts) (string, string, error) {
	output, session, err := runAssistantCLI(ctx, assistantCLIRequest{
		Prompt: prompt, Model: model, SessionID: sessionID, Resume: resume, SessionRoot: root, WorkDir: workDir, UserID: user.ID,
		Native: true, MCPOnly: true, ReadRoots: []string{opts.ReadRoot}, MCPConfig: opts.MCPConfig,
	}, user, func(ev assistantStreamEvent) {
		switch {
		case ev.Kind == "tool":
			emit("thought", map[string]string{"kind": "tool", "tool": ev.Tool, "detail": ev.Detail})
		case (ev.Kind == "thinking" || ev.Kind == "answer") && ev.Full:
			if text := strings.TrimSpace(ev.Text); text != "" && !clarifyThoughtShouldHide(text) {
				emit("thought", map[string]string{"kind": "thinking", "text": text})
			}
		}
	})
	if session == "" {
		session = sessionID
	}
	return strings.TrimSpace(output), session, err
}

func takeNativeClarification(session *AgentToolSession, turnRaw string) (any, string, bool) {
	if session == nil {
		return nil, turnRaw, false
	}
	term, ok := session.takeFinal()
	if !ok || term.Clarification == nil || term.Clarification.raw == nil {
		return nil, turnRaw, false
	}
	return term.Clarification.raw, turnRaw, true
}

func recoverNativeClarification(raw string) (any, string, bool) {
	parsed, extracted := extractClarifyResultJSON(strings.TrimSpace(raw))
	model := parseClarifyModel(parsed, extracted)
	if err := model.userFacingOK(); err != nil || model.raw == nil {
		return nil, raw, false
	}
	return model.raw, extracted, true
}

type clarifyTurnOpts struct {
	Native              bool
	MCPConfig, Settings string
	SubmitOnly          bool
	// ReadRoot is the only directory the CLI's file tools may read: the
	// checkout, or an empty directory when none was prepared.
	ReadRoot string
}

// clarifyStreamEvents decodes a single stream-json line into zero or more
// UI-friendly thought events. It surfaces the agent's natural-language
// "thinking" and its tool invocations (Read / Grep / Glob) so the user can see
// what the analyst is doing. Anything else (raw tool results, final result,
// system bookkeeping) is ignored here.
func clarifyStreamEvents(line string) []map[string]string {
	var evt struct {
		Type    string `json:"type"`
		Message struct {
			Content []struct {
				Type     string          `json:"type"`
				Thinking string          `json:"thinking"`
				Text     string          `json:"text"`
				Name     string          `json:"name"`
				Input    json.RawMessage `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(line), &evt) != nil {
		return nil
	}
	if evt.Type != "assistant" {
		return nil
	}
	var out []map[string]string
	for _, c := range evt.Message.Content {
		switch c.Type {
		case "thinking":
			if t := strings.TrimSpace(c.Thinking); t != "" && !clarifyThoughtShouldHide(t) {
				out = append(out, map[string]string{"kind": "thinking", "text": t})
			}
		case "text":
			if t := strings.TrimSpace(c.Text); t != "" && !clarifyThoughtShouldHide(t) {
				out = append(out, map[string]string{"kind": "thinking", "text": t})
			}
		case "tool_use":
			out = append(out, map[string]string{"kind": "tool", "tool": c.Name, "detail": clarifyToolDetail(c.Name, c.Input)})
		}
	}
	return out
}

func clarifyThoughtShouldHide(s string) bool {
	s = stripJSONFence(s)
	if s == "" {
		return false
	}
	if s[0] == '{' || s[0] == '[' {
		return true
	}
	if strings.Contains(s, `"questions"`) && (strings.Contains(s, `"summary"`) || strings.Contains(s, `"mcpCalls"`)) {
		return true
	}
	start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return false
	}
	var m map[string]any
	if json.Unmarshal([]byte(s[start:end+1]), &m) != nil {
		return false
	}
	_, hasSummary := m["summary"]
	_, hasQuestions := m["questions"]
	_, hasCalls := m["mcpCalls"]
	_, hasTitle := m["suggestedTitle"]
	return hasCalls || hasTitle || (hasSummary && hasQuestions)
}

func extractClarifyProtocolObject(s string) map[string]any {
	s = stripJSONFence(s)
	start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(s[start:end+1]), &m) != nil || m == nil {
		return nil
	}
	_, hasSummary := m["summary"]
	_, hasQuestions := m["questions"]
	_, hasCalls := m["mcpCalls"]
	if hasCalls || (hasSummary && hasQuestions) {
		return m
	}
	return nil
}

// clarifyToolDetail renders a short, human-readable description of a tool call
// (e.g. which file is read, which pattern is searched) for display.
func clarifyToolDetail(name string, input json.RawMessage) string {
	var m map[string]any
	if len(input) == 0 || json.Unmarshal(input, &m) != nil {
		return ""
	}
	str := func(k string) string {
		if v, ok := m[k].(string); ok {
			return strings.TrimSpace(v)
		}
		return ""
	}
	if p := str("file_path"); p != "" {
		return filepath.Base(p)
	}
	if p := str("pattern"); p != "" {
		if path := str("path"); path != "" {
			return p + " @ " + filepath.Base(path)
		}
		return p
	}
	if q := str("query"); q != "" {
		return q
	}
	if strings.HasPrefix(name, mainBotBrowserPrefix) {
		for _, key := range []string{"url", "action", "key"} {
			if v := str(key); v != "" {
				return v
			}
		}
		if ref := str("ref"); ref != "" {
			if text := str("text"); text != "" {
				return ref + " ← " + truncateRunes(text, 40)
			}
			return ref
		}
	}
	return ""
}

func (h *streamHandlers) chatClarifyCancel(c *gin.Context) {
	var body struct {
		JobID string `json:"jobId"`
	}
	_ = decodeOptional(c, &body)
	jobID := strings.TrimSpace(body.JobID)
	if jobID == "" {
		jobID = strings.TrimSpace(c.Query("jobId"))
	}
	if jobID != "" {
		cancelled := h.cancelClarifyJob(composerJobKey(jobID))
		c.JSON(200, map[string]bool{"cancelled": cancelled})
		return
	}
	if authRequired() && !h.isPlatformAdmin(c.Request) {
		c.JSON(200, map[string]bool{"cancelled": false})
		return
	}
	h.clarifyMu.Lock()
	for id, cancel := range h.clarifyCancels {
		cancel()
		delete(h.clarifyCancels, id)
	}
	h.clarifyMu.Unlock()
	if h.jobs != nil {
		h.jobs.mu.Lock()
		ids := make([]string, 0)
		for id := range h.jobs.jobs {
			if strings.HasPrefix(id, composerJobPrefix) {
				ids = append(ids, id)
			}
		}
		h.jobs.mu.Unlock()
		for _, id := range ids {
			h.cancelClarifyJob(id)
		}
	}
	c.JSON(200, map[string]bool{"cancelled": true})
}

// stripJSONFence trims surrounding whitespace and a Markdown code fence
// (```json or ```) that agents often wrap around JSON replies.
func stripJSONFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// parseStreamJSONObject decodes the outermost {...} span of s (after removing
// any code fence) and unwraps a stream-json envelope when present.
func parseStreamJSONObject(s string) (any, bool) {
	s = stripJSONFence(s)
	start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return nil, false
	}
	var v any
	if json.Unmarshal([]byte(s[start:end+1]), &v) != nil {
		return nil, false
	}
	return unwrapStreamJSONEnvelope(v)
}

func extractClarifyResultJSON(raw string) (any, string) {
	raw = strings.TrimSpace(raw)
	protocol := func(s string) (any, bool) {
		v, ok := parseStreamJSONObject(s)
		if !ok || !isClarifyProtocolObject(v) {
			return nil, false
		}
		return v, true
	}

	var resultVal any
	var resultRaw string
	var fallback any
	var fallbackRaw string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		switch fmt.Sprint(event["type"]) {
		case "assistant", "user":
			if msg, ok := event["message"].(map[string]any); ok {
				if v, src, ok := extractClarifyJSONFromEvent(msg, protocol); ok {
					fallback, fallbackRaw = v, src
				}
			}
		case "result":
			if msg, ok := event["result"].(string); ok {
				if v, ok := protocol(msg); ok {
					resultVal, resultRaw = v, msg
				}
			} else if obj, ok := event["result"].(map[string]any); ok {
				if v, ok := unwrapStreamJSONEnvelope(obj); ok && isClarifyProtocolObject(v) {
					resultVal, resultRaw = v, line
				}
			}
			if resultVal == nil {
				if v, src, ok := extractClarifyJSONFromEvent(event, protocol); ok {
					resultVal, resultRaw = v, src
				}
			}
		}
	}
	if resultVal != nil {
		return resultVal, resultRaw
	}
	if fallback != nil {
		return fallback, fallbackRaw
	}
	if v, ok := protocol(raw); ok {
		return v, raw
	}
	return nil, ""
}

func extractJSONObject(raw string) (any, string) {
	raw = strings.TrimSpace(raw)

	var resultVal any
	var resultRaw string
	var fallback any
	var fallbackRaw string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(line), &event) != nil {
			continue
		}
		if fmt.Sprint(event["type"]) == "result" {
			if v, src, ok := streamResultEventValue(event, line); ok {
				resultVal, resultRaw = v, src
			}
			continue
		}
		if msg, ok := event["message"].(map[string]any); ok {
			if v, src, ok := extractClarifyJSONFromEvent(msg, parseStreamJSONObject); ok {
				fallback, fallbackRaw = v, src
			}
		}
		if v, src, ok := extractClarifyJSONFromEvent(event, parseStreamJSONObject); ok {
			fallback, fallbackRaw = v, src
		}
	}
	if resultVal != nil {
		return resultVal, resultRaw
	}
	if v, ok := parseStreamJSONObject(raw); ok {
		return v, raw
	}
	if fallback != nil {
		return fallback, fallbackRaw
	}
	return clarifySummaryFallback(raw), raw
}

// streamResultEventValue decodes the payload of one stream-json "result"
// event. A string result is parsed as JSON, or wrapped as a not-ready summary
// when it is non-blank prose; an object result is unwrapped from its envelope
// and reported with the whole event line as its raw source.
func streamResultEventValue(event map[string]any, line string) (any, string, bool) {
	switch result := event["result"].(type) {
	case string:
		if v, ok := parseStreamJSONObject(result); ok {
			return v, result, true
		}
		if strings.TrimSpace(result) != "" {
			return clarifySummaryFallback(result), result, true
		}
	case map[string]any:
		if v, ok := unwrapStreamJSONEnvelope(result); ok {
			return v, line, true
		}
	}
	return nil, "", false
}

// clarifySummaryFallback wraps free text as a not-ready clarify payload with
// no questions.
func clarifySummaryFallback(text string) map[string]any {
	return map[string]any{"summary": text, "questions": []any{}, "ready": false}
}

func unwrapStreamJSONEnvelope(v any) (any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return v, true
	}
	switch fmt.Sprint(m["type"]) {
	case "result":
		switch result := m["result"].(type) {
		case string:
			start, end := strings.Index(result, "{"), strings.LastIndex(result, "}")
			if start >= 0 && end > start {
				var inner any
				if json.Unmarshal([]byte(result[start:end+1]), &inner) == nil {
					return unwrapStreamJSONEnvelope(inner)
				}
			}
		case map[string]any:
			return unwrapStreamJSONEnvelope(result)
		}
	case "assistant", "user":
		if msg, ok := m["message"].(map[string]any); ok {
			if v, _, ok := extractClarifyJSONFromEvent(msg, func(s string) (any, bool) {
				start, end := strings.Index(s, "{"), strings.LastIndex(s, "}")
				if start < 0 || end <= start {
					return nil, false
				}
				var inner any
				if json.Unmarshal([]byte(s[start:end+1]), &inner) != nil {
					return nil, false
				}
				return inner, true
			}); ok {
				return v, true
			}
		}
	}
	return m, true
}

func extractClarifyJSONFromEvent(event map[string]any, try func(string) (any, bool)) (any, string, bool) {
	if contents, ok := event["content"].([]any); ok {
		for i := len(contents) - 1; i >= 0; i-- {
			block, _ := contents[i].(map[string]any)
			if block == nil {
				continue
			}
			if text, ok := block["text"].(string); ok {
				if v, ok := try(text); ok {
					return v, text, true
				}
			}
			if text, ok := block["content"].(string); ok {
				if v, ok := try(text); ok {
					return v, text, true
				}
			}
		}
	}
	for _, key := range []string{"result", "text", "content"} {
		if msg, ok := event[key].(string); ok {
			if v, ok := try(msg); ok {
				return v, msg, true
			}
		}
	}
	return nil, "", false
}
