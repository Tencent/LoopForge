package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	"/api/runs/:id/workspace/handoff":  true,
	"/api/runs/:id/workspace/release":  true,
	"/api/runs/:id/workspace/restore":  true,
	"/api/runs/:id/workspace/file":     true,
	"/api/runs/:id/workspace/terminal": true,
	"/api/runs/:id/preview/backend":    true,
	"/api/runs/:id/preview":            true,

	"/api/runs/:id/preview/sites/:site/backend": true,
	"/api/runs/:id/approval-discussion":         true,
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

// nodeApproverAllowed applies an approval node's designated approvers on top
// of project write access. Other nodes, approval nodes without approvers,
// platform administrators and auth-disabled setups are unaffected.
func (d deps) nodeApproverAllowed(run domain.Run, nodeID string, userID int64, login string) bool {
	if !authRequired() {
		return true
	}
	approvers := run.WorkflowSnapshot.ApprovalNodeApprovers(nodeID)
	if approvers == nil {
		return true
	}
	var project domain.Project
	if len(approvers.Roles) > 0 {
		project = d.runProject(run)
	}
	if approvers.Allows(userID, project, run.ExecutionContext.ResponsibleUserID) {
		return true
	}
	login = strings.TrimSpace(login)
	return login != "" && d.repo.IsPlatformAdmin(login)
}

// runProject returns the project whose roles apply to run, resolved the same
// way as runWriteGuard.
func (d deps) runProject(run domain.Run) domain.Project {
	issueProject := ""
	if issue, found := d.repo.Issue(run.ExecutionContext.IssueID); found {
		issueProject = issue.ProjectID
	}
	project, _ := d.repo.Project(domain.RunProjectID(run, issueProject))
	return project
}

// requireNodeApprover answers 403 when the request user is not a designated
// approver of nodeID. Service tokens without a user identity keep the
// project-writer rule, matching requireProjectWriter.
func (d deps) requireNodeApprover(c *gin.Context, run domain.Run, nodeID string) bool {
	if !authRequired() || run.WorkflowSnapshot.ApprovalNodeApprovers(nodeID) == nil {
		return true
	}
	user, ok := d.requestUser(c.Request, true)
	if !ok || d.nodeApproverAllowed(run, nodeID, user.ID, user.LoginName) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": d.nodeApproverDenied(run, nodeID)})
	return false
}

// requireRunNodeApprover loads the run for requireNodeApprover. A missing run
// is left to the engine, which reports it with its usual error.
func (d deps) requireRunNodeApprover(c *gin.Context, runID, nodeID string) bool {
	if !authRequired() {
		return true
	}
	run, err := d.repo.RunWithNodes(runID)
	if err != nil || run.ID == "" {
		return true
	}
	return d.requireNodeApprover(c, run, nodeID)
}

func (d deps) nodeApproverDenied(run domain.Run, nodeID string) string {
	name := nodeID
	for _, node := range run.WorkflowSnapshot.Nodes {
		if node.ID == nodeID {
			name = fallbackName(node.Name, node.ID)
		}
	}
	return "「" + name + "」只能由指定确认人处理：" + strings.Join(d.approverNames(run.WorkflowSnapshot.ApprovalNodeApprovers(nodeID), run.ExecutionContext.ResponsibleUserID), "、")
}

var approverRoleLabels = map[string]string{
	domain.ApproverRoleOwner:       "项目 Owner",
	domain.ApproverRoleMaintainer:  "项目维护者",
	domain.ApproverRoleMember:      "项目成员",
	domain.ApproverRoleResponsible: "运行负责人",
}

// approverNames lists the roles, then the users; the run owner role also names
// responsibleUserID when the run has one.
func (d deps) approverNames(approvers *domain.NodeApprovers, responsibleUserID int64) []string {
	if approvers == nil {
		return nil
	}
	names := make([]string, 0, len(approvers.Roles)+len(approvers.UserIDs))
	for _, role := range approvers.Roles {
		label := approverRoleLabels[role]
		if role == domain.ApproverRoleResponsible && responsibleUserID > 0 {
			label += "（" + d.approverUserName(responsibleUserID) + "）"
		}
		names = append(names, label)
	}
	for _, id := range approvers.UserIDs {
		names = append(names, d.approverUserName(id))
	}
	return names
}

