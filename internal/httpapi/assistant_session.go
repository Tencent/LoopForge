package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// readOnlyConversation marks a project conversation opened by a non-member,
// so the client hides the composer and other write actions. ProjectName is
// included because the viewer's project list does not contain the project.
type readOnlyConversation struct {
	domain.AssistantSession
	ReadOnly        bool   `json:"readOnly"`
	ProjectName     string `json:"projectName,omitempty"`
	MessagesPartial bool   `json:"messagesPartial,omitempty"`
	MessagesOffset  int    `json:"messagesOffset,omitempty"`
}

// assistantRecentMessages matches the chat transcript's first painted page.
const assistantRecentMessages = 40

func (h *assistantHandlers) listSessions(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	messageQuery := strings.TrimSpace(c.Query("messageQuery"))
	if messageQuery != "" && (utf8.RuneCountInString(messageQuery) < 2 || utf8.RuneCountInString(messageQuery) > 120) {
		c.JSON(400, gin.H{"error": "搜索消息时请输入 2 至 120 个字符"})
		return
	}
	items, err := listAssistantConversations(h.repo, current.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "读取对话失败"})
		return
	}
	shared, projectChats := h.repo.ListCrossUserAssistantSessions(current.ID)
	sharedIDs := make(map[string]bool, len(shared))
	runIDs, projectIDs := []string{}, []string{}
	seenRuns, seenProjects := map[string]bool{}, map[string]bool{}
	addProject := func(id string) {
		if id != "" && !seenProjects[id] {
			seenProjects[id] = true
			projectIDs = append(projectIDs, id)
		}
	}
	for _, item := range shared {
		sharedIDs[item.ID] = true
		if !seenRuns[item.RunID] {
			seenRuns[item.RunID] = true
			runIDs = append(runIDs, item.RunID)
		}
		addProject(item.ProjectID)
	}
	for _, item := range projectChats {
		addProject(item.ProjectID)
	}
	runProjects, err := h.repo.RunProjectIDs(runIDs)
	if err != nil {
		c.JSON(500, gin.H{"error": "读取对话失败"})
		return
	}
	projects, err := h.repo.ProjectMemberships(projectIDs)
	if err != nil {
		c.JSON(500, gin.H{"error": "读取对话失败"})
		return
	}
	allowedProjects := make(map[string]bool, len(projects))
	if len(projects) > 0 {
		platformAdmin := h.isPlatformAdmin(c.Request)
		for id, project := range projects {
			allowedProjects[id] = workbenchProjectAllowsUser(project, current.ID, platformAdmin)
		}
	}
	out := visibleAssistantConversations(append(append(items, shared...), projectChats...), current.ID, sharedIDs, runProjects, allowedProjects)
	out = assistantSessionsForSurface(out, strings.TrimSpace(c.Query("surface")), strings.TrimSpace(c.Query("workflowId")), strings.TrimSpace(c.Query("projectId")), current.ID)
	ids := make([]string, 0, len(out))
	for _, item := range out {
		ids = append(ids, item.ID)
	}
	statuses := h.repo.AssistantGenerationStatuses(current.ID, ids)
	for i := range out {
		out[i].GenerationStatus = "idle"
		out[i].GenerationID = ""
		out[i].Unread = false
		if state, ok := statuses[out[i].ID]; ok {
			out[i].GenerationStatus = state.Status
			// The list only projects a late heartbeat as interrupted; the row
			// still says running. A turn this process is executing is running.
			// A row actually written as interrupted is reported as stored.
			if state.Stale && generationExecutingHere(state.ID) {
				out[i].GenerationStatus = "running"
			}
			out[i].GenerationID = state.ID
			// A reply that completed while the reader was elsewhere stays
			// unread until they open the conversation (Codex's blue dot).
			out[i].Unread = state.Status == "completed" && state.FinishedAt != nil && !state.Seen &&
				assistantSessionIncludesUser(out[i], current.ID)
		}
	}
	if issueID := c.GetString("assistantIssueID"); issueID != "" {
		filtered := make([]assistantConversation, 0)
		for _, item := range out {
			linked := item.IssueID == issueID
			if item.Shared && item.RunID != "" {
				if run, ok := h.repo.RunState(item.RunID); ok {
					linked = run.ExecutionContext.IssueID == issueID
				}
			}
			if linked {
				filtered = append(filtered, item)
			}
		}
		out = filtered
	}
	if messageQuery != "" {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		matches, err := h.repo.MatchAssistantMessages(ctx, out, messageQuery)
		if err != nil {
			c.JSON(500, gin.H{"error": "搜索会话消息失败，请重试"})
			return
		}
		filtered := out[:0]
		for _, item := range out {
			if matches[item.ID] {
				filtered = append(filtered, item)
			}
		}
		out = filtered
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	for i := range out {
		out[i] = sanitizeAssistantSessionForViewer(out[i], current.ID)
	}
	c.JSON(200, decorateRunSessions(h.repo, out))
}

