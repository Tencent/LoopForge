package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"agentflow/internal/application/trackerpush"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
	"github.com/gin-gonic/gin"
)

func trackerReadError(c *gin.Context, provider string, err error) {
	name, env := "Jira", "AGENTFLOW_JIRA_CONNECTIONS_FILE"
	if provider == "gitlab" {
		name, env = "GitLab", "AGENTFLOW_GITLAB_CONNECTIONS_FILE"
	}
	status, msg := http.StatusBadGateway, "无法读取 "+name+"，请检查地址、网络或项目权限后重试。"
	switch err {
	case tracker.ErrTrackerUnconfigured:
		status, msg = 409, "此项目尚未连接 "+name+"。请管理员在平台服务端配置 "+env+" 并绑定当前项目。"
	case tracker.ErrTrackerConfig:
		status, msg = 503, name+" 连接配置无效，请管理员检查项目标识、地址和凭据。"
	case tracker.ErrTrackerQuery:
		status, msg = 400, "请填写当前 "+name+" 项目的完整编号，每次最多导入 25 条。"
	case tracker.ErrTrackerAuth:
		msg = name + " 拒绝访问，请管理员检查凭据与项目读取权限。"
	case tracker.ErrTrackerThrottle:
		status, msg = 429, name+" 请求过于频繁，请稍后重试。"
	case tracker.ErrTrackerChanged, repo.ErrJiraStale:
		status, msg = 409, "选中的单据已变化或不可见，请刷新后重新确认。"
	}
	c.JSON(status, gin.H{"error": msg})
}

func trackerStoreError(c *gin.Context, err error) {
	switch err {
	case repo.ErrJiraPermission:
		c.JSON(http.StatusForbidden, gin.H{"error": "仅当前项目可写成员或平台管理员可以使用外部工单连接。"})
	case repo.ErrJiraArchived:
		c.JSON(http.StatusNotFound, gin.H{"error": "项目不存在或已归档。"})
	case repo.ErrJiraConflict:
		c.JSON(http.StatusConflict, gin.H{"error": "目标需求与本地记录冲突，本批未导入。"})
	case repo.ErrJiraStale:
		trackerReadError(c, "", err)
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法核对或保存单据，请刷新后重试。"})
	}
}

// Do not allow ordinary issue creation to claim an ID allocated by
// the adapter, even if the client only supplies a local source.
var trackerIssueID = regexp.MustCompile(`(?i)^((jira|gitlab)-[0-9a-f]{32}|gh-.+-[0-9]+)$`)

func managedTrackerSource(source string) bool {
	return trackerpush.ManagedSource(source)
}

func claimsTrackerIdentity(v domain.Issue, found bool) bool {
	return (!found && trackerIssueID.MatchString(v.ID)) || managedTrackerSource(v.Source) || (v.ExternalRef != nil && managedTrackerSource(v.ExternalRef.Source))
}

func (h issuesHandlers) trackerWriter(c *gin.Context, projectID string) (domain.User, bool) {
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "请先用项目成员账号登录"})
		return domain.User{}, false
	}
	actor := domain.User{ID: user.ID, LoginName: user.LoginName}
	if err := h.repo.CheckTrackerAccess(c.Request.Context(), projectID, actor); err != nil {
		trackerStoreError(c, err)
		return domain.User{}, false
	}
	return actor, true
}

type trackerRequest struct {
	actor     domain.User
	ProjectID string                     `json:"projectId"`
	Key       string                     `json:"key"`
	Cursor    string                     `json:"cursor"`
	Selected  []tracker.TrackerSelection `json:"selected"`
}

func (h issuesHandlers) trackerRequest(c *gin.Context, provider string) (trackerRequest, tracker.ImportConnector, bool) {
	var req trackerRequest
	var empty tracker.ImportConnector
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if !decode(c, &req) {
		return req, empty, false
	}
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.ProjectID == "" {
		c.JSON(400, gin.H{"error": "请先选择项目"})
		return req, empty, false
	}
	actor, ok := h.trackerWriter(c, req.ProjectID)
	if !ok {
		return req, empty, false
	}
	req.actor = actor
	conn, err := tracker.ImportConnectorFor(provider, req.ProjectID)
	if err != nil {
		trackerReadError(c, provider, err)
		return req, empty, false
	}
	c.Header("Cache-Control", "private, no-store")
	return req, conn, true
}

func (h issuesHandlers) previewJira(c *gin.Context)   { h.previewTracker(c, "jira") }
func (h issuesHandlers) importJira(c *gin.Context)    { h.importTracker(c, "jira") }
func (h issuesHandlers) previewGitLab(c *gin.Context) { h.previewTracker(c, "gitlab") }
func (h issuesHandlers) importGitLab(c *gin.Context)  { h.importTracker(c, "gitlab") }

func (h issuesHandlers) previewTracker(c *gin.Context, provider string) {
	req, conn, ok := h.trackerRequest(c, provider)
	if !ok {
		return
	}
	var keys []string
	if k := strings.ToUpper(strings.TrimSpace(req.Key)); k != "" {
		keys = []string{k}
	}
	page, err := conn.Search(c.Request.Context(), keys, req.Cursor)
	if err != nil {
		trackerReadError(c, provider, err)
		return
	}
	// Do not disclose a response if access was revoked during the search.
	if err := h.repo.CheckTrackerAccess(c.Request.Context(), req.ProjectID, req.actor); err != nil {
		trackerStoreError(c, err)
		return
	}
	c.JSON(200, page)
}

func (h issuesHandlers) importTracker(c *gin.Context, provider string) {
	req, conn, ok := h.trackerRequest(c, provider)
	if !ok {
		return
	}
	issues, err := tracker.ResolveSelection(c.Request.Context(), conn, req.Selected)
	if err != nil {
		trackerReadError(c, provider, err)
		return
	}
	result, err := h.repo.ImportTrackerIssues(c.Request.Context(), req.ProjectID, req.actor, provider, issues)
	if err != nil {
		trackerStoreError(c, err)
		return
	}
	c.JSON(200, result)
}