func (d deps) approverUserName(id int64) string {
	user, found := d.repo.User(id)
	switch {
	case !found:
		return fmt.Sprintf("用户 %d", id)
	case user.ChineseName != "" && user.LoginName != "":
		return user.LoginName + "(" + user.ChineseName + ")"
	case user.LoginName != "":
		return user.LoginName
	default:
		return user.ChineseName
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

const syncProjectIDContextKey = "syncProjectId"

func (d deps) allowAssetWrite(c *gin.Context, path string) bool {
	switch path {
	case "/api/sync/config":
		return d.requirePlatformAdmin(c)
	case "/api/sync/now":
		projectID := strings.TrimSpace(c.Query("projectId"))
		if projectID == "" {
			var body struct {
				ProjectID string `json:"projectId"`
			}
			if !peekJSONOptional(c, &body) {
				return false
			}
			projectID = strings.TrimSpace(body.ProjectID)
		}
		c.Set(syncProjectIDContextKey, projectID)
		if projectID == "" {
			return d.requirePlatformAdmin(c)
		}
		return d.requireProjectWriter(c, projectID)
	case "/api/sync/create":
		var body struct {
			IssueID string `json:"issueId"`
		}
		if !peekJSON(c, &body) {
			return false
		}
		issue, _ := d.repo.Issue(strings.TrimSpace(body.IssueID))
		return d.requireProjectWriter(c, issue.ProjectID)
	case "/api/mcp-market/install", "/api/mcp-servers/custom":
		var body struct {
			Scope     string `json:"scope"`
			ProjectID string `json:"projectId"`
		}
		if !peekJSON(c, &body) {
			return false
		}
		if strings.TrimSpace(body.Scope) == "personal" {
			return true
		}
		if strings.TrimSpace(body.Scope) != "project" {
			return d.requirePlatformAdmin(c)
		}
		return d.requireProjectWriter(c, strings.TrimSpace(body.ProjectID))
	case "/api/schedule-jobs/:id", "/api/schedule-jobs/:id/run":
		project, _, _ := d.assetOwner("schedule-jobs", c.Param("id"))
		return d.requireProjectWriter(c, project)
	// TODO(knowledge-legacy-compat): remove with legacy /api/knowledge/submissions routes.
	case "/api/knowledge/submissions":
		var body struct {
			ProjectID string `json:"projectId"`
		}
		if !peekJSON(c, &body) {
			return false
		}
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
	limit := int64(defaultJSONBodyLimit)
	if kind == "skills" {
		limit = skillJSONWireLimit
	}
	if !peekJSONLimit(c, &body, limit) {
		return false
	}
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
	return d.requireAssetWriter(c, project, global)
}

func (d deps) requireAssetWriter(c *gin.Context, project string, global bool) bool {
	if global {
		return d.requirePlatformAdmin(c)
	}
	return d.requireProjectWriter(c, project)
}

// peekJSON bounds the body before authorization and replays it for the handler.
func peekJSON(c *gin.Context, v any) bool {
	return peekJSONLimit(c, v, defaultJSONBodyLimit)
}

// peekJSONOptional is peekJSON for endpoints whose body may be omitted.
func peekJSONOptional(c *gin.Context, v any) bool {
	if c.Request.Body == nil {
		c.Request.Body = http.NoBody
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, defaultJSONBodyLimit))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": limit.Error()})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "could not read request body"})
		}
		return false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	if err := json.Unmarshal(raw, v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

func peekJSONLimit(c *gin.Context, v any, maxBytes int64) bool {
	if c.Request.Body == nil {
		c.Request.Body = http.NoBody
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": limit.Error()})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "could not read request body"})
		}
		return false
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	return true
}
