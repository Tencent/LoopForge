package httpapi

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"

	"github.com/gin-gonic/gin"
)

const (
	issueListMaxLimit     = 200
	issueListDefaultLimit = 50
)

type issueListPage struct {
	Items   []issueDeletionView `json:"items"`
	Total   int                 `json:"total"`
	Offset  int                 `json:"offset"`
	Limit   int                 `json:"limit"`
	HasMore bool                `json:"hasMore"`
}

// issuesHandlers 依赖 tasks（列表/详情触发任务状态同步）与 stream（发起 clarify）。
type issuesHandlers struct {
	*deps
	tasks  *tasksHandlers
	stream *streamHandlers
}

func (h issuesHandlers) importTAPD(c *gin.Context) {
	var req struct {
		ProjectID          string            `json:"projectId"`
		URL                string            `json:"url"`
		WorkflowID         string            `json:"workflowId"`
		RepositoryID       string            `json:"repositoryId"`
		RepositoryIDs      []string          `json:"repositoryIds"`
		BaseBranch         *string           `json:"baseBranch"`
		RepositoryBranches map[string]string `json:"repositoryBranches"`
	}
	if !decode(c, &req) {
		return
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.ProjectID == "" || strings.TrimSpace(req.URL) == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "projectId and url are required"})
		return
	}
	if _, err := tracker.ParseTAPDStoryURL(req.URL); err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, ok := h.repo.Project(req.ProjectID); !ok {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "project not found"})
		return
	}
	if !h.requireProjectWriter(c, req.ProjectID) {
		return
	}
	ids := tapdImportRepositoryIDs(req.RepositoryID, req.RepositoryIDs)
	if len(ids) == 0 {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "请至少选择一个代码仓库"})
		return
	}
	probe := domain.Issue{ProjectID: req.ProjectID, RepositoryIDs: ids, RepositoryID: ids[0], RepositoryBranches: req.RepositoryBranches}
	if req.BaseBranch != nil {
		probe.BaseBranch = *req.BaseBranch
	}
	if err := h.bindIssueRepositories(&probe); err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if h.sync == nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "TAPD 同步未配置"})
		return
	}
	h.configureSync(h.repo.SyncConfig())
	var fallbackUserID int64
	if current, ok := h.requestUser(c.Request, true); ok {
		fallbackUserID = current.ID
	}
	// A fresh import names no LOOP, so the store binds the project's default
	// LOOP while upserting the story. Check that default before anything is
	// written, the way the create path checks the playbook's pick; a story
	// that already carries a LOOP keeps it and is reported on dispatch
	// instead, like an unchanged legacy binding.
	if strings.TrimSpace(req.WorkflowID) == "" {
		if imported, found := h.sync.FindTAPDRecord(h.repo, req.URL); !found || strings.TrimSpace(imported.WorkflowID) == "" {
			if project, ok := h.repo.Project(req.ProjectID); ok && strings.TrimSpace(project.WorkflowID) != "" {
				if err := requireWorkflowInIssueProject(h.repo, project.WorkflowID, req.ProjectID); err != nil {
					playbook := ""
					if book, ok := project.DefaultPlaybook(); ok {
						playbook = strings.TrimSpace(book.Name)
						if playbook == "" {
							playbook = book.ID
						}
					}
					respond(c, playbookScopeError(playbook, err))
					return
				}
			}
		}
	}
	issue, err := h.sync.ImportTAPDStory(h.repo, req.ProjectID, req.URL, fallbackUserID)
	if err != nil {
		respond(c, err)
		return
	}
	previous := issue
	if err := h.assignIssueWorkflow(&issue, req.WorkflowID); err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.bindRequirementPlaybook(&issue)
	h.applyTAPDImportRepositories(&issue, previous, probe, req.BaseBranch != nil || req.RepositoryBranches != nil)
	if err := h.bindIssueRepositories(&issue); err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	h.invalidateIssueClarifySessionOnRepositoryChange(&issue, previous)
	if err := h.repo.PutIssue(issue); err != nil {
		respond(c, err)
		return
	}
	stored, _ := h.repo.Issue(issue.ID)
	c.JSON(http.StatusOK, stored)
}

// tapdImportRepositoryIDs trims and deduplicates the requested repositories,
// keeping their order. The legacy single repository goes first when it is not
// already listed.
func tapdImportRepositoryIDs(primary string, ids []string) []string {
	out := make([]string, 0, len(ids)+1)
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if id := strings.TrimSpace(primary); id != "" && !seen[id] {
		out = append([]string{id}, out...)
	}
	return out
}

// applyTAPDImportRepositories writes the validated repository selection back
// onto the imported issue. Explicit branches from the request win; otherwise
// branches are inherited from the previously stored issue.
func (h issuesHandlers) applyTAPDImportRepositories(issue *domain.Issue, previous, probe domain.Issue, explicitBranches bool) {
	if explicitBranches || issue.RepositoryID != probe.RepositoryID {
		issue.BaseBranch = probe.BaseBranch
	}
	issue.RepositoryIDs = probe.RepositoryIDs
	issue.RepositoryID = probe.RepositoryID
	if explicitBranches {
		issue.RepositoryBranches = probe.RepositoryBranches
	} else {
		h.inheritIssueRepositoryBranches(issue, previous)
		h.normalizeLegacyIssueBaseBranch(issue)
	}
}

