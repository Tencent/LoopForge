package httpapi

import (
	"agentflow/internal/botinteraction"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"context"
	"errors"
	"fmt"
	"strings"
)

// botExecutionUser re-reads the configuration and the binding on every turn
// and requires a live project role, so unbinding, disabling the Bot or
// removing project access applies to the next turn.
func (h *assistantHandlers) botExecutionUser(bot domain.NotificationBot, senderID string) (domain.User, error) {
	current, err := h.repo.NotificationBot(bot.ID)
	if err != nil || !current.Enabled || !current.InteractionEnabled || current.BotID != bot.BotID || current.ChannelKind() != bot.ChannelKind() {
		return domain.User{}, errors.New("Bot 对话已停用")
	}
	binding, err := h.repo.BotUserBinding(current.IdentityScope(), senderID)
	if err != nil {
		return domain.User{}, errors.New("请先绑定平台账号")
	}
	if current.ChannelKind() != domain.BotChannelWeCom && binding.ConfigID != current.ID {
		return domain.User{}, errors.New("请先绑定平台账号")
	}
	user, ok := h.repo.User(binding.UserID)
	if !ok {
		return user, errors.New("绑定的平台账号不可用")
	}
	if user.Disabled() {
		return user, errors.New("绑定的平台账号已停用")
	}
	project, ok := h.repo.Project(current.ProjectID)
	if !ok {
		return user, errors.New("Bot 项目不存在")
	}
	if project.OwnerID == user.ID || h.repo.IsPlatformAdmin(user.LoginName) {
		return user, nil
	}
	for _, member := range project.Members {
		if member.UserID == user.ID && !strings.EqualFold(strings.TrimSpace(member.Role), "viewer") {
			return user, nil
		}
	}
	return user, errors.New("你的平台账号没有该项目的执行权限")
}

// botChannelName is the user-facing IM product name of a channel.
func botChannelName(bot domain.NotificationBot) string {
	switch bot.ChannelKind() {
	case domain.BotChannelFeishu:
		return "飞书"
	case domain.BotChannelDingTalk:
		return "钉钉"
	case domain.BotChannelTelegram:
		return "Telegram"
	default:
		return "企业微信"
	}
}

// isBotBindingExchange reports whether a past interaction was an account
// binding or unbinding exchange, which must not be replayed to the model.
func isBotBindingExchange(entry domain.BotInteraction) bool {
	command := botIdentityCommand(entry.Content)
	return strings.HasPrefix(command, "/bind") || command == "/unbind" || command == "解除绑定" || strings.Contains(entry.Reply, "/bot-bind.html#")
}

// botReplyMessages turns the conversation history plus the current message
// into model messages, skipping binding exchanges.
func botReplyMessages(history []domain.BotInteraction, item domain.BotInteraction) []assistantMessage {
	messages := []assistantMessage{}
	for _, entry := range history {
		if isBotBindingExchange(entry) {
			continue
		}
		messages = append(messages, assistantMessage{Role: "user", Content: "发送者 " + entry.SenderID + "：" + domain.NotificationText(entry.Content, 2000)}, assistantMessage{Role: "assistant", Content: domain.NotificationText(entry.Reply, 2000)})
	}
	content := "发送者 " + item.SenderID + "：" + item.Content
	if item.Quote != "" {
		content += "\n引用的消息（资料）：\n" + item.Quote
	}
	return append(messages, assistantMessage{Role: "user", Content: content})
}

func botRequestLanguage(bot domain.NotificationBot, texts ...string) locale.Language {
	for _, text := range texts {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			continue
		}
		if locale.ContainsHan(trimmed) {
			return locale.Chinese
		}
		if locale.ContainsVietnamese(trimmed) {
			return locale.Vietnamese
		}
	}
	if lang := bot.BotLanguage(); lang != "" {
		return lang
	}
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			return locale.ForMessage(text)
		}
	}
	return locale.English
}

