package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// requireProjectWriter limits changes to a project's requirements, roles and
// LOOPs to platform administrators, the project owner and non-viewer members.
// Projects with neither an owner nor members are shared. Authenticated
// requests without a user identity (service tokens) are allowed.
func (d deps) requireProjectWriter(c *gin.Context, projectIDs ...string) bool {
	if !authRequired() {
		return true
	}
	user, ok := d.requestUser(c.Request, true)
	if !ok || d.isPlatformAdmin(c.Request) {
		return true
	}
	for _, id := range projectIDs {
		if !d.projectWriterAllowed(c, id, user.ID) {
			c.JSON(403, gin.H{"error": "只有项目成员、项目 Owner 或平台管理员可以修改该项目的内容"})
			return false
		}
	}
	return true
}

// Read access does not grant permission to execute agents in a run workspace.
// Keep the same predicate for HTTP writes and assistant execution preparation.
func (d deps) projectWriterAllowed(c *gin.Context, projectID string, userID int64) bool {
	if !authRequired() || projectID == "" || d.isPlatformAdmin(c.Request) {
		return true
	}
	return d.projectMemberWrites(projectID, userID)
}

// speakerProjectWriter applies projectWriterAllowed to the speaker of an agent
// tool session, which carries the user instead of an HTTP request.
func (d deps) speakerProjectWriter(projectID string, user domain.User, userID int64) bool {
	if !authRequired() || projectID == "" {
		return true
	}
	if login := strings.TrimSpace(user.LoginName); login != "" && d.repo.IsPlatformAdmin(login) {
		return true
	}
	return d.projectMemberWrites(projectID, userID)
}

func (d deps) projectMemberWrites(projectID string, userID int64) bool {
	p, found := d.repo.Project(projectID)
	return !found || (p.OwnerID == 0 && len(p.Members) == 0) || p.HasWritableMember(userID)
}

// projectReadAllowed reports whether r may read project p and its data.
// Platform admins, auth-disabled setups, service tokens without a user
// identity, open projects (neither owner nor members), and project
// owners/members (including viewers) are allowed.
func (d deps) projectReadAllowed(r *http.Request, p domain.Project) bool {
	if !authRequired() || d.isPlatformAdmin(r) {
		return true
	}
	user, ok := d.requestUser(r, true)
	if !ok {
		return true
	}
	return (p.OwnerID == 0 && len(p.Members) == 0) || p.HasMember(user.ID)
}

// visibleProjectIDSet returns the set of project IDs readable by r and whether
// filtering is active (false for platform admins, service tokens, or when auth
// is disabled).
func (d deps) visibleProjectIDSet(r *http.Request) (map[string]bool, bool) {
	if !authRequired() || d.isPlatformAdmin(r) {
		return nil, false
	}
	user, ok := d.requestUser(r, true)
	if !ok {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, p := range d.repo.Projects() {
		if (p.OwnerID == 0 && len(p.Members) == 0) || p.HasMember(user.ID) {
			allowed[p.ID] = true
		}
	}
	return allowed, true
}

func (d deps) filterVisibleProjects(r *http.Request, projects []domain.Project) []domain.Project {
	if !authRequired() || d.isPlatformAdmin(r) {
		return projects
	}
	user, ok := d.requestUser(r, true)
	if !ok {
		return projects
	}
	out := make([]domain.Project, 0, len(projects))
	for _, p := range projects {
		if (p.OwnerID == 0 && len(p.Members) == 0) || p.HasMember(user.ID) {
			out = append(out, p)
		}
	}
	return out
}

func (d deps) requireProjectReader(c *gin.Context, projectIDs ...string) bool {
	if !authRequired() || d.isPlatformAdmin(c.Request) {
		return true
	}
	user, ok := d.requestUser(c.Request, true)
	if !ok {
		return true
	}
	for _, id := range projectIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		p, found := d.repo.Project(id)
		if !found || (p.OwnerID == 0 && len(p.Members) == 0) || p.HasMember(user.ID) {
			continue
		}
		c.JSON(http.StatusForbidden, gin.H{"error": "只有项目成员、项目 Owner 或平台管理员可以查看该项目的内容"})
		return false
	}
	return true
}

func (d deps) workflowVisible(wf domain.WorkflowDefinition, allowedProjects map[string]bool, restricted bool) bool {
	if !restricted || wf.Generic || wf.Shared || strings.TrimSpace(wf.ProjectID) == "" {
		return true
	}
	return allowedProjects[wf.ProjectID]
}