func (h issuesHandlers) issues(c *gin.Context) {
	r := c.Request
	if r.Method == http.MethodGet {
		h.tasks.syncTasks()
		items := filterIssues(h.repo.Issues(), issueListQuery{
			ProjectID: strings.TrimSpace(c.Query("projectId")),
			Status:    strings.TrimSpace(c.Query("status")),
			Source:    strings.TrimSpace(c.Query("source")),
			Q:         strings.TrimSpace(c.Query("q")),
			Assignee:  strings.TrimSpace(c.Query("assignee")),
		})
		if allowedProjects, restricted := h.visibleProjectIDSet(r); restricted {
			visible := make([]domain.Issue, 0, len(items))
			for _, item := range items {
				if item.ProjectID == "" || allowedProjects[item.ProjectID] {
					visible = append(visible, item)
				}
			}
			items = visible
		}
		// The list keeps the compact audit summaries. Full field values are
		// only needed by the detail drawer.
		for index := range items {
			operations := slices.Clone(items[index].Operations)
			for op := range operations {
				operations[op].Changes = nil
			}
			items[index].Operations = operations
		}
		if _, ok := c.GetQuery("limit"); !ok {
			views, err := h.issueDeletionViews(items)
			if err != nil {
				respond(c, err)
				return
			}
			c.JSON(200, views)
			return
		}
		limit, err := parseIssueListInt(c.Query("limit"), issueListDefaultLimit)
		if err != nil {
			c.JSON(400, gin.H{"error": "limit 必须是整数"})
			return
		}
		if limit < 1 {
			limit = issueListDefaultLimit
		}
		if limit > issueListMaxLimit {
			limit = issueListMaxLimit
		}
		offset := 0
		if raw, exists := c.GetQuery("offset"); exists && strings.TrimSpace(raw) != "" {
			offset, err = parseIssueListInt(raw, 0)
			if err != nil || offset < 0 {
				c.JSON(400, gin.H{"error": "offset 必须是非负整数"})
				return
			}
		}
		total := len(items)
		if offset > total {
			offset = total
		}
		end := offset + limit
		if end > total {
			end = total
		}
		page := items[offset:end]
		if page == nil {
			page = []domain.Issue{}
		}
		views, err := h.issueDeletionViews(page)
		if err != nil {
			respond(c, err)
			return
		}
		c.JSON(200, issueListPage{Items: views, Total: total, Offset: offset, Limit: limit, HasMore: end < total})
		return
	}
	if r.Method == http.MethodPut || r.Method == http.MethodPost {
		var req issueWriteRequest
		imageFiles, attachmentFiles, ok := decodeIssueWrite(c, &req)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if !ok {
			return
		}
		v := req.Issue
		v.Operations = nil
		branchesProvided := v.RepositoryBranches != nil
		existing, found := h.repo.Issue(v.ID)
		// Only a conversation workspace records which conversation created a
		// requirement, and deleting that conversation may delete the
		// requirement with it, so a client cannot set or move it.
		v.ConversationSessionID = ""
		if found {
			v.ConversationSessionID = existing.ConversationSessionID
		}
		if !v.Clarification.StartedAt.IsZero() && v.Clarification.StartedAt.After(time.Now().UTC().Add(time.Minute)) {
			c.JSON(http.StatusBadRequest, map[string]string{"error": "澄清开始时间不能晚于当前时间"})
			return
		}
		if req.TapdID != nil {
			v.TapdID = strings.TrimSpace(*req.TapdID)
		} else if found {
			v.TapdID = existing.TapdID
		}
		if found {
			if !h.requireProjectWriter(c, v.ProjectID, existing.ProjectID) {
				return
			}
			v = mergeIssueEdit(v, existing)
		} else if !h.requireProjectWriter(c, v.ProjectID) {
			return
		}
		// A client may pick the id of a new requirement; only an existing one
		// takes attachments through its own attachment endpoint.
		if (len(imageFiles) > 0 || len(attachmentFiles) > 0) && (found || (req.SyncTarget != "" && !strings.EqualFold(req.SyncTarget, "local"))) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "附件只能随新需求一起保存到平台"})
			return
		}
		// Clients such as the AI assistant echo a fetched issue back. Resending
		// the stored branch is not a new selection, so legacy records holding a
		// shared branch normalize below instead of failing validation.
		if found && req.BaseBranch != nil && strings.TrimSpace(*req.BaseBranch) != "" && strings.TrimSpace(*req.BaseBranch) == strings.TrimSpace(existing.BaseBranch) {
			req.BaseBranch = nil
		}
		// An explicit empty branch restores automatic branch creation; an omitted
		// field preserves the selection on edits made by older clients.
		if req.BaseBranch != nil {
			v.BaseBranch = *req.BaseBranch
			if !branchesProvided {
				v.RepositoryBranches = nil
			}
		}
		if found && req.BaseBranch == nil && !branchesProvided {
			h.inheritIssueRepositoryBranches(&v, existing)
		}
		if found && req.BaseBranch == nil {
			h.normalizeLegacyIssueBaseBranch(&v)
		}
		if !found && v.AssigneeUserID == 0 {
			if current, ok := h.requestUser(c.Request, true); ok && current != nil && current.ID > 0 {
				v.AssigneeUserID = current.ID
			}
		}
		if v.ProjectID == "" || v.Title == "" {
			c.JSON(400, map[string]string{"error": "projectId and title are required"})
			return
		}
		if v.Status == "" {
			v.Status = "backlog"
		}
		if v.Priority == "" {
			v.Priority = "medium"
		}
		if _, ok := h.repo.Project(v.ProjectID); !ok {
			c.JSON(400, map[string]string{"error": "project not found"})
			return
		}
		playbook := h.bindRequirementPlaybook(&v)
		// Check a new binding, or a kept one when the requirement moves to
		// another project; an unchanged legacy binding is reported on dispatch.
		if !found || v.WorkflowID != existing.WorkflowID || v.ProjectID != existing.ProjectID {
			if err := requireWorkflowInIssueProject(h.repo, v.WorkflowID, v.ProjectID); err != nil {
				respond(c, playbookScopeError(playbook, err))
				return
			}
		}
		applyIssueRelationEdit(&v, req, existing, found)
		if err := domain.ValidateIssueRelations(v, h.repo.ProjectIssues(v.ProjectID), locale.Request(c.Request)); err != nil {
			c.JSON(400, map[string]string{"error": err.Error()})
			return
		}
		// Relations can carry a target LOOP; re-resolve the playbook on the
		// final value so the scope error names the requirement's own LOOP.
		if h.bindRequirementPlaybook(&v) != playbook {
			if err := requireWorkflowInIssueProject(h.repo, v.WorkflowID, v.ProjectID); err != nil {
				respond(c, playbookScopeError(h.bindRequirementPlaybook(&v), err))
				return
			}
		}
		if v.AssigneeUserID > 0 {
			if _, ok := h.repo.User(v.AssigneeUserID); !ok {
				c.JSON(400, map[string]string{"error": "assignee must reference an existing user"})
				return
			}
		}
		if err := h.bindIssueRepositories(&v); err != nil {
			c.JSON(400, map[string]string{"error": err.Error()})
			return
		}
		if !h.bindIssueRunner(c, &v, req.ExecutionRunnerID, existing, found) {
			return
		}
		if found {
			h.invalidateIssueClarifySessionOnRepositoryChange(&v, existing)
		}
		if strings.EqualFold(req.SyncTarget, "tapd") && v.Kind == "" {
			v.Kind = "requirement"
		}
		if err := validateManualTapdID(v, req.SyncTarget); err != nil {
			respond(c, err)
			return
		}
		// Clarification is optional: saving a ticket never scores it or starts
		// a round. Binding LOOP or repositories must not invent a status.
		if found {
			keepExistingTrackerBinding(&v, existing)
		} else {
			// Only the server records audit entries for a newly created issue.
			v.Operations = nil
			keepExistingTrackerBinding(&v, domain.Issue{})
		}
		if !found && !repo.IssueBoundToTracker(v) {
			target := strings.ToLower(strings.TrimSpace(req.SyncTarget))
			switch target {
			case "gongfeng", "tapd":
				created, err := h.createIssueOnTracker(v, target)
				if err != nil {
					respond(c, err)
					return
				}
				stored, _ := h.repo.Issue(created.ID)
				if stored.ID != "" {
					h.recordIssueOperation(c, &stored, "create", "创建需求")
					if err := h.repo.PutIssue(stored); err != nil {
						respond(c, err)
						return
					}
					stored, _ = h.repo.Issue(stored.ID)
				}
				h.writeIssueView(c, 200, stored)
				return
			case "", "local":
				if v.Kind == "" {
					v.Kind = "requirement"
				}
				v.Source = "local"
				v.ExternalRef = nil
			default:
				c.JSON(400, map[string]string{"error": "syncTarget 只能是 local、gongfeng 或 tapd"})
				return
			}
		}
		if v.ID == "" {
			v.ID = fmt.Sprintf("issue-%d", time.Now().UnixNano())
		}
		if !found {
			h.recordIssueOperation(c, &v, "create", "创建需求")
		} else if detail, changes := issueChangeDetail(existing, v); len(changes) != 0 {
			h.recordIssueOperation(c, &v, "update", detail, changes...)
		}
		var images []repo.IssueImage
		if len(imageFiles) > 0 {
			if images, ok = readIssueImages(c, imageFiles); !ok {
				return
			}
		}
		var attachments []repo.IssueAttachment
		if len(attachmentFiles) > 0 {
			if attachments, ok = readIssueAttachments(c, attachmentFiles); !ok {
				return
			}
		}
		var invalid error
		err := h.repo.PutIssueWithRelations(v, images, attachments, func(v *domain.Issue, projectIssues []domain.Issue) error {
			stored, found := domain.Issue{}, false
			for _, other := range projectIssues {
				if other.ID == v.ID {
					stored, found = other, true
					break
				}
			}
			applyIssueRelationEdit(v, req, stored, found)
			invalid = domain.ValidateIssueRelations(*v, projectIssues, locale.Request(c.Request))
			return invalid
		})
		if invalid != nil {
			c.JSON(400, map[string]string{"error": invalid.Error()})
			return
		}
		if err != nil {
			respond(c, err)
			return
		}
		stored, _ := h.repo.Issue(v.ID)
		h.writeIssueView(c, 200, stored)
		return
	}
}