// visibleAssistantConversations deduplicates candidates by ID (keeping the
// first occurrence) and drops the ones userID may not see in the session list.
// sharedIDs holds the IDs of cross-user shared records, runProjects maps a run
// to its owning project and allowedProjects records project access.
func visibleAssistantConversations(candidates []assistantConversation, userID int64, sharedIDs map[string]bool, runProjects map[string]string, allowedProjects map[string]bool) []assistantConversation {
	seen := map[string]bool{}
	out := make([]assistantConversation, 0, len(candidates))
	for _, item := range candidates {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		if item.Shared {
			// As in conversationScope, only valid shared records use project
			// authorization; other owned rows retain the private-session fallback.
			if sharedIDs[item.ID] && (item.ProjectID == "" || runProjects[item.RunID] != item.ProjectID || !allowedProjects[item.ProjectID]) {
				continue
			}
		} else if item.RunID != "" {
			if sharedIDs[repo.RunAssistantSessionID(item.RunID)] {
				continue
			}
		} else if item.UserID != userID && !allowedProjects[item.ProjectID] {
			// Other members' project conversations require current membership.
			continue
		}
		out = append(out, item)
	}
	return out
}

func (h *assistantHandlers) archiveSession(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	ownerID, _, err := h.conversationScope(c, c.Param("id"), "", "", user.ID)
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	if _, ok := h.repo.SharedAssistantSession(c.Param("id")); ok {
		c.JSON(403, gin.H{"error": "共享 LOOP 会话不能个人归档"})
		return
	}
	var body struct {
		Archived *bool `json:"archived"`
	}
	if !decode(c, &body) {
		return
	}
	if body.Archived == nil {
		c.JSON(400, gin.H{"error": "请提供归档状态"})
		return
	}
	if err := h.repo.SetAssistantSessionArchived(ownerID, c.Param("id"), *body.Archived); err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (h *assistantHandlers) renameSession(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	session, found := h.repo.AssistantSessionMetadata(c.Param("id"))
	if !found || (!session.Shared && !repo.ProjectSharedAssistantSession(session) && session.UserID != current.ID) {
		c.JSON(404, gin.H{"error": repo.ErrAssistantSessionNotFound.Error()})
		return
	}
	if !h.workbenchProjectAllowed(c, session.ProjectID, current.ID) {
		c.JSON(403, gin.H{"error": "无权修改此会话"})
		return
	}
	if session.Shared {
		c.JSON(403, gin.H{"error": repo.ErrAssistantSessionTitleLocked.Error()})
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !decode(c, &body) {
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		c.JSON(400, gin.H{"error": "请输入会话名称"})
		return
	}
	if utf8.RuneCountInString(title) > 128 {
		c.JSON(400, gin.H{"error": "会话名称最多 128 个字符"})
		return
	}
	switch err := h.repo.SetAssistantSessionTitle(session.UserID, session.ID, session.ProjectID, title); {
	case errors.Is(err, repo.ErrAssistantSessionNotFound):
		c.JSON(404, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrAssistantSessionTitleLocked):
		c.JSON(403, gin.H{"error": err.Error()})
	case errors.Is(err, repo.ErrAssistantSessionProjectChanged):
		c.JSON(409, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(500, gin.H{"error": "保存会话名称失败"})
	default:
		c.JSON(200, gin.H{"title": title, "titleEdited": true})
	}
}

// markSessionRead records the reply the reader has seen in a conversation, so
// the history list stops marking it unread on every device. An older reply
// is ignored: only the latest one carries a mark.
func (h *assistantHandlers) markSessionRead(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	ownerID, _, _, err := h.conversationReadScope(c, id, current.ID)
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	var body struct {
		GenerationID string `json:"generationId"`
	}
	if !decode(c, &body) {
		return
	}
	body.GenerationID = strings.TrimSpace(body.GenerationID)
	if body.GenerationID == "" || len(body.GenerationID) > 64 {
		c.JSON(400, gin.H{"error": "请提供回复 ID"})
		return
	}
	recorded, err := h.repo.MarkAssistantSessionRead(current.ID, ownerID, id, body.GenerationID)
	if errors.Is(err, repo.ErrAssistantReplyNotFound) {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "记录已读失败"})
		return
	}
	c.JSON(200, gin.H{"ok": true, "recorded": recorded})
}

// assistantSessionIncludesUser matches the sidebar's "仅我参与的对话": the
// people a transcript names, or its owner while it names nobody. A
// colleague's conversation the reader never joined is not news to them.
func assistantSessionIncludesUser(item domain.AssistantSession, userID int64) bool {
	if len(item.Participants) == 0 {
		return item.UserID == userID
	}
	for _, participant := range item.Participants {
		if participant.ID == userID {
			return true
		}
	}
	return false
}

func (h *assistantHandlers) session(c *gin.Context) {
	current, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录后使用 AI 助手"})
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	var ownerID int64
	var shared, readOnly bool
	var err error
	if c.Request.Method == "GET" {
		ownerID, shared, readOnly, err = h.conversationReadScope(c, id, current.ID)
	} else {
		ownerID, shared, err = h.conversationScope(c, id, "", "", current.ID)
	}
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	switch c.Request.Method {
	case "GET":
		mode := c.Query("view")
		if mode == "activity" {
			h.sessionActivity(c, ownerID, id)
			return
		}
		recent := mode == "recent"
		var item assistantConversation
		var messageTotal int
		var err error
		if mode == "title" {
			session, found := h.repo.AssistantSessionMetadata(id)
			if !found || session.UserID != ownerID {
				c.JSON(404, gin.H{"error": "对话不存在"})
				return
			}
			header := decorateRunSessionView(h.repo, session)
			c.JSON(200, gin.H{"id": header.ID, "title": header.Title, "displayTitle": header.DisplayTitle, "titleEdited": header.TitleEdited, "titleGenerated": header.TitleGenerated})
			return
		}
		if recent {
			item, messageTotal, err = loadAssistantConversationRecent(h.repo, ownerID, id, assistantRecentMessages)
		} else {
			item, err = loadAssistantConversation(h.repo, ownerID, id)
		}
		if err != nil {
			c.JSON(404, gin.H{"error": "对话不存在"})
			return
		}
		partial := recent && messageTotal > len(item.Messages)
		// offset is the stored index of the first message in a recent tail, so
		// the client can keep message positions (and the ids derived from them)
		// stable when the full transcript replaces the tail.
		offset := 0
		if partial {
			offset = messageTotal - len(item.Messages)
		}
		if !partial && !item.Shared && !readOnly && materializeWorkspaceImages(ownerID, &item, func() bool {
			job, ok := h.readGeneration(ownerID, id)
			return !ok || job.Status != "running"
		}) {
			// Another tab can send a turn during the filesystem scan. Publish
			// the recovered media only if we still have that exact transcript.
			saved, err := h.repo.SetAssistantSessionMedia(ownerID, id, item.UpdatedAt, item.Messages)
			if err != nil || !saved {
				h.queueConversationAttachments(item)
			}
			item, err = loadAssistantConversation(h.repo, ownerID, id)
			if err != nil {
				c.JSON(404, gin.H{"error": "对话不存在"})
				return
			}
		}
		if recent || mode == "transcript" {
			for i := range item.Messages {
				previewAssistantActivity(&item.Messages[i])
			}
		}
		item.Executor = h.forkExecutor(c, item, current.ID)
		item = sanitizeAssistantSessionForViewer(item, current.ID)
		if readOnly {
			project, _ := h.repo.Project(item.ProjectID)
			c.JSON(200, readOnlyConversation{AssistantSession: item, ReadOnly: true, ProjectName: project.Name, MessagesPartial: partial, MessagesOffset: offset})
			return
		}
		if shared {
			if run, ok := h.repo.RunState(item.RunID); ok {
				item.IssueID = run.ExecutionContext.IssueID
			}
		}
		view := decorateRunSessionView(h.repo, item)
		view.MessagesPartial = partial
		view.MessagesOffset = offset
		if item.IssueID != "" && item.RunID == "" && !item.Shared {
			_, available := h.workbenchIssue(item.ProjectID, item.IssueID)
			view.IssueUnavailable = !available
		}
		c.JSON(200, view)
	case "PUT":
		if job, ok := h.readGeneration(ownerID, id); ok && job.Status == "running" {
			c.JSON(409, gin.H{"error": "生成期间不能改写会话"})
			return
		}
		existing, _ := loadAssistantConversation(h.repo, ownerID, id)
		var body struct {
			assistantConversation
			Effort          *string `json:"effort"`
			ApprovalUserID  int64   `json:"approvalUserId"`
			MessagesPartial bool    `json:"messagesPartial"`
		}
		if !decodeLimit(c, &body, assistantRequestBodyLimit) || !requireAssistantApprovalUser(c, current.ID, body.ApprovalUserID) {
			return
		}
		if body.MessagesPartial {
			// A view=recent response holds only the tail. Saving it back would
			// drop every earlier turn of the stored transcript.
			c.JSON(409, gin.H{"error": "会话历史尚未加载完整，请稍候再试"})
			return
		}
		conv := body.assistantConversation
		// A metadata-only bind can use the latest history, but a version
		// from an existing session must never create a new one after deletion.
		legacy := conv.Messages != nil && conv.UpdatedAt.IsZero()
		stale := !conv.UpdatedAt.IsZero() && (existing.ID == "" || conv.Messages != nil && !conv.UpdatedAt.Equal(existing.UpdatedAt))
		if stale || legacy && len(conv.Messages) < len(existing.Messages) {
			assistantSessionVersionConflict(c)
			return
		}
		if !restoreAssistantActivities(conv.Messages, existing.Messages) {
			c.JSON(409, gin.H{"error": "会话执行记录已更新，请重新打开后保存"})
			return
		}
		if conv.Messages == nil && existing.ID != "" {
			// A metadata update (such as binding a project) may omit messages;
			// the stored transcript stays as it is.
			conv.Messages = existing.Messages
		}
		if conv.ProjectID == "" {
			conv.ProjectID = existing.ProjectID
		}
		if existing.ID != "" {
			// Existing bindings are server-owned and modified only through the
			// dedicated /knowledge endpoint; keep historical refs even if a
			// connector was later disabled or deleted so receipts can still save.
			conv.KnowledgeRefs = existing.KnowledgeRefs
		} else if err := h.validateUserKnowledgeRefs(current.ID, conv.KnowledgeRefs); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		conv.KnowledgeRestricted = existing.KnowledgeRestricted || len(conv.KnowledgeRefs) > 0
		conv.RuntimeMode = existing.Mode()
		conv.ExecutionTargetLocked = existing.ExecutionLocked()
		if existing.ID != "" && existing.ExecutionLocked() {
			if conv.ExecutionTarget != nil && *conv.ExecutionTarget != existing.Execution() {
				c.JSON(409, gin.H{"error": repo.ErrAssistantExecutionLocked.Error()})
				return
			}
			conv.ExecutionTarget = existing.ExecutionTarget
		} else {
			var targetErr error
			conv.ExecutionTarget, targetErr = h.newExecutionTarget(current.ID, conv.ProjectID, draftExecutionTarget(existing, conv.ExecutionTarget))
			if targetErr != nil {
				c.JSON(400, gin.H{"error": targetErr.Error()})
				return
			}
		}
		// Origin markers are server-owned: a transcript update cannot relabel a
		// scheduled conversation as chat (or the other way around).
		conv.Source = existing.Source
		conv.TaskID = existing.TaskID
		// Bindings and existing environment choices are server-owned. This general
		// transcript endpoint cannot swap a workspace or bypass the sandbox setter.
		conv.WorkspaceRunID = existing.WorkspaceRunID
		if existing.ID != "" {
			conv.SandboxProfileID = existing.SandboxProfileID
		}
		if existing.ID == "" && conv.SandboxProfileID != "" {
			profile, err := h.repo.ConversationSandbox(conv.ProjectID, conv.SandboxProfileID)
			if err != nil {
				c.JSON(400, gin.H{"error": err.Error()})
				return
			}
			conv.SandboxProfileID = profile.ID
		}
		conv.Effort = existing.Effort
		if body.Effort != nil {
			conv.Effort = *body.Effort
		}
		if existing.ID != "" {
			conv.TitleEdited = false
		}
		if existing.ID != "" && conv.Title != "" && conv.Title != existing.Title {
			// A client that still has the first-prompt title must not undo the
			// summary or mark the session as renamed by the user.
			if existing.TitleGenerated && assistantPromptTitleMatches(existing, conv.Title) {
				conv.Title = existing.Title
				conv.TitleGenerated = true
			} else {
				conv.TitleEdited = true
			}
		}
		conv.ID = assistantRecordID(id)
		conv.Shared = existing.Shared
		if !existing.Shared && conv.ProjectID != "" {
			if !h.workbenchProjectAllowed(c, conv.ProjectID, current.ID) {
				c.JSON(403, gin.H{"error": "无权绑定此项目"})
				return
			}
			if existing.ProjectID != "" && existing.ProjectID != conv.ProjectID {
				c.JSON(409, gin.H{"error": "会话已绑定其他项目，请新建会话或创建分支"})
				return
			}
		}
		if shared {
			if err := sharedReceiptUpdate(existing, conv, current.ID, current.LoginName); err != nil {
				c.JSON(409, gin.H{"error": err.Error()})
				return
			}
			conv.RunID = existing.RunID
			conv.ProjectID = existing.ProjectID
			if existing.Shared {
				conv.Title = existing.Title
			}
		}
		conv.UpdatedAt = time.Time{}
		if conv.Title == "" {
			conv.Title = existing.Title
		}
		if conv.RunID == "" {
			conv.RunID = existing.RunID
		}
		if existing.ID != "" {
			conv.ProjectCredentialIDs = existing.ProjectCredentialIDs
		} else if len(conv.ProjectCredentialIDs) > 0 {
			if !h.validateSessionProjectCredentials(c, conv, current.ID) {
				return
			}
		}
		oldExecutor := h.forkExecutor(c, existing, current.ID)
		if conv.Executor == "" {
			conv.Executor = oldExecutor
		}
		if existing.ID != "" {
			// The dedicated issue endpoint validates new bindings. A transcript
			// update can keep the old binding even if its target disappeared.
			conv.IssueID = existing.IssueID
		} else if err := h.validateSessionIssue(c, conv.ProjectID, conv.IssueID, current.ID); err != nil {
			c.JSON(403, gin.H{"error": err.Error()})
			return
		}
		// Existing author identities are immutable on receipt/title updates.
		for i := range conv.Messages {
			if i < len(existing.Messages) {
				conv.Messages[i].AuthorID = existing.Messages[i].AuthorID
				conv.Messages[i].AuthorName = existing.Messages[i].AuthorName
			} else if conv.Messages[i].Role == "user" {
				conv.Messages[i].AuthorID = current.ID
				conv.Messages[i].AuthorName = current.LoginName
			}
		}
		if legacy && !shared && legacyAssistantReceiptConflict(existing.Messages, conv.Messages) {
			assistantSessionVersionConflict(c)
			return
		}
		if conv.Model == "" {
			conv.Model = existing.Model
		}
		model := assistantRequestModel(conv.Executor, conv.Model)
		engine, modelID := assistantModelEngine(model)
		oldEngine, oldModelID := assistantModelEngine(assistantRequestModel(oldExecutor, existing.Model))
		// Metadata edits can keep historical settings after the model catalog changes.
		if engine != oldEngine || modelID != oldModelID || conv.Effort != existing.Effort {
			editor, _ := h.repo.User(current.ID)
			if engine == assistantEngineCodeBuddy {
				editor, _, _ = h.assistantChatUser(editor)
			}
			loginRunner := h.assistantLoginRunner(current.ID, conv.ExecutionTarget, engine)
			if _, err := h.resolveAssistantTurnModel(c.Request.Context(), editor, model, conv.Effort, loginRunner); err != nil {
				c.JSON(400, gin.H{"error": err.Error()})
				return
			}
		}
		var saveErr error
		if shared {
			saveErr = h.repo.PutSharedAssistantReceipt(ownerID, conv, existing)
		} else {
			saveErr = h.repo.PutAssistantSessionAtVersion(ownerID, prepareAssistantConversation(conv), &existing)
		}
		if saveErr != nil {
			if errors.Is(saveErr, repo.ErrAssistantSessionVersion) {
				assistantSessionVersionConflict(c)
				return
			}
			if errors.Is(saveErr, repo.ErrAssistantExecutionLocked) || errors.Is(saveErr, repo.ErrAssistantPersonalWorkspaceProject) {
				c.JSON(409, gin.H{"error": saveErr.Error()})
				return
			}
			c.JSON(500, gin.H{"error": "保存对话失败"})
			return
		}
		stored, err := loadAssistantConversation(h.repo, ownerID, conv.ID)
		if err != nil {
			c.JSON(500, gin.H{"error": "保存对话失败"})
			return
		}
		c.JSON(200, sanitizeAssistantSessionForViewer(stored, current.ID))
	case "DELETE":
		if shared {
			_, project := h.repo.ProjectAssistantSession(id)
			if !project {
				c.JSON(403, gin.H{"error": "共享 LOOP 会话随运行保留，不能个人删除"})
				return
			}
		}
		if job, ok := h.readGeneration(ownerID, id); ok && job.Status == "running" {
			c.JSON(409, gin.H{"error": "请先停止生成后删除会话"})
			return
		}
		if err := h.deleteConversation(ownerID, id); err != nil {
			c.JSON(404, gin.H{"error": "对话不存在"})
			return
		}
		c.JSON(200, gin.H{"ok": true})
	default:
		c.JSON(405, gin.H{"error": "method not allowed"})
	}
}

func assistantSessionVersionConflict(c *gin.Context) {
	c.JSON(409, gin.H{"error": repo.ErrAssistantSessionVersion.Error(), "code": "session_version_conflict"})
}

// Without a version, a new receipt must match the stored history except for
// the receipt fields themselves. Ordinary legacy history saves (including
// ones carrying earlier, unchanged receipts) are not receipt submissions.
func legacyAssistantReceiptConflict(stored, incoming []assistantMessage) bool {
	receipt, changed := false, false
	for i, message := range incoming {
		var old assistantMessage
		if i < len(stored) {
			old = stored[i]
		}
		if message.Role == "user" && message.Content != old.Content && strings.HasPrefix(message.Content, "已通过 MCP 执行 ") {
			receipt = true
			if i >= len(stored) {
				continue
			}
		}
		if message.Role == "assistant" && (old.Role != message.Role || old.Content != message.Content) {
			if saved, matches := legacyDraftReceipt(old.Content, message.Content); saved {
				if !matches {
					return true
				}
				receipt = true
				message.Content = old.Content
			}
		}
		if !reflect.DeepEqual(old, message) {
			changed = true
		}
	}
	return receipt && (changed || len(stored) == 0)
}

func legacyDraftReceipt(before, after string) (receipt, matches bool) {
	parse := func(content string) (map[string]any, []any) {
		var reply map[string]any
		decoder := json.NewDecoder(strings.NewReader(content))
		decoder.UseNumber()
		if decoder.Decode(&reply) != nil {
			return nil, nil
		}
		drafts, _ := reply["drafts"].([]any)
		return reply, drafts
	}
	saved := func(d map[string]any) bool {
		return d["saved"] == true || d["savedId"] != nil || d["savedResult"] != nil
	}
	old, previous := parse(before)
	next, drafts := parse(after)
	for i, raw := range drafts {
		draft, _ := raw.(map[string]any)
		if !saved(draft) {
			continue
		}
		receipt = true
		if i >= len(previous) {
			return true, false
		}
		original, _ := previous[i].(map[string]any)
		// An already recorded result is part of the history, not editable.
		if !saved(original) {
			for _, key := range []string{"saved", "savedId", "savedResult"} {
				delete(draft, key)
				delete(original, key)
			}
		}
	}
	return receipt, receipt && reflect.DeepEqual(old, next)
}

func assistantSessionBase() string {
	if override := strings.TrimSpace(os.Getenv("AGENTFLOW_ASSISTANT_SESSION_DIR")); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".agentflow", "assistant")
}

