package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type assistantTask = domain.AssistantTask

type assistantDueTask struct {
	UserID int64
	Task   assistantTask
}

var errAssistantBusy = errors.New("assistant busy")

const (
	assistantTaskTickInterval = 30 * time.Second
	assistantTaskRunStale     = 4 * time.Minute
	assistantTaskMinInterval  = 60
	assistantTaskMaxInterval  = 7 * 24 * 3600
)

func (h *assistantHandlers) listTasks(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	items, err := listAssistantTasks(h.repo, current.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "读取定时任务失败"})
		return
	}
	if projectID := strings.TrimSpace(c.Query("projectId")); projectID != "" {
		filtered := make([]assistantTask, 0, len(items))
		for _, item := range items {
			if item.ProjectID == projectID {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	c.JSON(200, items)
}

func (h *assistantHandlers) putTask(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	var in assistantTask
	if !decode(c, &in) {
		return
	}
	existing, _ := loadAssistantTask(h.repo, current.ID, in.ID)
	task, err := normalizeAssistantTask(in, existing)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if task.ProjectID == "" {
		c.JSON(400, gin.H{"error": "请先在顶栏选择项目后再保存定时任务"})
		return
	}
	if _, ok := h.repo.Project(task.ProjectID); !ok {
		c.JSON(404, gin.H{"error": "项目不存在"})
		return
	}
	if !h.workbenchProjectAllowed(c, task.ProjectID, current.ID) {
		c.JSON(403, gin.H{"error": "无权访问项目"})
		return
	}
	// A saved job names its account, so the name must exist when it is saved;
	// silently falling back later would bill a key nobody chose.
	if task.Connection != "" {
		engine, _ := assistantModelEngine(task.Model)
		owner, ok := h.repo.User(current.ID)
		if engine == "" {
			task.Connection = ""
		} else if _, found := owner.WithConnection(engine, task.Connection); !ok || !found {
			c.JSON(400, gin.H{"error": fmt.Sprintf("连接「%s」不在你的个人配置里（可能已被删除，也可能属于别人），请重新选择模型或改用你自己的连接", task.Connection)})
			return
		}
	}
	if len(task.References) > 0 {
		refs, err := h.normalizeScheduledReferences(task.ProjectID, task.References)
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		task.References = refs
	}

	if len(task.Notifications) > 0 || len(existing.Notifications) > 0 {
		if h.notifications == nil || !h.notifications.access(c, task.ProjectID, true) {
			return
		}
		if existing.ID != "" && existing.ProjectID != task.ProjectID && !h.notifications.access(c, existing.ProjectID, true) {
			return
		}
	}
	task.Language = string(locale.Request(c.Request))
	task.NotificationSnapshot = existing.NotificationSnapshot
	task.NotificationResult = existing.NotificationResult
	if existing.ID != "" {
		task.LastStatus = existing.LastStatus
		task.LastRunAt = existing.LastRunAt
		task.LastMessage = existing.LastMessage
		task.LastError = existing.LastError
		task.SessionID = existing.SessionID
	}
	if err := saveAssistantTask(h.repo, current.ID, task); err != nil {
		c.JSON(500, gin.H{"error": "保存定时任务失败"})
		return
	}
	c.JSON(200, task)
}

func (h *assistantHandlers) deleteTask(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	id := c.Param("id")
	task, _ := h.repo.AssistantTask(current.ID, id)
	if err := deleteAssistantTask(h.repo, current.ID, id); err != nil {
		c.JSON(404, gin.H{"error": "定时任务不存在"})
		return
	}
	if strings.TrimSpace(task.SessionID) != "" {
		_ = h.deleteConversation(current.ID, task.SessionID)
	}
	h.deleteScheduledSessionsForTask(id)
	c.JSON(200, gin.H{"ok": true})
}

func (h *assistantHandlers) runTaskNow(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	user, ok := h.repo.User(current.ID)
	task, err := loadAssistantTask(h.repo, current.ID, c.Param("id"))
	model := scheduledAssistantDefault(h.repo, user, task.ProjectID, task.Model)
	engine, _ := assistantModelEngine(model)
	if name := strings.TrimSpace(task.Connection); name != "" && engine != "" {
		resolved, found := user.WithConnection(engine, name)
		if !found {
			c.JSON(400, gin.H{"error": fmt.Sprintf("连接「%s」不在你的个人配置里（可能已被删除，也可能属于别人），请重新选择模型或改用你自己的连接", name)})
			return
		}
		user = resolved
	}
	if !ok || !scheduleHasPersonalCredential(h.repo, user, task.ProjectID, engine) {
		msg := assistantEngineMissingKey(engine)
		if assistantModelUnspecified(model) {
			msg = errFeatureCredentials.Error()
		}
		c.JSON(400, gin.H{"error": msg})
		return
	}
	if err != nil {
		c.JSON(404, gin.H{"error": "定时任务不存在"})
		return
	}
	if _, loaded := h.active.Load(assistantTaskActiveKey(task.ID, current.ID)); loaded {
		c.JSON(429, gin.H{"error": "该定时任务正在运行，请稍后重试"})
		return
	}
	go h.runStoredAssistantTask(user, task)
	c.JSON(202, task)
}

func (h *assistantHandlers) startTaskTicker() {
	if flag.Lookup("test.v") != nil || os.Getenv("AGENTFLOW_ASSISTANT_TASKS") == "0" {
		return
	}
	go func() {
		ticker := time.NewTicker(assistantTaskTickInterval)
		defer ticker.Stop()
		for range ticker.C {
			h.tickAssistantTasks()
		}
	}()
}

func (h *assistantHandlers) tickAssistantTasks() {
	if h == nil || h.repo == nil {
		return
	}
	for _, item := range listDueAssistantTasks(h.repo, time.Now().UTC()) {
		user, ok := h.repo.User(item.UserID)
		if !ok {
			continue
		}
		h.runStoredAssistantTask(user, item.Task)
	}
}

func (h *assistantHandlers) runStoredAssistantTask(user domain.User, task assistantTask) {
	defer inflightTasks.Add()()
	ctx := withAssistantSessionOrigin(locale.WithContext(context.Background(), locale.Language(task.Language)), domain.AssistantSourceScheduled, task.ID)
	if err := h.executeAssistantTask(ctx, user, &task); err != nil {
		if errors.Is(err, errAssistantBusy) {
			return
		}
		log.Printf("assistant task %s user=%d failed", task.ID, user.ID)
	}
	_ = h.repo.SaveAssistantTaskResult(user.ID, task)
}

// executeAssistantTask runs one scheduled task as an ordinary chat turn: it
// opens a conversation with the task's prompt as the user message, runs it
// through the same generation path as the chat page (streaming, stop/steer,
// skills, CLIs, retries, drafts) and reads the outcome back into the task.
// Only the trigger lives here: who runs it, what is asked, the session's
// metadata and how the result is reported.
func (h *assistantHandlers) executeAssistantTask(ctx context.Context, user domain.User, task *assistantTask) error {
	origin := assistantSessionOriginFrom(ctx)
	if origin.Source == "" {
		origin.Source = domain.AssistantSourceScheduled
	}
	if origin.TaskID == "" {
		origin.TaskID = strings.TrimSpace(task.ID)
	}
	ctx = withAssistantSessionOrigin(ctx, origin.Source, origin.TaskID)
	// Each task runs in its own conversation, so one owner's loops run side
	// by side; only the same task is kept from overlapping itself.
	activeKey := assistantTaskActiveKey(origin.TaskID, user.ID)
	if _, loaded := h.active.LoadOrStore(activeKey, true); loaded {
		return errAssistantBusy
	}
	defer h.active.Delete(activeKey)
	policy := scheduledSessionPolicyFrom(ctx)
	timeout := policy.Timeout
	if timeout == 0 {
		timeout = domain.DefaultScheduleTimeoutMinutes * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if refs, err := h.normalizeScheduledReferencesIn(ctx, task.ProjectID, task.References); err != nil {
		task.LastStatus, task.LastError = "error", err.Error()
		return err
	} else {
		task.References = refs
	}
	messageReferences, err := h.scheduledMessageReferences(task.ProjectID, task.References)
	if err != nil {
		task.LastStatus, task.LastError = "error", err.Error()
		return err
	}
	ctx = withAssistantExecMode(ctx, assistantExecModeForApproval(AssistantApprovalAuto))
	mode := assistantExecModeFrom(ctx)

	task.NotificationResult = ""
	task.LastStatus = "running"
	task.LastError = ""
	task.LastRunAt = time.Now().UTC()
	if strings.TrimSpace(task.ID) != "" {
		_ = saveAssistantTask(h.repo, user.ID, *task)
	}
	model := scheduledAssistantDefault(h.repo, user, task.ProjectID, task.Model)
	engine, _ := assistantModelEngine(model)
	machine := scheduleLoginRunner(h.repo, user.ID, task.ProjectID, engine)
	machineOffline := machine.ID != "" && machine.Status != domain.RunnerStatusOnline
	fail := func(msg string) error {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			task.LastStatus, task.LastError = "error", "定时任务执行超时"
			return context.DeadlineExceeded
		}
		if machineOffline {
			msg = fmt.Sprintf("默认执行机器 %s 已离线。%s", firstNonEmpty(machine.Name, machine.ID), msg)
		}
		task.LastStatus, task.LastError = "error", msg
		return errors.New(msg)
	}
	if name := strings.TrimSpace(task.Connection); name != "" && engine != "" {
		// The job named an account, so it runs on that account or not at all.
		resolved, ok := user.WithConnection(engine, name)
		if !ok {
			return fail(fmt.Sprintf("连接「%s」不在你的个人配置里（可能已被删除，也可能属于别人），请重新选择模型或改用你自己的连接", name))
		}
		user = resolved
	}

	// Select the credential and machine before creating the conversation.
	var target *domain.AssistantExecutionTarget
	if machine.ID != "" && !machineOffline {
		target = &domain.AssistantExecutionTarget{Pool: domain.ExecutionModeRunner, RunnerID: machine.ID}
	} else {
		if key, _ := assistantEngineCredential(user, engine); key == "" {
			if machineOffline {
				return fail(fmt.Sprintf("未配置 %s API Key。请启动 Runner，或在个人配置中填写 Key 后重试", assistantEngineLabel(engine)))
			}
			if assistantModelUnspecified(model) {
				return fail(errFeatureCredentials.Error())
			}
			return fail(assistantEngineMissingKey(engine))
		}
		var err error
		if model, err = scheduledRunModel(ctx, model, user); err != nil {
			return fail(err.Error())
		}
	}
	cliEngine, _ := assistantModelEngine(model)
	prevSession := strings.TrimSpace(task.SessionID)
	sessionID := newAssistantSessionID()
	now := time.Now().UTC()
	lang := locale.FromContext(ctx)
	prompt := assistantMessage{Role: "user", Content: scheduledAssistantPrompt(*task, mode, lang), AuthorID: user.ID, AuthorName: user.LoginName, CreatedAt: now, References: messageReferences}
	pending := assistantConversation{ID: sessionID, Title: lang.Text("定时 · ", "Scheduled · ") + task.Name, ProjectID: task.ProjectID, Model: model, Connection: strings.TrimSpace(task.Connection), Executor: cliEngine, ExecutionTarget: target, Source: origin.Source, TaskID: origin.TaskID, Messages: []assistantMessage{prompt}}
	// A pinned conversation continues while it belongs to this job and its
	// bound runner remains authorized. A fresh conversation may use the fallback.
	if id := policy.Continue; id != "" {
		if prev, ok := h.repo.AssistantSession(user.ID, id); ok && prev.Source == origin.Source &&
			prev.TaskID == origin.TaskID && prev.ProjectID == task.ProjectID &&
			h.canUseBoundExecutionTarget(prev.Execution(), task.ProjectID, user.ID, true) {
			pending = prev
			pending.Model, pending.Executor, pending.ExecutionTarget = model, cliEngine, target
			pending.Connection = strings.TrimSpace(task.Connection)
			pending.Messages = append(append([]assistantMessage{}, prev.Messages...), prompt)
			sessionID = prev.ID
		}
	}
	req := assistantRequest{
		language:        lang,
		ApprovalMode:    AssistantApprovalAuto,
		ProjectID:       task.ProjectID,
		SessionID:       sessionID,
		Model:           model,
		Connection:      strings.TrimSpace(task.Connection),
		Executor:        cliEngine,
		ExecutionTarget: target,
		Messages:        pending.Messages,
	}
	g := domain.AssistantGeneration{StartedAt: now, ActorID: user.ID, ActorName: user.LoginName, ID: newAssistantSessionID(), SessionID: sessionID, UserID: user.ID, ProjectID: task.ProjectID, Status: "running", Events: []domain.AssistantGenerationEvent{}, MessageCount: len(req.Messages)}
	if err := h.repo.BeginAssistantGeneration(g, pending); err != nil {
		if policy.Continue == sessionID {
			_ = fail("固定会话正在使用中或已更新：" + err.Error())
		} else {
			_ = fail("无法创建定时任务会话")
		}
		return err
	}
	task.SessionID = sessionID
	task.Model = model
	if policy.Opened != nil {
		policy.Opened(sessionID)
	}
	if policy.ReportUsage != nil {
		ctx = context.WithValue(ctx, scheduledUsageReportKey{}, scheduledUsageReport{GenerationID: g.ID, Report: policy.ReportUsage})
	}
	h.executeGeneration(ctx, req, g, domainUserToAuth(user))
	if policy.KeepHistory {
		// Schedule jobs keep every run's conversation for their execution
		// records; the session janitor trims old ones.
		prevSession, origin.TaskID = "", ""
	}
	err = h.readScheduledTurn(user, task, g, len(req.Messages), prevSession, origin.TaskID)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fail(err.Error())
	}
	if err != nil && machineOffline {
		return fail("使用个人 API Key 执行失败。" + err.Error())
	}
	return err
}

// readScheduledTurn reports the finished turn back onto the task. The reply
// is the message right after the prompt; a steer from the page may have
// continued the conversation after it, which does not change this outcome.
func (h *assistantHandlers) readScheduledTurn(user domain.User, task *assistantTask, g domain.AssistantGeneration, prompts int, prevSession, taskID string) error {
	fail := func(msg string) error {
		task.LastStatus, task.LastError = "error", msg
		return errors.New(msg)
	}
	session, ok := h.repo.AssistantSession(user.ID, g.SessionID)
	var reply *assistantMessage
	if ok && len(session.Messages) > prompts && session.Messages[prompts].Role == "assistant" {
		reply = &session.Messages[prompts]
	}
	if reply == nil || reply.Unfinished != "" {
		msg := ""
		if reply != nil {
			msg = reply.Unfinished
		}
		if latest, found := h.readGeneration(user.ID, g.SessionID); found && latest.ID == g.ID {
			msg = firstNonEmpty(msg, latest.Error)
		}
		return fail(firstNonEmpty(strings.TrimSpace(msg), "未返回结果"))
	}
	var content struct {
		Message string           `json:"message"`
		Drafts  []assistantDraft `json:"drafts"`
	}
	_ = json.Unmarshal([]byte(reply.Content), &content)
	raw := strings.TrimSpace(content.Message)
	message := raw
	// The notification block is for the Bot; the transcript keeps the prose.
	if _, cleaned, has := domain.ParseNotificationResult(raw); has && strings.TrimSpace(cleaned) != "" {
		message = strings.TrimSpace(cleaned)
		var payload map[string]any
		if json.Unmarshal([]byte(reply.Content), &payload) == nil {
			payload["message"] = message
			reply.Content = jsonObject(payload)
			// Keep the title stored now; the user may have renamed it during the run.
			session.TitleEdited = false
			if err := saveAssistantConversation(h.repo, user.ID, session); err != nil {
				log.Printf("scheduled assistant notification strip session=%s: %v", g.SessionID, err)
			}
		}
	}
	task.NotificationResult = domain.NotificationText(raw, 18000)
	task.LastMessage = truncateRunes(message, 400)
	if message == "" && len(content.Drafts) == 0 {
		return fail("未返回结果")
	}
	// Nobody confirms an unattended run: a write left as a card failed.
	for _, draft := range content.Drafts {
		if !draft.Saved {
			return fail("部分平台写入未落库")
		}
	}
	task.LastStatus, task.LastError = "ok", ""
	if prevSession != "" && prevSession != g.SessionID {
		_ = h.deleteConversation(user.ID, prevSession)
	}
	if taskID != "" {
		h.deleteScheduledSessionsExcept(taskID, g.SessionID)
	}
	return nil
}

func scheduledAssistantPrompt(task assistantTask, mode assistantExecMode, languages ...locale.Language) string {
	if len(languages) > 0 && languages[0] == locale.English {
		return englishScheduledPrompt(task, mode)
	}
	prefix := "这是当前项目「" + task.ProjectID + "」下的无人值守定时任务「" + task.Name + "」。直接调用当前项目和个人已安装的 MCP，以及 agentflow__* 平台工具，读写立即生效。issues_save 把需求 id 放在 body.id（也可同时放 path.id）。" +
		"运行期间没有人回答问题或确认操作：不要向用户提问或等待确认，有歧义时按最合理、影响最小的理解执行并在汇报里写明假设；某项条件不满足时跳过该项并说明原因，继续处理其余项。" +
		"除非提示词明确要求，不要为完成任务新建或修改沙箱、角色、LOOP、项目等平台配置。" +
		"要查看、审查、合并 GitHub 的 PR 或关闭 Issue 时，先调用 workbench_workspace_open 进入工作区，直接用 gh（平台按主机提供令牌），其他 API 用 git credential fill 按主机取令牌；不要在输出里打印令牌。" +
		"全部完成后用自然语言汇报结果。"
	if mode.DeferSOP {
		prefix += " 不要调用 issues_dispatch、runs_start、schedule_jobs_run、schedule_jobs_save；需要派发 LOOP 时请单独创建触发任务。"
	} else {
		prefix += " 与主页 AI 对话的完全权限模式使用相同的工具和执行权限；按提示词调用 LOOP、平台工具、工作区及浏览器工具完成任务。"
		prefix += " 启动、派发或重试 LOOP 时直接调用平台工具并保留返回的运行 ID。需要等待 LOOP 结果时，用 agentflow__runs_wait，path.id 填派发结果的 runId（runs_start 返回 id）。" +
			"只有 timedOut=true 才继续等待同一运行。收到终态（succeeded、failed、cancelled）或 waiting、paused 后结束等待并如实汇报，必要时用 runs_get 查看原因。"
	}
	return prefix + " 按下面的提示词原文执行。\n" + task.Prompt + domain.NotificationAIInstructions(task.Notifications)
}

func normalizeAssistantTask(in assistantTask, existing assistantTask) (assistantTask, error) {
	in.ID = assistantTaskID(in.ID)
	in.Name = strings.TrimSpace(in.Name)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.Model = strings.TrimSpace(in.Model)
	in.Connection = strings.TrimSpace(in.Connection)
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Cron = strings.TrimSpace(in.Cron)
	if in.Name == "" || in.Prompt == "" {
		return in, errors.New("请填写任务名称和指令")
	}
	if in.ProjectID == "" {
		return in, errors.New("请先在顶栏选择项目后再保存定时任务")
	}
	if len([]rune(in.Name)) > 80 {
		return in, errors.New("任务名称过长")
	}
	if in.Cron != "" {
		if _, err := parseAssistantCron(in.Cron); err != nil {
			return in, errors.New("Cron 表达式无效，需为 5 段（分 时 日 月 周，东八区），例如 0 * * * *")
		}
		in.IntervalSec = 0
	} else {
		if in.IntervalSec < assistantTaskMinInterval {
			return in, errors.New("间隔至少 60 秒，或改用 Cron 表达式")
		}
		if in.IntervalSec > assistantTaskMaxInterval {
			return in, errors.New("间隔过长")
		}
	}
	now := time.Now().UTC()
	if existing.ID == "" {
		if in.ID == "" {
			in.ID = newAssistantTaskID()
		}
		in.CreatedAt = now
		in.LastRunAt = now
		in.LastStatus = "idle"
	} else {
		if in.ID == "" {
			in.ID = existing.ID
		}
		in.CreatedAt = existing.CreatedAt
		in.SessionID = firstNonEmpty(in.SessionID, existing.SessionID)
		if in.LastRunAt.IsZero() {
			in.LastRunAt = existing.LastRunAt
		}
		if in.LastStatus == "" {
			in.LastStatus = existing.LastStatus
		}
		if in.LastMessage == "" {
			in.LastMessage = existing.LastMessage
		}
		if in.LastError == "" && in.LastStatus != "ok" {
			in.LastError = existing.LastError
		}
	}
	in.UpdatedAt = now
	return in, nil
}

func assistantTaskActiveKey(taskID string, userID int64) string {
	if taskID = strings.TrimSpace(taskID); taskID != "" {
		return "task/" + taskID
	}
	return "task-user/" + strconv.FormatInt(userID, 10)
}

func newAssistantTaskID() string {
	return "at" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func assistantTaskID(id string) string {
	return assistantRecordID(id)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// scheduledRunModel resolves the model a scheduled run uses. The CodeBuddy
// model list is an in-memory cache that is empty after a restart, so it is
// refreshed with the owner's key before a model is rejected. A run never
// silently switches to another, possibly more expensive, model.
func scheduledRunModel(ctx context.Context, requested string, user domain.User) (string, error) {
	requested = strings.TrimSpace(requested)
	engine, id := assistantModelEngine(requested)
	if engine == assistantEngineCodeBuddy {
		env := user.CodeBuddyInternetEnvironment
		catalog := withCodeBuddyPersonalModels(ctx, loadAssistantModels(env, user.CodeBuddyAPIKey), user)
		if id == "" || codeBuddyIsDefaultModel(id) {
			return catalog.Default, nil
		}
		if model := assistantAllowedModel(id, catalog); model == id {
			return model, nil
		}
		refreshOfficialCodeBuddyModels(ctx, user)
		if model := assistantAllowedModel(id, loadAssistantModels(env, user.CodeBuddyAPIKey)); model == id {
			return model, nil
		}
	} else if model := assistantAllowedUserModel(requested, assistantModelCatalog{}, user); model == requested {
		return model, nil
	}
	return "", fmt.Errorf("定时任务指定的模型 %s 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型", requested)
}

func truncateRunes(text string, max int) string {
	return limitRunes(strings.TrimSpace(text), max)
}

func limitRunes(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}

func saveAssistantTask(st *repo.Store, userID int64, task assistantTask) error {
	if st == nil {
		return os.ErrInvalid
	}
	if task.ID == "" {
		task.ID = newAssistantTaskID()
	}
	if task.UpdatedAt.IsZero() {
		task.UpdatedAt = time.Now().UTC()
	}
	return st.PutAssistantTask(userID, task)
}

func loadAssistantTask(st *repo.Store, userID int64, id string) (assistantTask, error) {
	if st == nil {
		return assistantTask{}, os.ErrNotExist
	}
	task, ok := st.AssistantTask(userID, id)
	if !ok {
		return assistantTask{}, os.ErrNotExist
	}
	return task, nil
}

func listAssistantTasks(st *repo.Store, userID int64) ([]assistantTask, error) {
	if st == nil {
		return nil, os.ErrInvalid
	}
	return st.ListAssistantTasks(userID), nil
}

func deleteAssistantTask(st *repo.Store, userID int64, id string) error {
	if st == nil {
		return os.ErrNotExist
	}
	if err := st.DeleteAssistantTask(userID, id); err != nil {
		return os.ErrNotExist
	}
	return nil
}

func listDueAssistantTasks(st *repo.Store, now time.Time) []assistantDueTask {
	if st == nil {
		return nil
	}
	due := []assistantDueTask{}
	for _, task := range st.EnabledAssistantTasks() {
		if !assistantTaskDue(task, now) {
			continue
		}
		due = append(due, assistantDueTask{UserID: task.UserID, Task: task})
	}
	return due
}

func assistantTaskDue(task assistantTask, now time.Time) bool {
	if !task.Enabled {
		return false
	}
	cron := strings.TrimSpace(task.Cron)
	if cron == "" && task.IntervalSec < assistantTaskMinInterval {
		return false
	}
	if task.LastStatus == "running" && !task.LastRunAt.IsZero() && now.Sub(task.LastRunAt) < assistantTaskRunStale {
		return false
	}
	if task.LastRunAt.IsZero() {
		return true
	}
	if cron != "" {
		next, err := nextAssistantCron(cron, task.LastRunAt)
		return err == nil && !next.After(now.UTC())
	}
	return now.Sub(task.LastRunAt) >= time.Duration(task.IntervalSec)*time.Second
}