// mergeIssueEdit fills fields the editor left empty from the stored issue.
// The editor payload does not round-trip the audit log, so the server copy
// of Operations always wins.
func mergeIssueEdit(v, existing domain.Issue) domain.Issue {
	if v.ProjectID == "" {
		v.ProjectID = existing.ProjectID
	}
	if v.Title == "" {
		v.Title = existing.Title
	}
	if v.LatestTaskID == "" {
		v.LatestTaskID = existing.LatestTaskID
	}
	if v.Source == "" {
		v.Source = existing.Source
	}
	if v.ExternalRef == nil {
		v.ExternalRef = existing.ExternalRef
	}
	if len(v.RepositoryIDs) == 0 && v.RepositoryID == "" {
		v.RepositoryIDs = existing.RepositoryIDs
		v.RepositoryID = existing.RepositoryID
	}
	if v.BaseBranch == "" {
		v.BaseBranch = existing.BaseBranch
	}
	if v.Kind == "" {
		v.Kind = existing.Kind
	}
	if strings.TrimSpace(v.SOPMode) == "" {
		v.SOPMode = existing.SOPMode
	}
	if v.AssigneeID == "" {
		v.AssigneeID = existing.AssigneeID
	}
	if v.AssigneeType == "" {
		v.AssigneeType = existing.AssigneeType
	}
	if v.AssigneeUserID == 0 {
		v.AssigneeUserID = existing.AssigneeUserID
	}
	if v.WorkflowID == "" {
		v.WorkflowID = existing.WorkflowID
	}
	if v.SOPBindings == nil && existing.SOPBindings != nil {
		v.SOPBindings = existing.SOPBindings
	}
	if v.PlaybookID == "" {
		v.PlaybookID = existing.PlaybookID
	}
	if v.Clarification.Status == "" && strings.TrimSpace(v.Clarification.Summary) == "" && len(v.Clarification.History) == 0 {
		v.Clarification = existing.Clarification
	}
	v.Operations = append([]domain.IssueOperation(nil), existing.Operations...)
	return v
}