func assistantSessionRoot(userID int64) string {
	return filepath.Join(assistantSessionBase(), strconv.FormatInt(userID, 10))
}

// assistantConversationBase holds the native conversation roots. They are
// bind-mounted into Docker workspaces, so a platform that reaches the daemon
// through docker.sock must keep them at a path the daemon's host has too.
func assistantConversationBase() string {
	if override := strings.TrimSpace(os.Getenv("AGENTFLOW_CONVERSATION_DIR")); override != "" {
		return override
	}
	return assistantSessionBase()
}

// assistantConversationRoot is the CLI root (home and ws) of one personal
// conversation. It is keyed by owner and session, so a reused session ID can
// never reach another user's native state.
func assistantConversationRoot(userID int64, sessionID string) string {
	sum := sha256.Sum256([]byte(strconv.FormatInt(userID, 10) + "/" + sessionID))
	return filepath.Join(assistantConversationBase(), "conversations", hex.EncodeToString(sum[:]))
}

func assistantCLIHome(userID int64) string {
	return filepath.Join(assistantSessionRoot(userID), "home")
}

func assistantCLIWorkspaceForUser(userID int64) string {
	return filepath.Join(assistantSessionRoot(userID), "ws")
}

func ensureAssistantSessionDirs(userID int64) error {
	for _, dir := range []string{assistantCLIHome(userID), filepath.Join(assistantCLIHome(userID), "tmp"), assistantCLIWorkspaceForUser(userID)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func newAssistantSessionID() string {
	// Sessions and generation diagnostics share this ID generator. Wall
	// clocks can repeat across concurrent requests and API instances.
	return "af" + strings.ToLower(rand.Text())
}

func assistantRecordID(id string) string {
	id = filepath.Base(strings.TrimSpace(id))
	if id == "" || id == "." || id == ".." {
		return ""
	}
	return id
}

// assistantTitleLimit is how many runes a stored conversation title keeps.
// Titles longer than this lose their tail, so callers that put distinguishing
// data at the end (a scheduled run's start time) must budget for it.
const assistantTitleLimit = 36

func saveAssistantConversation(st *repo.Store, userID int64, conv assistantConversation) error {
	if st == nil {
		return os.ErrInvalid
	}
	return st.PutAssistantSession(userID, prepareAssistantConversation(conv))
}

func prepareAssistantConversation(conv assistantConversation) assistantConversation {
	if conv.ID == "" {
		conv.ID = newAssistantSessionID()
	}
	if strings.TrimSpace(conv.Title) == "" {
		for _, m := range conv.Messages {
			if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
				conv.Title = strings.TrimSpace(m.Content)
				break
			}
		}
		if conv.Title == "" {
			conv.Title = "新对话"
		}
	}
	if runes := []rune(conv.Title); len(runes) > assistantTitleLimit {
		conv.Title = string(runes[:assistantTitleLimit]) + "…"
	}
	return conv
}

func loadAssistantConversation(st *repo.Store, userID int64, id string) (assistantConversation, error) {
	if st == nil {
		return assistantConversation{}, os.ErrNotExist
	}
	item, ok := st.AssistantSession(userID, id)
	if !ok {
		return assistantConversation{}, os.ErrNotExist
	}
	return item, nil
}

func loadAssistantConversationRecent(st *repo.Store, userID int64, id string, limit int) (assistantConversation, int, error) {
	if st == nil {
		return assistantConversation{}, 0, os.ErrNotExist
	}
	item, total, ok := st.AssistantSessionRecent(userID, id, limit)
	if !ok {
		return assistantConversation{}, 0, os.ErrNotExist
	}
	return item, total, nil
}

func listAssistantConversations(st *repo.Store, userID int64) ([]assistantConversation, error) {
	if st == nil {
		return nil, os.ErrInvalid
	}
	return st.ListAssistantSessions(userID), nil
}

func deleteAssistantConversation(st *repo.Store, userID int64, id string) error {
	id = assistantRecordID(id)
	if st == nil || id == "" {
		return os.ErrNotExist
	}
	err := st.DeleteAssistantSession(userID, id)
	deleteAssistantCLISession(userID, id)
	if err != nil {
		return os.ErrNotExist
	}
	// Session ids are unique across owners, so once the owner's row is gone no
	// participant can open the shared root again.
	_ = os.RemoveAll(assistantSharedSessionRoot(id))
	return nil
}

func deleteAssistantCLISession(userID int64, id string) {
	if id == "" || id == "." || id == ".." {
		return
	}
	_ = os.RemoveAll(assistantConversationRoot(userID, id))
	for _, root := range []string{
		filepath.Join(assistantCLIHome(userID), ".codebuddy", "projects"),
		filepath.Join(assistantCLIHome(userID), ".codebuddy", "sessions"),
	} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == root {
					return err
				}
				return nil
			}
			if path == root {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !assistantCLISessionName(d.Name(), id) {
				return nil
			}
			_ = os.RemoveAll(path)
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
	}
}