var guardedRunWrites = map[string]bool{
	"/api/runs/:id":                    true,
	"/api/runs/:id/approve":            true,
	"/api/runs/:id/reject":             true,
	"/api/runs/:id/retry":              true,
	"/api/runs/:id/decline-retry":      true,
	"/api/runs/:id/cancel":             true,
	"/api/runs/:id/pause":              true,
	"/api/runs/:id/resume":             true,
	"/api/runs/:id/refresh-sop":        true,
	"/api/runs/:id/pass":               true,
	"/api/runs/:id/eval":               true,
	"/api/runs/:id/eval/apply":         true,
	"/api/runs/:id/workspace/takeover": true,
	"/api/runs/:id/workspace/release":  true,
	"/api/runs/:id/workspace/restore":  true,
	"/api/runs/:id/workspace/file":     true,
	"/api/runs/:id/workspace/terminal": true,
	"/api/runs/:id/preview/backend":    true,
	"/api/runs/:id/preview":            true,

	"/api/runs/:id/preview/sites/:site/backend": true,
}

// runWriteGuard limits personal workspace routes to their owner and applies
// project write access to run controls, workspace edits and terminals.
func (d deps) runWriteGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, path := c.Param("id"), c.FullPath()
		if id == "" || !strings.HasPrefix(path, "/api/runs/:id") {
			c.Next()
			return
		}
		run, err := d.repo.RunHeader(id)
		if err != nil {
			respond(c, err)
			c.Abort()
			return
		}
		if run.IsPersonalWorkspace() {
			user, ok := d.requestUser(c.Request, true)
			if !ok || user.ID <= 0 || user.ID != run.ExecutionContext.ResponsibleUserID {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "无权访问个人工作区"})
				return
			}
		}
		if run.ID == "" {
			c.Next()
			return
		}
		issueProject := ""
		if issue, found := d.repo.Issue(run.ExecutionContext.IssueID); found {
			issueProject = issue.ProjectID
		}
		projectID := domain.RunProjectID(run, issueProject)
		if projectID == "" && authRequired() && (path == "/api/runs/:id/preview" || strings.HasPrefix(path, "/api/runs/:id/preview/")) {
			if stored, ok := d.repo.PreviewByRun(id); ok {
				projectID = strings.TrimSpace(stored.ProjectID)
			}
			if projectID == "" {
				projectID, err = d.repo.RunWorkflowProjectID(id)
				if err != nil {
					respond(c, err)
					c.Abort()
					return
				}
			}
		}
		if c.Request.Method == http.MethodGet || !guardedRunWrites[path] {
			if !run.IsPersonalWorkspace() {
				if projectID != "" {
					if !d.requireProjectReader(c, projectID) {
						c.Abort()
						return
					}
				} else if path != "/api/runs/:id/preview" && path != "/api/runs/:id/preview/download" && authRequired() && !d.isPlatformAdmin(c.Request) {
					if user, ok := d.requestUser(c.Request, true); ok && run.ExecutionContext.ResponsibleUserID != user.ID {
						c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "只有项目成员、项目 Owner 或平台管理员可以查看该项目的内容"})
						return
					}
				}
			}
			c.Next()
			return
		}
		if !d.requireProjectWriter(c, projectID) {
			c.Abort()
			return
		}
		c.Next()
	}
}

func (d deps) requirePlatformAdmin(c *gin.Context) bool {
	if !authRequired() || d.isPlatformAdmin(c.Request) {
		return true
	}
	if _, ok := d.requestUser(c.Request, true); !ok {
		return true
	}
	c.JSON(403, gin.H{"error": "只有平台管理员可以修改平台级配置"})
	return false
}

// assetOwner returns the project of a stored asset and whether it is a
// platform-wide asset that only administrators may change.
func (d deps) assetOwner(kind, id string) (project string, global bool, found bool) {
	if id == "" {
		return "", false, false
	}
	switch kind {
	case "rules":
		v, ok := d.repo.Rule(id)
		return v.ProjectID, v.ProjectID == "", ok
	case "skills":
		v, ok := d.repo.Skill(id)
		return v.ProjectID, v.ProjectID == "", ok
	case "sandboxes":
		if strings.EqualFold(id, repo.DefaultSandboxProfileID) {
			return "", true, true
		}
		v, ok := d.repo.Sandbox(id)
		return v.ProjectID, v.ProjectID == "" || v.ID == repo.DefaultSandboxProfileID, ok
	case "schedule-jobs":
		v, ok := d.repo.ScheduleJob(id)
		return v.ProjectID, false, ok
	// TODO(knowledge-legacy-compat): remove with legacy /api/knowledge/submissions routes.
	case "knowledge":
		v, ok := d.repo.KnowledgeSubmission(id)
		return v.ProjectID, false, ok
	}
	return "", false, false
}

// assetWriteGuard applies project membership to catalog assets, project MCP
// servers and schedule jobs, and limits platform-wide assets and sync settings
// to administrators.
func (d deps) assetWriteGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || !authRequired() {
			c.Next()
			return
		}
		path := c.FullPath()
		if !d.allowAssetWrite(c, path) {
			c.Abort()
			return
		}
		c.Next()
	}
}