// validateManualTapdID checks a hand-entered TAPD ID, which only applies to
// platform-native issues.
func validateManualTapdID(v domain.Issue, syncTarget string) error {
	if v.TapdID == "" {
		return nil
	}
	if v.ExternalRef != nil || strings.EqualFold(v.Source, "tapd") || strings.EqualFold(v.Source, "gongfeng") || strings.EqualFold(syncTarget, "tapd") || strings.EqualFold(syncTarget, "gongfeng") {
		return HTTPError{Status: http.StatusBadRequest, Message: "手动 TAPD ID 仅用于平台需求；同步单请使用原始外部 ID"}
	}
	for _, digit := range v.TapdID {
		if digit < '0' || digit > '9' {
			return HTTPError{Status: http.StatusBadRequest, Message: "TAPD ID 只能包含数字"}
		}
	}
	return nil
}

// issueRoute is one /api/issues/:id sub-resource. Routes are registered with
// Any, so unsupported methods fall back to http.NotFound (404 text/plain).
type issueRoute struct {
	handle  func(issuesHandlers, *gin.Context, domain.Issue)
	methods []string
}

var issueRoutes = map[string]issueRoute{
	"/api/issues/:id":                           {handle: issuesHandlers.issueDetail, methods: []string{http.MethodGet, http.MethodDelete}},
	"/api/issues/:id/images/:imageId":           {handle: issuesHandlers.issueImage, methods: []string{http.MethodGet}},
	"/api/issues/:id/attachments":               {handle: issuesHandlers.issueAttachments, methods: []string{http.MethodGet, http.MethodPost}},
	"/api/issues/:id/attachments/:attachmentId": {handle: issuesHandlers.issueAttachment, methods: []string{http.MethodGet, http.MethodDelete}},
	"/api/issues/:id/comments":                  {handle: issuesHandlers.addIssueComment, methods: []string{http.MethodPost}},
	"/api/issues/:id/runs":                      {handle: issuesHandlers.issueRuns, methods: []string{http.MethodGet}},
	"/api/issues/:id/clarification":             {handle: issuesHandlers.submitIssueClarification, methods: []string{http.MethodPost}},
	"/api/issues/:id/chat-clarify":              {handle: issuesHandlers.chatClarifyIssue, methods: []string{http.MethodGet, http.MethodPost}},
	"/api/issues/:id/clarify-models":            {handle: issuesHandlers.clarifyModels, methods: []string{http.MethodGet}},
	"/api/issues/:id/chat-clarify/cancel":       {handle: issuesHandlers.cancelChatClarifyIssue, methods: []string{http.MethodPost}},
	"/api/issues/:id/reopen":                    {handle: issuesHandlers.reopenIssue, methods: []string{http.MethodPost}},
	"/api/issues/:id/close":                     {handle: issuesHandlers.closeIssue, methods: []string{http.MethodPost}},
	"/api/issues/:id/resync-tapd":               {handle: issuesHandlers.resyncTAPDIssue, methods: []string{http.MethodPost}},
	"/api/issues/:id/requirement":               {handle: issuesHandlers.issueRequirement, methods: []string{http.MethodGet}},
	"/api/issues/:id/sops":                      {handle: issuesHandlers.issueSOPs, methods: []string{http.MethodGet, http.MethodPut}},
	"/api/issues/:id/dispatch":                  {handle: issuesHandlers.dispatchIssueRoute, methods: []string{http.MethodPost}},
	"/api/issues/:id/dispatch-preflight":        {handle: issuesHandlers.dispatchIssueRoute, methods: []string{http.MethodPost}},
}