func assistantCLISessionName(name, id string) bool {
	return name == id || strings.HasPrefix(name, id+".")
}

func (h *assistantHandlers) sessionKnowledge(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	id := c.Param("id")
	owner, _, err := h.conversationScope(c, id, "", "", user.ID)
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	s, ok := h.repo.AssistantSession(owner, id)
	if !ok || s.RunID != "" {
		c.JSON(400, gin.H{"error": "请选择普通对话"})
		return
	}
	if owner != user.ID {
		c.JSON(403, gin.H{"error": "仅会话创建者可修改个人知识库引用"})
		return
	}
	var body struct {
		Refs *[]domain.KnowledgeRef `json:"knowledgeRefs"`
	}
	if !decode(c, &body) {
		return
	}
	if body.Refs == nil {
		c.JSON(400, gin.H{"error": "缺少知识库引用列表"})
		return
	}
	if err := h.validateUserKnowledgeRefs(user.ID, *body.Refs); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := h.repo.SetAssistantSessionKnowledge(owner, id, *body.Refs); err != nil {
		respond(c, err)
		return
	}
	saved, _ := h.repo.AssistantSession(owner, id)
	c.JSON(200, saved)
}

// sanitizeAssistantSessionForViewer strips the creator's personal knowledge
// connector bindings when returning a session to another viewer (for example,
// another project member reading or updating a shared project conversation).
func sanitizeAssistantSessionForViewer(s domain.AssistantSession, viewerID int64) domain.AssistantSession {
	if s.UserID != viewerID {
		s.KnowledgeRefs = nil
	}
	return s
}

func (h *assistantHandlers) validateUserKnowledgeRefs(uid int64, refs []domain.KnowledgeRef) error {
	return validateUserKnowledgeRefsWithDeps(h.deps, uid, refs)
}

func (h *runsHandlers) validateUserKnowledgeRefs(uid int64, refs []domain.KnowledgeRef) error {
	return validateUserKnowledgeRefsWithDeps(h.deps, uid, refs)
}

func validateUserKnowledgeRefsWithDeps(d *deps, uid int64, refs []domain.KnowledgeRef) error {
	if len(refs) == 0 {
		return nil
	}
	if err := domain.ValidateKnowledgeRefs(refs); err != nil {
		return err
	}
	if d == nil {
		return nil
	}
	svc := d.knowledgeService()
	if svc == nil {
		return nil
	}
	for _, ref := range refs {
		conn, ok := svc.GetConnector(uid, ref.ConnectorID)
		if !ok || !conn.Enabled {
			return fmt.Errorf("所选知识库连接器 %s 不存在、已停用或不属于当前用户", ref.ConnectorID)
		}
	}
	return nil
}