func (d deps) allowAssetWrite(c *gin.Context, path string) bool {
	switch path {
	case "/api/sync/config", "/api/sync/now":
		return d.requirePlatformAdmin(c)
	case "/api/sync/create":
		var body struct {
			IssueID string `json:"issueId"`
		}
		peekJSON(c, &body)
		issue, _ := d.repo.Issue(strings.TrimSpace(body.IssueID))
		return d.requireProjectWriter(c, issue.ProjectID)
	case "/api/mcp-market/install", "/api/mcp-servers/custom":
		var body struct {
			Scope     string `json:"scope"`
			ProjectID string `json:"projectId"`
		}
		peekJSON(c, &body)
		if strings.TrimSpace(body.Scope) == "personal" {
			return true
		}
		if strings.TrimSpace(body.Scope) != "project" {
			return d.requirePlatformAdmin(c)
		}
		return d.requireProjectWriter(c, strings.TrimSpace(body.ProjectID))
	case "/api/skillhub/install":
		// Installing a SkillHub skill writes a new skill into the project.
		var body struct {
			ProjectID string `json:"projectId"`
		}
		peekJSON(c, &body)
		return d.requireProjectWriter(c, strings.TrimSpace(body.ProjectID))
	case "/api/skillhub/update":
		// Updating rewrites an existing skill's files; reuse the stored-asset
		// check so platform-wide skills still require an administrator.
		var body struct {
			SkillID string `json:"skillId"`
		}
		peekJSON(c, &body)
		return d.allowStoredAsset(c, "skills", strings.TrimSpace(body.SkillID))
	case "/api/schedule-jobs/:id", "/api/schedule-jobs/:id/run":
		project, _, _ := d.assetOwner("schedule-jobs", c.Param("id"))
		return d.requireProjectWriter(c, project)
	// TODO(knowledge-legacy-compat): remove with legacy /api/knowledge/submissions routes.
	case "/api/knowledge/submissions":
		var body struct {
			ProjectID string `json:"projectId"`
		}
		peekJSON(c, &body)
		return d.requireProjectWriter(c, strings.TrimSpace(body.ProjectID))
	case "/api/knowledge/submissions/:id", "/api/knowledge/submissions/:id/publish", "/api/knowledge/submissions/:id/reject":
		project, _, _ := d.assetOwner("knowledge", c.Param("id"))
		return d.requireProjectWriter(c, project)
	case "/api/skills/:id/files", "/api/skills/:id/files/*path":
		return d.allowStoredAsset(c, "skills", c.Param("id"))
	}
	kind := strings.TrimPrefix(path, "/api/")
	switch kind {
	case "rules", "skills", "sandboxes", "schedule-jobs":
	default:
		return true
	}
	if c.Request.Method == http.MethodDelete {
		return d.allowStoredAsset(c, kind, strings.TrimSpace(c.Query("id")))
	}
	var body struct {
		ID        string `json:"id"`
		ProjectID string `json:"projectId"`
	}
	peekJSON(c, &body)
	id, project := strings.TrimSpace(body.ID), strings.TrimSpace(body.ProjectID)
	if kind == "sandboxes" {
		reserved, err := d.repo.IsReservedSandboxID(id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return false
		}
		if reserved {
			return d.requirePlatformAdmin(c)
		}
	}
	if !d.allowStoredAsset(c, kind, id) {
		return false
	}
	if project == "" && kind != "schedule-jobs" {
		if storedProject, _, found := d.assetOwner(kind, id); found && storedProject != "" {
			return true
		}
		return d.requirePlatformAdmin(c)
	}
	return d.requireProjectWriter(c, project)
}

func (d deps) allowStoredAsset(c *gin.Context, kind, id string) bool {
	project, global, found := d.assetOwner(kind, id)
	if !found {
		return true
	}
	if global {
		return d.requirePlatformAdmin(c)
	}
	return d.requireProjectWriter(c, project)
}

// peekJSON decodes the request body without consuming it for the handler.
// It must read the body exactly as decode() does: handlers stop after the
// first JSON value, so json.Unmarshal (which rejects trailing data and leaves
// v empty) would let `{"projectId":"other"} {}` skip the guard while the
// handler still writes to "other".
//
// Only the first jsonBodyLimit+1 bytes are buffered, which is all decode()
// accepts; the rest stays unread for the handler, whose own limit rejects it.
func peekJSON(c *gin.Context, v any) {
	if c.Request.Body == nil {
		return
	}
	body := c.Request.Body
	raw, err := io.ReadAll(io.LimitReader(body, jsonBodyLimit+1))
	c.Request.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(raw), body), body}
	if err == nil {
		_ = json.NewDecoder(bytes.NewReader(raw)).Decode(v)
	}
}