func (h issuesHandlers) issue(c *gin.Context) {
	issue, ok := h.repo.Issue(c.Param("id"))
	if !ok {
		c.JSON(404, map[string]string{"error": "issue not found"})
		return
	}
	route, ok := issueRoutes[c.FullPath()]
	if !ok || !slices.Contains(route.methods, c.Request.Method) {
		http.NotFound(c.Writer, c.Request)
		return
	}
	if c.Request.Method == http.MethodGet {
		if !h.requireProjectReader(c, issue.ProjectID) {
			return
		}
	} else if !h.requireProjectWriter(c, issue.ProjectID) {
		return
	}
	if c.FullPath() == "/api/issues/:id" && c.Request.Method == http.MethodDelete {
		h.deleteIssue(c, issue)
		return
	}
	route.handle(h, c, issue)
}

// Use the account that will execute the clarification. This catalog is only
// available to callers allowed to start the clarification.
func (h issuesHandlers) clarifyModels(c *gin.Context, issue domain.Issue) {
	if !h.requireProjectWriter(c, issue.ProjectID) {
		return
	}
	user, err := h.repo.ResponsibleUser(issue)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := c.Request.Context()
	catalog := personalCodeBuddyCatalog(ctx, user)
	catalog.Engines = assistantEngineOptions(user, false)
	if user.AssistantDefaults != (domain.AssistantDefaults{}) {
		catalog.Preferences = &user.AssistantDefaults
	}
	models, _ := assistantEngineModels(ctx, user, nil)
	catalog.Models = append(selectableCodeBuddyModels(catalog.Models), models...)
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, catalog)
}

func actorLabel(user *auth.User) (string, int64) {
	if user == nil {
		return "", 0
	}
	name := strings.TrimSpace(user.LoginName)
	cn := strings.TrimSpace(user.ChineseName)
	switch {
	case name != "" && cn != "":
		return name + "(" + cn + ")", user.ID
	case cn != "":
		return cn, user.ID
	default:
		return name, user.ID
	}
}

// recordIssueOperation appends one audit entry. Actor is always the platform
// account whose permissions were used; a call made for a chat turn also
// records the IM sender that asked for it (see botChatActor).
func (h issuesHandlers) recordIssueOperation(c *gin.Context, issue *domain.Issue, action, detail string, changes ...domain.IssueFieldChange) {
	if issue == nil {
		return
	}
	user, _ := h.requestUser(c.Request, true)
	actor, id := actorLabel(user)
	op := domain.IssueOperation{Actor: actor, ActorUserID: id, Action: action, Detail: detail, Changes: changes}
	if chat, ok := botChatActorFrom(c.Request.Context()); ok {
		op.ActorChannel, op.ActorSender, op.ActorSenderName = chat.Channel, chat.SenderID, chat.SenderName
	}
	issue.AppendOperation(op)
}

func (h issuesHandlers) appendStoredOperation(c *gin.Context, issueID, action, detail string) (domain.Issue, error) {
	stored, ok := h.repo.Issue(issueID)
	if !ok {
		return domain.Issue{}, fmt.Errorf("issue not found")
	}
	h.recordIssueOperation(c, &stored, action, detail)
	if err := h.repo.PutIssue(stored); err != nil {
		return domain.Issue{}, err
	}
	saved, _ := h.repo.Issue(issueID)
	return saved, nil
}

func issueStatusName(status string) string {
	switch status {
	case "backlog":
		return "待规划"
	case "todo":
		return "待处理"
	case "in_progress":
		return "进行中"
	case "in_review":
		return "评审中"
	case "done":
		return "已完成"
	case "closed":
		return "已关闭"
	case "blocked":
		return "已阻塞"
	case "cancelled":
		return "已取消"
	default:
		if strings.TrimSpace(status) == "" {
			return "未设置"
		}
		return status
	}
}