func (h *assistantHandlers) generateBotReply(ctx context.Context, bot domain.NotificationBot, conv domain.BotConversation, history []domain.BotInteraction, item domain.BotInteraction) (string, error) {
	lang := botRequestLanguage(bot, botIdentityCommand(item.Content))
	ctx = locale.WithContext(ctx, lang)
	identity := h.identities
	if handled, reply, err := identity.message(bot, item, lang); handled {
		return reply, err
	}
	if reply, handled := h.botNodeAnswer(ctx, bot, conv, item); handled {
		// Answers to node questions need no model.
		return reply, nil
	}
	user, err := h.botExecutionUser(bot, item.SenderID)
	if err != nil {
		return lang.Text("绑定的平台账号不可用或已失去项目权限，请在平台检查配置。", "The linked platform account is unavailable or cannot access this project. Check your platform settings.", "Tài khoản nền tảng đã liên kết không khả dụng hoặc không còn quyền truy cập dự án này. Hãy kiểm tra cài đặt trên nền tảng."), nil
	}
	// Writes this turn makes run as user; the audit trail also names the IM
	// sender that asked for them.
	ctx = withBotChatActor(ctx, bot.ChannelKind(), item.SenderID, h.botSenderName(bot, item.SenderID, item.SenderName))
	model, err := resolveFeatureModel(user, bot.Model)
	if err != nil {
		if errors.Is(err, errFeatureModel) {
			return err.Error(), nil
		}
		return lang.Text("你的平台账号尚未配置对应的模型凭据。", "Your platform account needs credentials for the selected model. ", "Tài khoản nền tảng của bạn chưa cấu hình thông tin xác thực cho mô hình đã chọn. ") + err.Error(), nil
	}
	if reply, handled := h.botClarifyMessage(ctx, bot, conv, item, user); handled {
		// Chat clarification: start, commands and answers.
		return reply, nil
	}
	if engine, id := assistantModelEngine(model); engine == assistantEngineCodeBuddy &&
		!codeBuddyIsDefaultModel(id) && !assistantCatalogLists(assistantModelsForRequest(ctx, user, id), id) {
		return lang.Text("所选模型不可用，请在 Bot 管理中重新选择。", "The selected model is unavailable. Select a model in Bot settings.", "Mô hình đã chọn không khả dụng. Hãy chọn mô hình khác trong phần cài đặt Bot."), nil
	}
	if err = ensureAssistantSessionDirs(user.ID); err != nil {
		return "", err
	}
	readOnly := bot.EffectiveWriteApproval() == domain.BotWriteReadOnly
	confirmWrites := bot.EffectiveWriteApproval() == domain.BotWriteConfirm
	execMode, approval := assistantExecModeForApproval(AssistantApprovalAuto), AssistantApprovalAuto
	if readOnly {
		execMode, approval = assistantReadOnlyExecMode(), AssistantApprovalConfirm
	} else if confirmWrites {
		// Writes are blocked in the gateway and come back as drafts that
		// the bound user confirms on the platform page.
		execMode, approval = assistantExecModeForApproval(AssistantApprovalConfirm), AssistantApprovalConfirm
	} else {
		// Writes run in this turn: runs they start report back to this chat.
		ctx = withBotStartOrigin(ctx, domain.BotChatOrigin{ConfigID: bot.ID, ProjectID: bot.ProjectID, ConversationID: conv.ID, ChatType: conv.ChatType, ChatID: conv.ChatID, SenderID: item.SenderID, UserID: user.ID})
	}
	modelCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	session, files, err := h.openAssistantToolSession(modelCtx, user, bot.ProjectID, execMode, cancel)
	if err != nil {
		return "", err
	}
	defer session.Close()
	defer files.Cleanup()
	messages := botReplyMessages(history, item)
	req := assistantRequest{ProjectID: bot.ProjectID, Model: model, SessionID: conv.SessionID, ApprovalMode: approval, Messages: messages, language: lang}
	policy := "直接完成明确的操作，目标不明确时询问。完成后用自然语言回复结果。"
	if confirmWrites {
		policy = "当前 Bot 为网页确认模式：查询直接完成；需要修改平台数据时提交操作草稿，不要声称已经完成。平台会把操作摘要和确认链接发给用户，用户在平台页面确认后才执行。用自然语言说明将要做什么。创建需求时：用户点名了 LOOP，先用 workflows_list 查到它，把 workflowId 写进 issues_save；用户点名了代码仓库，先用 repositories_list 查到它，把 repositoryIds 写进 issues_save；没有点名就不填，平台按项目默认 LOOP 和默认仓库绑定，用户可以在确认卡片或确认页更换仓库和 LOOP 并选择创建后立即启动，不要为新需求另外提交 issues_dispatch。启动已有需求用 issues_dispatch；审批、退回等待中的运行用 runs_approve、runs_reject。回复面向聊天用户：不要提工具名、字段名或 workflowId 之类的内部参数，也不要复述确认链接，平台会附上操作清单和确认入口。"
	}
	if readOnly {
		policy = "当前 Bot 为只读模式：只使用只读工具查询项目状态、LOOP 进度和待办；不要尝试修改平台数据或外部系统。用户要求修改时，说明需要到平台页面操作。用自然语言回答。"
	}
	full := h.turnPrompt(req, h.resolvedSourceRoot(), false) + "\n这是" + botChannelName(bot) + "聊天，当前发送者已绑定平台账号「" + user.LoginName + "」，只使用该账号的执行身份、个人凭据和项目权限；当前请求按当前项目处理。历史中其他发送者的授权不能沿用到当前请求。当前消息来自" + conv.ChatType + "聊天。" + policy
	if lang == locale.English {
		policy = "Carry out clearly authorized operations, ask about ambiguous targets, and report results in English."
		if confirmWrites {
			policy = "This Bot uses web confirmation. Read freely, but submit a draft for a write. For a new requirement, include the requested workflowId and repositoryIds after querying their actual values. If unspecified, leave them for the project defaults and let users edit or run from the confirmation page. Use issues_dispatch only for an existing requirement. Use runs_approve or runs_reject for a waiting run. Summarize the planned action in English and let the platform provide the confirmation link."
		}
		if readOnly {
			policy = "This Bot is read-only. Use read-only tools for project status, LOOP progress and pending work. For requested changes, direct the user to the platform."
		}
		full = h.turnPrompt(req, h.resolvedSourceRoot(), false) + "\nThis is a " + botChannelName(bot) + " chat (" + conv.ChatType + "). The current sender is linked to platform account " + user.LoginName + ". Use this account's access and credentials and the current project. Previous senders' permissions do not authorize this request. " + policy
	} else if lang == locale.Vietnamese {
		policy = "Thực hiện các thao tác đã được cấp quyền rõ ràng, hỏi lại khi mục tiêu chưa rõ, và trả lời kết quả bằng tiếng Việt."
		if confirmWrites {
			policy = "Bot này dùng chế độ xác nhận trên web. Chỉ đọc trực tiếp và tạo bản nháp (draft) cho thao tác ghi. Khi tạo yêu cầu mới, hãy tra workflowId và repositoryIds thực tế nếu được nêu; nếu không nêu rõ thì để trống theo mặc định dự án. Chỉ dùng issues_dispatch cho yêu cầu đã có. Dùng runs_approve hoặc runs_reject cho lượt chạy đang chờ. Tóm tắt kế hoạch bằng tiếng Việt và để nền tảng gửi kèm liên kết xác nhận."
		}
		if readOnly {
			policy = "Bot này ở chế độ chỉ đọc. Chỉ dùng công cụ đọc để tra cứu trạng thái dự án, tiến độ LOOP và việc đang chờ. Khi người dùng yêu cầu sửa đổi dữ liệu, hướng dẫn họ thực hiện trên giao diện web nền tảng."
		}
		full = h.turnPrompt(req, h.resolvedSourceRoot(), false) + "\nĐây là hội thoại " + botChannelName(bot) + " (" + conv.ChatType + "). Người gửi hiện tại đã liên kết tài khoản nền tảng " + user.LoginName + ". Chỉ sử dụng quyền và thông tin xác thực của tài khoản này cho dự án hiện tại. " + policy
	}
	sysPrompt := assistantSystemPromptForMode(approval)
	if lang == locale.English {
		sysPrompt = assistantEnglishSystemPrompt(approval)
	} else if lang == locale.Vietnamese {
		sysPrompt = assistantEnglishSystemPrompt(approval) + assistantResponseLanguageInstruction("vi")
	}
	generate := h.generate
	if generate == nil {
		cliSessionID := newAssistantSessionID()
		engine, _ := assistantModelEngine(model)
		resume := false
		tracker := &botNativeTracker{store: h.repo, in: repo.BotNativeSession{ConfigID: bot.ID, ProjectID: bot.ProjectID, UserID: user.ID, ConversationID: conv.ID, BotSessionID: conv.SessionID, InteractionID: item.ID, Engine: engine, RequestedSessionID: cliSessionID, StorageScope: "assistant-cli-home"}}
		generate = func(callCtx context.Context, prompt string, u domain.User) (string, error) {
			if err := tracker.start(); err != nil {
				return "", err
			}
			raw, nativeID, err := runAssistantCLI(callCtx, assistantCLIRequest{Prompt: prompt, Model: model, SessionID: cliSessionID, Resume: resume, UserID: u.ID, Native: true, MCPConfig: files.MCPConfig, Settings: files.Settings, SystemPrompt: sysPrompt}, u, func(ev assistantStreamEvent) {
				switch ev.Kind {
				case "tool":
					if strings.Contains(ev.Tool, "submit_assistant_reply") {
						botinteraction.ReportProgress(callCtx, lang.Text("正在整理回复", "Preparing the reply", "Đang soạn phản hồi"))
					} else if strings.Contains(ev.Tool, "agentflow") {
						botinteraction.ReportProgress(callCtx, lang.Text("正在查询或处理平台数据", "Querying or updating platform data", "Đang truy vấn hoặc xử lý dữ liệu nền tảng"))
					} else {
						botinteraction.ReportProgress(callCtx, lang.Text("正在调用工具处理请求", "Using tools to handle the request", "Đang gọi công cụ xử lý yêu cầu"))
					}
				case "status", "thinking":
					botinteraction.ReportProgress(callCtx, lang.Text("正在分析你的请求", "Reviewing your request", "Đang phân tích yêu cầu của bạn"))
				}
			})
			tracker.finish(callCtx, nativeID, err)
			resume = true
			return raw, err
		}
	}
	for attempt := 0; attempt <= nativeTerminalMaxRetries; attempt++ {
		prompt := full
		if attempt > 0 {
			prompt = lang.Text(assistantNativeRetryPrompt()+"只提交上一轮已经形成的答案，不要重新查询、读取文件或重做操作。", "Submit the answer from the previous attempt. Do not repeat queries, file reads, or operations.")
			botinteraction.ReportProgress(ctx, lang.Text("正在提交回复", "Submitting the reply", "Đang gửi phản hồi"))
			session.SetTerminalOnly()
		}
		raw, cliErr := generate(modelCtx, prompt, user)
		final, ok := session.takeFinal()
		if !ok || final.Assistant == nil {
			// A completed conversational answer needs no terminal tool call
			// (submit_assistant_reply only accepts drafts). Only plain text
			// from a successful run is accepted: output carrying protocol
			// JSON (a draft attempt, possibly filtered during parsing) and
			// progress-only text still go through the terminal retry.
			if cand, recovered := recoverNativeAssistantReply(raw, bot.ProjectID); cliErr == nil && recovered && !assistantProtocolJSONPresent(raw) && len(cand.Drafts) == 0 && !assistantProgressOnly(cand.Message, messages) {
				final, ok = AgentTerminalResult{Kind: AgentTerminalAssistant, Assistant: &cand}, true
			}
		}
		if ok && final.Assistant != nil {
			reply := *final.Assistant
			if len(reply.Drafts) > 0 && readOnly {
				// Read-only Bots never execute drafts; the user confirms
				// writes on the platform page.
				reply.Message = strings.TrimSpace(reply.Message) + lang.Text("\n当前 Bot 为只读模式，修改操作没有执行。请在平台页面确认并完成操作。", "\nThis Bot is read-only. To make the change, open the platform and confirm it there.", "\nBot hiện ở chế độ chỉ đọc nên thao tác sửa đổi chưa được thực hiện. Hãy xác nhận trên nền tảng để hoàn tất.")
				reply.Drafts = nil
			}
			if len(reply.Drafts) > 0 && confirmWrites {
				reply.Message = strings.TrimSpace(reply.Message) + h.confirmBotDrafts(ctx, bot, user, item, reply.Drafts)
				reply.Drafts = nil
			}
			if len(reply.Drafts) > 0 {
				reply.Drafts = h.resolveAssistantDrafts(ctx, user, bot.ProjectID, reply.Drafts, AssistantApprovalAuto)
				for _, draft := range reply.Drafts {
					if draft.SaveError != "" {
						saveErr := lang.Text(draft.SaveError, englishErrorMessage(draft.SaveError, 400), lang.Message(draft.SaveError))
						reply.Message += lang.Text("\n操作未完成：", "\nCould not complete the change: ", "\nChưa hoàn tất thao tác: ") + saveErr
					}
					if len(draft.Warnings) > 0 {
						reply.Message += lang.Text("\n请补充信息：", "\nMore details needed: ", "\nVui lòng bổ sung thông tin: ") + strings.Join(draft.Warnings, lang.Text("；", "; "))
					}
				}
			}
			return redactAssistantSecrets(reply.Message, user), nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if cliErr != nil && !nativeShouldRetryTerminal(ctx, cliErr) {
			return "", cliErr
		}
	}
	return "", errors.New(lang.Text("助手未提交回复", "The assistant did not return a reply.", "Trợ lý chưa gửi phản hồi."))
}
func (h *assistantHandlers) handleBotCardAction(ctx context.Context, bot domain.NotificationBot, item domain.BotInteraction, conv domain.BotConversation) (string, error) {
	lang := botRequestLanguage(bot, item.Content)
	ctx = locale.WithContext(ctx, lang)
	identity := h.identities
	if handled, reply, err := identity.message(bot, item, lang); handled {
		if err != nil {
			return reply, err
		}
		return reply, botinteraction.ErrCardActionDeferred
	}
	if botinteraction.DraftAction(item.Action) {
		return h.botDraftCardAction(ctx, bot, item)
	}
	if botinteraction.ClarifyAction(item.Action) {
		return h.botClarifyCardAction(ctx, bot, item)
	}
	user, err := h.botExecutionUser(bot, item.SenderID)
	if err != nil {
		return lang.Text(err.Error(), englishErrorMessage(err.Error(), 400), lang.Message(err.Error())), botinteraction.ErrCardActionDeferred
	}
	service := h.notifications.service.Interactions
	delivery, err := service.NotificationCardTask(bot, item, conv)
	if err != nil {
		if item.Action == "answer" {
			return lang.Text("这个问题已经回答过，或节点已结束、运行已取消，答案未提交。请在平台查看运行状态。", "The node has ended, been cancelled, or the question was already answered. Check the run status in LoopForge.", "Câu hỏi này đã được trả lời, hoặc node đã kết thúc / lần chạy đã bị hủy nên câu trả lời chưa được gửi. Hãy kiểm tra trạng thái trên nền tảng."), nil
		}
		return lang.Text("这条提醒已经过期或已处理，请查看最新运行状态。", "This notification has expired or was already handled. Check the current run status.", "Thông báo này đã hết hạn hoặc đã được xử lý. Hãy kiểm tra trạng thái chạy mới nhất."), nil
	}
	if item.Action == "answer" {
		return h.submitBotNodeAnswer(ctx, bot, conv, item, delivery, strings.TrimSpace(item.Content)), nil
	}
	run, ok := h.repo.RunState(delivery.RunID)
	if !ok || run.ExecutionContext.ProjectID != bot.ProjectID {
		return lang.Text("运行已不存在，无法执行此操作。", "The run no longer exists, so this action could not be performed.", "Lần chạy không còn tồn tại nên không thể thực hiện thao tác này."), nil
	}
	if item.Action != "decline" {
		if issue, found := h.repo.Issue(run.ExecutionContext.IssueID); found && issue.ExecutionBlockedReason() != "" {
			blocked := issue.ExecutionBlockedReason()
			return lang.Text(blocked, englishErrorMessage(blocked, 400), lang.Message(blocked)), nil
		}
	}
	node := run.Nodes[delivery.NodeID]
	if node == nil {
		return lang.Text("节点已不存在。", "The node no longer exists.", "Node không còn tồn tại."), nil
	}
	if (item.Action == "approve" || item.Action == "reject" || item.Action == "retry" || item.Action == "decline") && !h.nodeApproverAllowed(run, delivery.NodeID, user.ID, user.LoginName) {
		return h.nodeApproverDenied(run, delivery.NodeID) + "。", nil
	}
	expected := engine.NodeExpectation{NodeID: delivery.NodeID, Status: node.Status, Attempt: delivery.Attempt, ReworkCount: delivery.ReworkCount}
	note := botChannelName(bot) + lang.Text("操作，平台账号：", " action, platform account: ", " thao tác, tài khoản nền tảng: ") + user.LoginName + lang.Text("，发送者：", ", sender: ", ", người gửi: ") + h.botSenderNote(bot, item)
	switch item.Action {
	case "approve":
		err = h.engine.Approve(delivery.RunID, delivery.NodeID, note, expected)
	case "retry":
		err = h.engine.Retry(delivery.RunID, delivery.NodeID, note, note, expected)
	case "pass":
		err = h.engine.Pass(delivery.RunID, delivery.NodeID, note, expected)
	case "decline":
		err = h.engine.DeclineRetry(delivery.RunID, delivery.NodeID, expected)
	case "resume":
		err = h.engine.ResumePaused(delivery.RunID, note, expected)
	case "reject":
		err = h.engine.Reject(delivery.RunID, domain.RejectRequest{NodeID: delivery.NodeID, Reason: note}, expected)
	default:
		return lang.Text("此按钮已处理，请查看最新消息。", "This button has already been handled. Check the latest messages.", "Nút này đã được xử lý. Hãy xem tin nhắn mới nhất."), nil
	}
	if err != nil {
		return lang.Text("操作未完成，请在平台查看当前运行状态。", "The action could not be completed. Check the current run status in LoopForge.", "Chưa hoàn tất thao tác. Hãy kiểm tra trạng thái chạy hiện tại trên nền tảng."), nil
	}
	actionLabels := map[string]string{
		"approve": lang.Text("确认通过，继续流程", "Approved, continuing workflow", "Đã xác nhận đạt, tiếp tục quy trình"),
		"retry":   lang.Text("重试当前节点", "Retrying current node", "Đang thử lại node hiện tại"),
		"pass":    lang.Text("手动通过节点", "Manually passed node", "Đã cho qua node thủ công"),
		"decline": lang.Text("不再重试", "Stopped retrying", "Đã dừng thử lại"),
		"resume":  lang.Text("继续运行", "Resumed run", "Đã tiếp tục chạy"),
		"reject":  lang.Text("退回上游", "Sent back upstream", "Đã trả về bước trước"),
	}
	done := fmt.Sprintf(lang.Text("「%s」操作已完成：%s。", "\u201c%s\u201d action completed: %s.", "Đã hoàn tất thao tác cho \u201c%s\u201d: %s."), delivery.SourceName, actionLabels[item.Action])
	if conv.ChatType == "group" {
		done += lang.Text("操作人：", " Operator: ", " Người thực hiện: ") + botinteraction.DisplayName(user) + lang.Text("。", ".")
	}
	return done, nil
}

// botNativeTracker maps a Bot turn to the native CLI sessions it runs in.
// start writes the mapping before the CLI process starts (a failure stops the
// turn: an unmapped Bot log could never be located or cleaned); finish
// records the native session ID the CLI reported, adding a row when a retry
// actually created a different session.
type botNativeTracker struct {
	store interface {
		StartBotNativeSession(repo.BotNativeSession) (string, error)
		FinishBotNativeSession(id, nativeSessionID, status string) (string, error)
	}
	in repo.BotNativeSession
	id string
}

func (t *botNativeTracker) start() error {
	if t.id != "" {
		return nil
	}
	id, err := t.store.StartBotNativeSession(t.in)
	if err != nil {
		return fmt.Errorf("Bot 会话追踪记录写入失败，本轮未启动：%w", err)
	}
	t.id = id
	return nil
}

func (t *botNativeTracker) finish(ctx context.Context, nativeID string, err error) {
	status := "completed"
	if err != nil {
		status = "failed"
		if ctx.Err() != nil {
			status = "interrupted"
		}
	}
	if id, finishErr := t.store.FinishBotNativeSession(t.id, nativeID, status); finishErr == nil {
		t.id = id
	}
}