func issueChangeDetail(before, after domain.Issue) (string, []domain.IssueFieldChange) {
	var parts []string
	var changes []domain.IssueFieldChange
	change := func(label, from, to string) {
		if from == to {
			return
		}
		changes = append(changes, issueFieldChange(label, from, to))
		if label == "描述" {
			from, to = issueDescriptionChanges(from, to)
		}
		if from == "" {
			from = "未设置"
		}
		if to == "" {
			to = "清除"
		}
		parts = append(parts, fmt.Sprintf("%s %s → %s", label, clipRunText(from, 240), clipRunText(to, 240)))
	}
	assignee := func(issue domain.Issue) string {
		if issue.AssigneeUserID > 0 {
			return "用户 " + strconv.FormatInt(issue.AssigneeUserID, 10)
		}
		return issue.AssigneeID
	}
	branch := func(name string) string {
		if name == "" {
			return "自动新建"
		}
		return name
	}
	if before.Status != after.Status && after.Status != "" {
		change("状态", issueStatusName(before.Status), issueStatusName(after.Status))
	}
	change("标题", strings.TrimSpace(before.Title), strings.TrimSpace(after.Title))
	change("描述", strings.TrimSpace(before.Description), strings.TrimSpace(after.Description))
	change("责任人", assignee(before), assignee(after))
	change("关联 LOOP", before.WorkflowID, after.WorkflowID)
	change("统计关联 TAPD ID", before.TapdID, after.TapdID)
	change("继续开发分支", branch(before.BaseBranch), branch(after.BaseBranch))
	if !slices.Equal(before.RepositoryIDs, after.RepositoryIDs) || before.RepositoryID != after.RepositoryID {
		change("代码仓库", strings.Join(issueAuditRepositoryIDs(before), "、"), strings.Join(issueAuditRepositoryIDs(after), "、"))
	}
	if !maps.Equal(before.RepositoryBranches, after.RepositoryBranches) {
		branches := make(map[string]string)
		maps.Copy(branches, before.RepositoryBranches)
		maps.Copy(branches, after.RepositoryBranches)
		for _, repository := range slices.Sorted(maps.Keys(branches)) {
			change("工作分支（"+repository+"）", branch(before.RepositoryBranches[repository]), branch(after.RepositoryBranches[repository]))
		}
	}
	runner := func(id string) string {
		if id == "" {
			return "跟随 LOOP"
		}
		return id
	}
	change("执行机器", runner(before.ExecutionRunnerID), runner(after.ExecutionRunnerID))
	change("优先级", before.Priority, after.Priority)
	change("项目", before.ProjectID, after.ProjectID)
	change("父需求", before.ParentID, after.ParentID)
	change("前置需求", strings.Join(before.DependsOn, "、"), strings.Join(after.DependsOn, "、"))
	if before.AutoDispatch != after.AutoDispatch {
		auto := func(on bool) string {
			if on {
				return "前置完成后自动启动"
			}
			return "手动启动"
		}
		change("启动方式", auto(before.AutoDispatch), auto(after.AutoDispatch))
	}
	if before.AutomationState != after.AutomationState {
		state := func(value string) string {
			if value == "ignored" {
				return "不参与"
			}
			return "参与"
		}
		change("定时 LOOP", state(before.AutomationState), state(after.AutomationState))
	}
	return strings.Join(parts, "\n"), changes
}

func issueFieldChange(field, before, after string) domain.IssueFieldChange {
	const maxRunes = 4096
	oldRunes, newRunes := []rune(before), []rune(after)
	if len(oldRunes) <= maxRunes && len(newRunes) <= maxRunes {
		return domain.IssueFieldChange{Field: field, Before: before, After: after}
	}
	prefix := issueChangePrefix(oldRunes, newRunes)
	// Keep the changed portion in the excerpt even when a large, common
	// Markdown prefix would fill the whole preview.
	start := max(0, prefix-80)
	excerpt := func(value []rune) string {
		return string(value[start:min(start+maxRunes, len(value))])
	}
	return domain.IssueFieldChange{Field: field, Before: excerpt(oldRunes), After: excerpt(newRunes), Truncated: true}
}

func issueChangePrefix(before, after []rune) int {
	limit := min(len(before), len(after))
	prefix := 0
	for prefix < limit && before[prefix] == after[prefix] {
		prefix++
	}
	return prefix
}

func issueAuditRepositoryIDs(issue domain.Issue) []string {
	if len(issue.RepositoryIDs) == 0 && issue.RepositoryID != "" {
		return []string{issue.RepositoryID}
	}
	return issue.RepositoryIDs
}

func issueDescriptionChanges(before, after string) (string, string) {
	if before == after {
		return "", ""
	}
	oldRunes, newRunes := []rune(before), []rune(after)
	limit := min(len(oldRunes), len(newRunes))
	prefix := issueChangePrefix(oldRunes, newRunes)
	suffix := 0
	for suffix < limit-prefix && oldRunes[len(oldRunes)-suffix-1] == newRunes[len(newRunes)-suffix-1] {
		suffix++
	}
	quote := func(runes []rune) string {
		changed := runes[prefix : len(runes)-suffix]
		if len(changed) == 0 {
			return "空"
		}
		value := string(changed[:min(len(changed), 180)])
		if len(changed) > 180 {
			value += "…"
		}
		return strconv.Quote(value)
	}
	return quote(oldRunes), quote(newRunes)
}

// promoteClarifiedIssueTodo 澄清完成后，把尚未进入业务流转的需求归入「待处理」（todo）。
// 已在执行链路中的状态（todo/in_progress/in_review/blocked/done/closed 等）不做降级改写。
func promoteClarifiedIssueTodo(issue *domain.Issue) {
	switch strings.ToLower(strings.TrimSpace(issue.Status)) {
	case "", "backlog":
		issue.Status = "todo"
	}
}

const (
	clarificationHeading        = "## LoopForge 澄清结论"
	legacyClarificationHeading  = "## AgentFlow 澄清结论"
	englishClarificationHeading = "## LoopForge clarification conclusion"
)

func appendClarificationDescription(lang locale.Language, description, summary string) string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return description
	}
	block := lang.Text(clarificationHeading, englishClarificationHeading) + "\n\n" + summary
	desc, _ := splitClarificationDescription(description)
	desc = strings.TrimRight(desc, " \t\r\n")
	if desc == "" {
		return block
	}
	return desc + "\n\n" + block
}

// splitClarificationDescription finds the generated conclusion, including the
// heading used before the rename. The conclusion is stored at the end.
func splitClarificationDescription(description string) (body, summary string) {
	offset := 0
	for line := range strings.SplitAfterSeq(description, "\n") {
		heading := strings.TrimRight(line, " \t\r\n")
		if heading == clarificationHeading || heading == legacyClarificationHeading || heading == englishClarificationHeading {
			return strings.TrimRight(description[:offset], " \t\r\n"), strings.TrimSpace(description[offset+len(line):])
		}
		offset += len(line)
	}
	return description, ""
}

func clarificationComment(issue domain.Issue, summary string) string {
	lang := locale.Language(issue.Clarification.Language)
	source := lang.Text("工作项", "work item")
	if issue.Source == "gongfeng" {
		source = lang.Text("工蜂 Issue", "Gongfeng issue")
	} else if issue.Source == "tapd" {
		source = lang.Text("TAPD 需求", "TAPD requirement")
	}
	return fmt.Sprintf(lang.Text("%s\n\n%s\n\n---\n来源：%s `%s`，由 LoopForge 基于当前描述和用户回答生成。",
		"%s\n\n%s\n\n---\nLoopForge generated this conclusion for %s `%s` from the current description and answers."), lang.Text(clarificationHeading, englishClarificationHeading), strings.TrimSpace(summary), source, issue.ID)
}

func (h issuesHandlers) bindIssueRepositories(v *domain.Issue) error {
	ids := v.EffectiveRepositoryIDs()
	if len(ids) == 0 {
		if project, ok := h.repo.Project(v.ProjectID); ok && strings.TrimSpace(project.DefaultRepositoryID) != "" {
			ids = []string{project.DefaultRepositoryID}
		}
	}
	repositories := make([]domain.Repository, 0, len(ids))
	for _, id := range ids {
		repository, ok := h.repo.Repository(id)
		if !ok || repository.ProjectID != v.ProjectID {
			return fmt.Errorf("repository must belong to issue project")
		}
		repositories = append(repositories, repository)
	}
	if err := normalizeIssueRepositoryBranches(v, repositories); err != nil {
		return err
	}
	if len(ids) > 0 {
		v.RepositoryIDs = ids
		v.RepositoryID = ids[0]
	}
	return nil
}

type issueListQuery struct {
	ProjectID string
	Status    string
	Source    string
	Q         string
	Assignee  string
}

func filterIssues(items []domain.Issue, q issueListQuery) []domain.Issue {
	out := make([]domain.Issue, 0, len(items))
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	for _, item := range items {
		if q.ProjectID != "" && item.ProjectID != q.ProjectID {
			continue
		}
		if !csvContainsFold(q.Status, item.Status) {
			continue
		}
		if !csvContainsFold(q.Source, item.Source) {
			continue
		}
		if q.Assignee != "" && !issueMatchesAssignee(item, q.Assignee) {
			continue
		}
		if q.Q != "" && !issueMatchesQuery(item, needle) {
			continue
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		if out[i].Number != out[j].Number {
			return out[i].Number > out[j].Number
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// issueMatchesAssignee reports whether item matches a non-empty assignee
// filter: "unassigned" (case-insensitive) selects issues with no assignee,
// otherwise the value matches the numeric user ID or the AssigneeID.
func issueMatchesAssignee(item domain.Issue, assignee string) bool {
	if strings.EqualFold(assignee, "unassigned") {
		return item.AssigneeUserID == 0 && strings.TrimSpace(item.AssigneeID) == ""
	}
	if item.AssigneeUserID > 0 && strconv.FormatInt(item.AssigneeUserID, 10) == assignee {
		return true
	}
	return strings.EqualFold(item.AssigneeID, assignee)
}

// issueMatchesQuery reports whether the lower-cased, trimmed needle appears in
// the issue's searchable text or fuzzily matches its title.
func issueMatchesQuery(item domain.Issue, needle string) bool {
	hay := strings.ToLower(item.Title + " " + item.ID + " " + strconv.Itoa(item.Number) + " " + item.RequirementTAPDID())
	if item.ExternalRef != nil {
		hay += " " + strings.ToLower(item.ExternalRef.ExternalID)
	}
	return strings.Contains(hay, needle) || fuzzyIssueTitleMatch(item.Title, needle)
}

func fuzzyIssueTitleMatch(title, query string) bool {
	normalizedTitle := normalizeIssueTitleSearch(title)
	normalizedQuery := normalizeIssueTitleSearch(query)
	if normalizedQuery != "" && strings.Contains(normalizedTitle, normalizedQuery) {
		return true
	}
	tokens := strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	if len(tokens) == 0 {
		return false
	}
	for _, token := range tokens {
		if normalized := normalizeIssueTitleSearch(token); normalized == "" || !strings.Contains(normalizedTitle, normalized) {
			return false
		}
	}
	return true
}

func normalizeIssueTitleSearch(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func csvContainsFold(csv, value string) bool {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return true
	}
	value = strings.ToLower(strings.TrimSpace(value))
	for _, part := range strings.Split(csv, ",") {
		if strings.ToLower(strings.TrimSpace(part)) == value {
			return true
		}
	}
	return false
}

func parseIssueListInt(raw string, defaultVal int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(raw)
}

func keepExistingTrackerBinding(v *domain.Issue, existing domain.Issue) {
	repo.RestoreTrackerBinding(v, existing)
}

func (h issuesHandlers) normalizeIssueSOPBindings(projectID string, in []domain.IssueSOPBinding) ([]domain.IssueSOPBinding, error) {
	return normalizeSOPBindings(h.repo, projectID, in)
}

func normalizeSOPBindings(store *repo.Store, projectID string, in []domain.IssueSOPBinding) ([]domain.IssueSOPBinding, error) {
	bindings := domain.NormalizeSOPBindings(in)
	for i, binding := range bindings {
		if !knownWorkflow(store, binding.WorkflowID) {
			return nil, fmt.Errorf("LOOP %s 不存在", binding.WorkflowID)
		}
		if binding.AssigneeUserID > 0 {
			if _, ok := store.User(binding.AssigneeUserID); !ok {
				return nil, fmt.Errorf("步骤责任人必须是有效用户")
			}
		}
		if err := requireWorkflowInIssueProject(store, binding.WorkflowID, projectID); err != nil {
			return nil, err
		}
		bindings[i] = binding
	}
	return bindings, nil
}

// requireWorkflowInIssueProject rejects binding or running a requirement of
// projectID on a LOOP that belongs to another project and is not shared with
// it. Generic templates, shared LOOPs and legacy LOOPs without a project stay
// usable, the same LOOPs the project's own lists offer. Running such a LOOP
// would use the other project's roles, sandbox environment and credentials,
// which POST /api/runs already refuses to non-members. Unknown ids are left to
// the caller's existence checks.
func requireWorkflowInIssueProject(store *repo.Store, workflowID, projectID string) error {
	wf, ok := store.Workflow(strings.TrimSpace(workflowID))
	if !ok || wf.Generic || domain.CatalogVisible(wf.ProjectID, wf.Shared, projectID) {
		return nil
	}
	name := strings.TrimSpace(wf.Name)
	if name == "" {
		name = wf.ID
	}
	return HTTPError{http.StatusBadRequest, fmt.Sprintf("LOOP「%s」不属于当前项目且未共享", name)}
}

// bindRequirementPlaybook fills the playbook of a requirement and, when it
// names no LOOP, the playbook's first LOOP. It returns the playbook's name
// when that LOOP was filled in, so errors about it can say where it came from.
func (h issuesHandlers) bindRequirementPlaybook(issue *domain.Issue) string {
	if issue == nil || !domain.IsRequirementWorkItem(*issue) || issue.WithoutSOP() {
		return ""
	}
	project, ok := h.repo.Project(issue.ProjectID)
	if !ok {
		return ""
	}
	if id := strings.TrimSpace(issue.PlaybookID); id != "" {
		if _, found := project.Playbook(id); !found {
			issue.PlaybookID = ""
		}
	}
	if strings.TrimSpace(issue.PlaybookID) == "" {
		if book, found := project.DefaultPlaybook(); found {
			issue.PlaybookID = book.ID
		}
	}
	book, found := project.Playbook(issue.PlaybookID)
	if !found {
		book, found = project.DefaultPlaybook()
	}
	if !found || len(book.Bindings) == 0 || strings.TrimSpace(issue.WorkflowID) != "" {
		return ""
	}
	issue.WorkflowID = book.Bindings[0].WorkflowID
	if name := strings.TrimSpace(book.Name); name != "" {
		return name
	}
	return book.ID
}

// playbookScopeError says which playbook re-bound a requirement to a LOOP its
// project cannot run. The caller did not pick that LOOP: the playbook did,
// after another project unshared it, so point at the playbook instead of
// naming a LOOP the caller never chose.
func playbookScopeError(playbook string, err error) error {
	if playbook == "" {
		return err
	}
	return HTTPError{http.StatusBadRequest, fmt.Sprintf("流程「%s」里的 %s，请在项目设置里调整该流程，或为需求直接选择 LOOP", playbook, err.Error())}
}

func (h issuesHandlers) assignIssueWorkflow(issue *domain.Issue, workflowID string) error {
	if issue == nil {
		return nil
	}
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return nil
	}
	if !knownWorkflow(h.repo, workflowID) {
		return fmt.Errorf("workflow not found")
	}
	if err := requireWorkflowInIssueProject(h.repo, workflowID, issue.ProjectID); err != nil {
		return err
	}
	issue.WorkflowID = workflowID
	return nil
}

func (h issuesHandlers) knownWorkflow(id string) bool {
	return knownWorkflow(h.repo, id)
}

func knownWorkflow(store *repo.Store, id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}
	if _, ok := store.Workflow(id); ok {
		return true
	}
	return id == repo.DefaultWorkflowID("tapd", "requirement") || id == repo.DefaultWorkflowID("gongfeng", "issue")
}

func (h issuesHandlers) createIssueOnTracker(v domain.Issue, target string) (domain.Issue, error) {
	if v.ID == "" {
		v.ID = fmt.Sprintf("issue-%d", time.Now().UnixNano())
	}
	h.configureSync(h.repo.SyncConfig())
	switch target {
	case "gongfeng":
		if v.RepositoryID == "" {
			return v, fmt.Errorf("同步到工蜂 Issue 需要先绑定代码仓库")
		}
		return h.sync.CreateGongfengIssue(h.repo, v)
	case "tapd":
		return h.sync.CreateTAPDStory(h.repo, v)
	default:
		return v, fmt.Errorf("syncTarget must be gongfeng or tapd")
	}
}
