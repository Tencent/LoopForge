package httpapi

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/observability"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

type runsHandlers struct {
	*deps
	runnerControls *runnerControlHub
	evalJobs       *runEvalHub
	terminals      runtime.TerminalPool
	assistant      *assistantHandlers
	workspaceFiles runtime.WorkspaceRequestSlots
}

func (h *runsHandlers) analytics(c *gin.Context) {
	filter := domain.AnalyticsFilter{
		Origin:           c.Query("origin"),
		ProjectID:        c.Query("projectId"),
		WorkflowID:       c.Query("workflowId"),
		Scope:            strings.TrimSpace(c.Query("scope")),
		IncludeDashboard: c.Query("dashboard") == "1",
		UserID:           strings.TrimSpace(c.Query("userId")),
		IssueSource:      strings.TrimSpace(c.Query("issueSource")),
		RequirementsOnly: c.Query("requirementsOnly") == "1",
		Grain:            strings.TrimSpace(c.Query("grain")),
		TimeZone:         strings.TrimSpace(c.Query("tz")),
	}
	if raw := c.Query("from"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(400, map[string]string{"error": "invalid from timestamp"})
			return
		}
		filter.From = value
	}
	if raw := c.Query("to"); raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(400, map[string]string{"error": "invalid to timestamp"})
			return
		}
		filter.To = value
	}
	if filter.Origin != "" && filter.Origin != "all" && filter.Origin != "internal" && filter.Origin != "external" {
		c.JSON(400, gin.H{"error": "origin 必须为 all、internal 或 external"})
		return
	}
	if projectID := strings.TrimSpace(filter.ProjectID); projectID != "" {
		if !h.requireProjectReader(c, projectID) {
			return
		}
	} else {
		if allowedProjects, restricted := h.visibleProjectIDSet(c.Request); restricted {
			ids := make([]string, 0, len(allowedProjects))
			for id := range allowedProjects {
				ids = append(ids, id)
			}
			filter.ProjectIDs = ids
		}
		// Personal analytics without a projectId include the caller's own
		// project-less personal conversations and workspaces, while never
		// exposing another user's private project-less conversations.
		if filter.UserID != "" {
			if user, ok := h.requestUser(c.Request, true); ok && user.ID > 0 && filter.UserID == strconv.FormatInt(user.ID, 10) {
				filter.PersonalOwnerID = user.ID
			} else {
				filter.PersonalOwnerID = -1
			}
		}
	}
	if wfID := strings.TrimSpace(filter.WorkflowID); wfID != "" {
		if wf, ok := h.repo.Workflow(wfID); ok && !wf.Generic && !wf.Shared && !h.requireProjectReader(c, wf.ProjectID) {
			return
		}
	}
	snap := h.repo.Analytics(filter)
	if len(snap.DataErrors) > 0 {
		c.JSON(503, gin.H{"error": snap.DataErrors[0]})
		return
	}
	c.JSON(200, snap)
}

func (h *runsHandlers) workflowMetrics(c *gin.Context) {
	projectID := strings.TrimSpace(c.Query("projectId"))
	if projectID != "" && !h.requireProjectReader(c, projectID) {
		return
	}
	metrics := h.repo.WorkflowMetricsFor(projectID)
	if allowedProjects, restricted := h.visibleProjectIDSet(c.Request); restricted {
		visible := make([]domain.WorkflowMetrics, 0, len(metrics))
		for _, m := range metrics {
			if wf, ok := h.repo.Workflow(m.WorkflowID); ok && !h.workflowVisible(wf, allowedProjects, true) {
				continue
			}
			visible = append(visible, m)
		}
		metrics = visible
	}
	c.JSON(200, metrics)
}

func (h *runsHandlers) runs(c *gin.Context) {
	r := c.Request
	if r.Method == http.MethodGet {
		filter := domain.AnalyticsFilter{ProjectID: c.Query("projectId")}
		if c.Query("responsible") == "me" {
			user, ok := h.requestUser(r, true)
			if !ok {
				c.JSON(401, gin.H{"error": "请先登录"})
				return
			}
			filter.UserID = fmt.Sprint(user.ID)
		}
		runs, err := h.repo.RunSummariesFor(filter, "")
		if err != nil {
			respond(c, err)
			return
		}
		user, authenticated := h.requestUser(r, true)
		allowedProjects, restricted := h.visibleProjectIDSet(r)
		var issueProjects map[string]string
		if restricted {
			issueProjects = map[string]string{}
			for _, issue := range h.repo.Issues() {
				issueProjects[issue.ID] = issue.ProjectID
			}
		}
		visible := runs[:0]
		for _, run := range runs {
			if run.IsPersonalWorkspace() {
				if !authenticated || user.ID <= 0 || user.ID != run.ExecutionContext.ResponsibleUserID {
					continue
				}
			} else if restricted {
				projectID := domain.RunProjectID(run, issueProjects[run.ExecutionContext.IssueID])
				if projectID == "" {
					if !authenticated || user.ID <= 0 || run.ExecutionContext.ResponsibleUserID != user.ID {
						continue
					}
				} else if !allowedProjects[projectID] {
					continue
				}
			}
			visible = append(visible, run)
		}
		c.JSON(200, runSummaries(visible, locale.Request(c.Request)))
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Squad         *domain.StartSquadRequest  `json:"squad,omitempty"`
			WorkflowID    string                     `json:"workflowId"`
			Input         string                     `json:"input"`
			ProjectID     string                     `json:"projectId"`
			RepositoryID  *string                    `json:"repositoryId,omitempty"`
			KnowledgeRefs *[]domain.KnowledgeRef     `json:"knowledgeRefs,omitempty"`
			Draft         *domain.WorkflowDefinition `json:"draft,omitempty"`
		}
		if !decode(c, &req) {
			return
		}
		if !validRunInputLength(c, req.Input) {
			return
		}
		preflight := c.FullPath() == "/api/runs/preflight"
		if req.Draft != nil && !preflight {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请先保存草稿再发起运行"})
			return
		}
		req.ProjectID = strings.TrimSpace(req.ProjectID)
		req.WorkflowID = strings.TrimSpace(req.WorkflowID)
		scope := scheduledAssetsFrom(r.Context())
		if req.Squad != nil && (preflight || req.Draft != nil || req.ProjectID == "" || req.WorkflowID != "" || scope.Version.ID != "") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "小队须在指定项目中独立发起"})
			return
		}
		var project domain.Project
		if req.ProjectID != "" {
			var ok bool
			project, ok = h.repo.Project(req.ProjectID)
			if !ok {
				respond(c, fmt.Errorf("project %q not found", req.ProjectID))
				return
			}
		}
		workflow, workflowFound := h.repo.Workflow(req.WorkflowID)
		workflowProject := ""
		if workflowFound && !workflow.Shared && !workflow.Generic {
			workflowProject = workflow.ProjectID
		}
		scopedWorkflow := scope.Version.ID != "" && scope.ProjectID == req.ProjectID && scope.Version.HasAsset("sop", req.WorkflowID)
		if scopedWorkflow {
			if err := h.repo.ValidateSharedScheduleAssets(scope.Version); err != nil {
				respond(c, err)
				return
			}
			workflowProject = ""
		}
		if !h.requireProjectWriter(c, req.ProjectID, workflowProject) {
			return
		}
		executionContext := domain.TelemetryContext{ProjectID: req.ProjectID, ResponsibleUserID: project.OwnerID}
		if current, ok := h.requestUser(r, true); ok {
			executionContext.ResponsibleUserID = current.ID
			executionContext.KnowledgeUserID = current.ID
			executionContext.WorkspaceRunID = dispatchConversationWorkspace(h.deps, r, current.ID, req.ProjectID)
		}
		if executionContext.ResponsibleUserID == 0 {
			c.JSON(http.StatusConflict, map[string]string{"error": "手动运行需要登录用户或已配置 Owner 的项目"})
			return
		}
		var runKnowledgeRefs *[]domain.KnowledgeRef
		if req.KnowledgeRefs != nil {
			if len(*req.KnowledgeRefs) > 0 && !executionContext.AllowsPersonalKnowledge() {
				c.JSON(http.StatusForbidden, gin.H{"error": "关联个人知识库需要由执行人登录后启动运行"})
				return
			}
			if err := h.validateUserKnowledgeRefs(executionContext.KnowledgeUserID, *req.KnowledgeRefs); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			copied := make([]domain.KnowledgeRef, len(*req.KnowledgeRefs))
			copy(copied, *req.KnowledgeRefs)
			runKnowledgeRefs = &copied
		}
		var repositories []domain.RepositoryContext
		var repositoryID string
		if req.RepositoryID != nil {
			repositoryID = strings.TrimSpace(*req.RepositoryID)
		} else if req.Squad != nil || workflow.Generic {
			repositoryID = strings.TrimSpace(project.DefaultRepositoryID)
		}
		if repositoryID != "" {
			repoDef, found := h.repo.Repository(repositoryID)
			if !found || req.ProjectID == "" || repoDef.ProjectID != req.ProjectID {
				c.JSON(http.StatusConflict, map[string]string{"error": "所选代码仓库在当前项目不可用，请重新选择", "code": "repository_required"})
				return
			}
			repositories = []domain.RepositoryContext{repositoryRunContext(repoDef)}
		}
		executionContext.KnowledgeRefs = runKnowledgeRefs
		if scopedWorkflow {
			executionContext.SharedScheduleID, executionContext.SharedScheduleVersion = scope.Version.ID, scope.Version.Version
		}
		if preflight {
			var check engine.SOPRunPreflight
			var err error
			if draft := req.Draft; draft != nil {
				if !h.authorizePreflightDraft(c, draft, req.WorkflowID, req.ProjectID, workflow, workflowFound) {
					return
				}
				check, err = h.engine.PreflightSOPDefinition(r.Context(), *draft, repositories, executionContext)
			} else {
				check, err = h.engine.PreflightSOPRun(r.Context(), req.WorkflowID, repositories, executionContext)
			}
			if err != nil {
				check.Blocker = err.Error()
			}
			c.Header("Cache-Control", "private, no-store")
			c.JSON(http.StatusOK, check)
			return
		}
		var v domain.Run
		var err error
		if req.Squad != nil {
			v, err = h.engine.StartSquad(r.Context(), *req.Squad, req.Input, repositories, executionContext)
		} else {
			v, err = h.engine.StartWithRepositories(r.Context(), req.WorkflowID, req.Input, repositories, executionContext)
		}
		if err != nil {
			if errors.Is(err, repo.ErrWorkspaceInUse) {
				respond(c, HTTPError{http.StatusConflict, err.Error()})
				return
			}
			respond(c, err)
			return
		}
		c.JSON(201, publicRun(v, false, locale.Request(c.Request)))
		return
	}
}

func (h *runsHandlers) authorizePreflightDraft(c *gin.Context, draft *domain.WorkflowDefinition, workflowID, projectID string, stored domain.WorkflowDefinition, exists bool) bool {
	if workflowID == "" || draft.ID != workflowID || projectID == "" ||
		(!stored.Generic && (draft.ProjectID != projectID || (exists && stored.ProjectID != projectID))) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择草稿所属项目后检查运行条件"})
		return false
	}
	if stored.Generic && !h.isPlatformAdmin(c.Request) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只有平台管理员可以检查内置模板的未保存草稿"})
		return false
	}
	draft.Generic, draft.Shared = stored.Generic, stored.Shared
	if draft.Generic {
		draft.ProjectID = stored.ProjectID
	}
	draft.Status = "draft"
	if exists {
		draft.Status = stored.Status
	}
	if !draft.Generic {
		if err := h.repo.ValidateWorkflowAgentScopes(*draft); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return false
		}
	}
	if !draft.AutoSelectSandbox {
		profile, found := h.repo.Sandbox(draft.SandboxProfileID)
		if !found || !domain.CatalogVisible(profile.ProjectID, profile.Shared, projectID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "所选运行沙箱在当前项目不可用，请重新选择"})
			return false
		}
	}
	if err := h.repo.ValidateWorkflowSharing(*draft); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

// respondRunControl answers a run-control action. The engine already reports in
// the run's own language; a run that no longer exists has no language of its
// own, so its fixed "run not found" becomes the request language here.
func respondRunControl(c *gin.Context, err error) {
	if err != nil && err.Error() == "run not found" {
		err = errors.New(locale.Request(c.Request).Text("运行不存在", "Run not found"))
	}
	respond(c, err)
}

func (h *runsHandlers) run(c *gin.Context) {
	id := c.Param("id")
	switch c.FullPath() {
	case "/api/runs/:id/approve", "/api/runs/:id/reject", "/api/runs/:id/retry", "/api/runs/:id/decline-retry", "/api/runs/:id/pause", "/api/runs/:id/resume", "/api/runs/:id/refresh-sop", "/api/runs/:id/pass":
		if h.rejectNonSOPControl(c, id) {
			return
		}
	}
	switch c.FullPath() {
	case "/api/runs/:id":
		if c.Request.Method == http.MethodGet {
			v, ok := h.repo.RunView(id)
			if !ok {
				c.JSON(404, map[string]string{"error": "run not found"})
				return
			}
			c.JSON(200, struct {
				domain.Run
				ReviewAccess runReviewAccess `json:"reviewAccess"`
			}{publicRun(v, false, locale.Request(c.Request)), h.reviewAccess(c, v)})
			return
		}
		if err := h.engine.DeleteRun(id); err != nil {
			respond(c, err)
			return
		}
		c.JSON(200, map[string]string{"status": "deleted"})
	case "/api/runs/:id/telemetry":
		if !h.repo.RunExists(id) {
			c.JSON(404, map[string]string{"error": "run not found"})
			return
		}
		nodeID := strings.TrimSpace(c.Query("nodeId"))
		adapter := strings.TrimSpace(c.Query("adapter"))
		page, err := h.repo.QueryRunTelemetry(id, nodeID, adapter, parseQueryInt64(c.Request, "after"), parseQueryInt64(c.Request, "before"), c.Request.URL.Query().Has("after"), c.Request.URL.Query().Has("before"), parsePageLimit(c.Request))
		if err != nil {
			respond(c, err)
			return
		}
		events := make([]domain.TelemetryEvent, 0, len(page.Events))
		for _, event := range page.Events {
			safe := slimTelemetryEvent(event)
			if c.Query("expanded") == "true" {
				safe = expandedTelemetryEvent(event)
			}
			events = append(events, safe)
		}
		c.JSON(200, map[string]any{"runId": id, "sequence": page.Sequence, "events": events, "nextAfter": page.NextAfter, "nextBefore": page.NextBefore, "hasMore": page.HasMore})
	case "/api/runs/:id/logs":
		if !h.repo.RunExists(id) {
			c.JSON(404, map[string]string{"error": "run not found"})
			return
		}
		nodeID := strings.TrimSpace(c.Query("nodeId"))
		page, err := h.repo.QueryRunLogs(id, nodeID, parseQueryInt64(c.Request, "after"), parseQueryInt64(c.Request, "before"), c.Request.URL.Query().Has("after"), c.Request.URL.Query().Has("before"), parsePageLimit(c.Request))
		if err != nil {
			respond(c, err)
			return
		}
		logs := make([]domain.LogRecord, 0, len(page.Logs))
		for _, rec := range page.Logs {
			logs = append(logs, slimLogRecord(rec))
		}
		c.JSON(200, map[string]any{"runId": id, "sequence": page.Sequence, "logs": logs, "nextAfter": page.NextAfter, "nextBefore": page.NextBefore, "hasMore": page.HasMore})
	case "/api/runs/:id/logs.txt":
		if !h.repo.RunExists(id) {
			c.JSON(404, map[string]string{"error": "run not found"})
			return
		}
		nodeID := strings.TrimSpace(c.Query("nodeId"))
		recs, err := h.repo.DumpRunLogs(id, nodeID)
		if err != nil {
			respond(c, err)
			return
		}
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.Header("Content-Disposition", `attachment; filename="`+id+`-worker-logs.txt"`)
		c.Status(http.StatusOK)
		fmt.Fprintf(c.Writer, "# LoopForge worker logs\n# run=%s\n# nodes=%s\n# count=%d\n\n", id, logDumpNodeLabel(nodeID), len(recs))
		for _, rec := range recs {
			stamp := rec.Timestamp.Local().Format("15:04:05")
			node := rec.Context.NodeID
			if node == "" {
				node = "run"
			}
			fmt.Fprintf(c.Writer, "%s\t%s\t%s\n%s\n\n", stamp, node, rec.Stream, rec.Body)
		}
	case "/api/runs/:id/signals":
		var envelope domain.WorkerEnvelope
		if !decode(c, &envelope) {
			return
		}
		if err := h.engine.IngestWorkerEnvelope(id, envelope); err != nil {
			respond(c, err)
			return
		}
		c.JSON(202, map[string]bool{"accepted": true})
	case "/api/runs/:id/artifacts/:name":
		artifact, body, err := h.repo.OpenArtifactContent(c.Request.Context(), id, c.Param("name"))
		if err != nil {
			c.JSON(404, map[string]string{"error": "artifact not found"})
			return
		}
		defer body.Close()
		fileName := runArtifactFilename(artifact)
		isHTML := isHTMLRunArtifact(artifact)
		c.Header("ETag", `"`+artifact.SHA256+`"`)
		if c.Query("download") == "1" {
			c.Header("Content-Security-Policy", "default-src 'none'")
			if cd := mime.FormatMediaType("attachment", map[string]string{"filename": fileName}); cd != "" {
				c.Header("Content-Disposition", cd)
			} else {
				c.Header("Content-Disposition", "attachment")
			}
			mediaType := artifact.MediaType
			if mediaType == "" || isHTML || strings.EqualFold(baseMediaType(mediaType), "image/svg+xml") {
				mediaType = "application/octet-stream"
			}
			c.DataFromReader(http.StatusOK, artifact.Size, mediaType, body, nil)
			return
		}
		mediaType := artifact.MediaType
		if isHTML {
			// HTML prototype deliverables execute in an opaque sandbox origin so scripts
			// can drive the interactive prototype without reaching platform cookies,
			// storage, or APIs.
			c.Header("Content-Security-Policy", "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: https:; font-src data: https:; connect-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'; form-action 'none'")
			c.Header("X-Frame-Options", "SAMEORIGIN")
			mediaType = "text/html; charset=utf-8"
		} else if strings.HasPrefix(mediaType, "text/") && !strings.Contains(mediaType, ";") {
			mediaType += "; charset=utf-8"
		}
		if !isHTML {
			c.Header("Content-Security-Policy", "sandbox")
		}
		if cd := mime.FormatMediaType("inline", map[string]string{"filename": fileName}); cd != "" {
			c.Header("Content-Disposition", cd)
		} else {
			c.Header("Content-Disposition", "inline")
		}
		c.DataFromReader(http.StatusOK, artifact.Size, mediaType, body, nil)
	case "/api/runs/:id/approve":
		var req domain.HumanDecision
		if decode(c, &req) {
			if rejectBlockedIssueRun(h.deps, c, id) || !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			respondRunControl(c, h.engine.Approve(id, req.NodeID, req.Context, decisionExpectation(req.NodeID, req.Expected)...))
		}
	case "/api/runs/:id/reject":
		var req domain.RejectRequest
		if decode(c, &req) {
			if rejectBlockedIssueRun(h.deps, c, id) || !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			respondRunControl(c, h.engine.Reject(id, req, decisionExpectation(req.NodeID, req.Expected)...))
		}
	case "/api/runs/:id/retry":
		var req domain.HumanDecision
		if decode(c, &req) {
			if rejectBlockedIssueRun(h.deps, c, id) || !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			if h.prepareRunActivationWorkspace(c, id) {
				return
			}
			respondRunControl(c, h.engine.RetryContext(c.Request.Context(), id, req.NodeID, req.Reason, req.Context, decisionExpectation(req.NodeID, req.Expected)...))
		}
	case "/api/runs/:id/decline-retry":
		var req domain.HumanDecision
		if decode(c, &req) {
			if !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			respondRunControl(c, h.engine.DeclineRetry(id, req.NodeID, decisionExpectation(req.NodeID, req.Expected)...))
		}
	case "/api/runs/:id/cancel":
		err := h.engine.Cancel(id)
		if !respondCancellationBusy(c, err) {
			respond(c, err)
		}
	case "/api/runs/:id/pause":
		respondRunControl(c, h.engine.Pause(id))
	case "/api/runs/:id/resume":
		var req domain.HumanDecision
		if decode(c, &req) {
			if rejectBlockedIssueRun(h.deps, c, id) || !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			if h.prepareRunActivationWorkspace(c, id) {
				return
			}
			respondRunControl(c, h.engine.ResumePausedContext(c.Request.Context(), id, req.Context))
		}
	case "/api/runs/:id/refresh-sop":
		respondRunControl(c, h.engine.RefreshRunSOP(id))
	case "/api/runs/:id/pass":
		var req domain.HumanDecision
		if decode(c, &req) {
			if rejectBlockedIssueRun(h.deps, c, id) || !h.requireRunNodeApprover(c, id, req.NodeID) {
				return
			}
			respondRunControl(c, h.engine.Pass(id, req.NodeID, req.Context, decisionExpectation(req.NodeID, req.Expected)...))
		}
	default:
		c.Status(http.StatusNotFound)
	}
}

// runArtifactFilename uses the delivered file's name where one is available.
// Older records can carry only an artifact name and media type.
func runArtifactFilename(artifact domain.Artifact) string {
	if base := path.Base(strings.TrimSpace(artifact.Path)); path.Ext(base) != "" && base != "." {
		return base
	}
	name := path.Base(strings.TrimSpace(artifact.Name))
	if name == "." || name == "/" {
		name = "artifact"
	}
	if path.Ext(name) != "" {
		return name
	}
	return name + artifactExtension(artifact.MediaType)
}

func baseMediaType(mediaType string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
}

func isHTMLRunArtifact(artifact domain.Artifact) bool {
	if baseMediaType(artifact.MediaType) == "text/html" {
		return true
	}
	ext := strings.ToLower(path.Ext(strings.TrimSpace(artifact.Path)))
	if ext == ".html" || ext == ".htm" {
		return true
	}
	nameExt := strings.ToLower(path.Ext(strings.TrimSpace(artifact.Name)))
	return nameExt == ".html" || nameExt == ".htm"
}

func artifactExtension(mediaType string) string {
	switch baseMediaType(mediaType) {
	case "text/markdown":
		return ".md"
	case "application/json":
		return ".json"
	case "text/html":
		return ".html"
	case "image/svg+xml":
		return ".svg"
	default:
		return ".txt"
	}
}

func runSummaries(runs []domain.Run, languages ...locale.Language) []domain.Run {
	if runs == nil {
		return []domain.Run{}
	}
	for i := range runs {
		runs[i] = publicRun(runs[i], true, languages...)
	}
	return runs
}

func publicRun(run domain.Run, summary bool, languages ...locale.Language) domain.Run {
	lang := locale.Language(run.ExecutionContext.Language)
	if len(languages) > 0 {
		lang = languages[0]
	}
	run.WorkflowSnapshot = run.WorkflowSnapshot.LocalizedTemplate(lang)
	run.MarkStaleArtifacts()
	if run.ArtifactCount == 0 {
		run.ArtifactCount = len(run.Artifacts)
	}
	if run.Timing == nil {
		timing := domain.ComputeRunTiming(run, run.Events, time.Now().UTC())
		run.Timing = &timing
	}
	if summary {
		run.Artifacts = nil
	}
	run.Artifacts = append([]domain.Artifact(nil), run.Artifacts...)
	for i := range run.Artifacts {
		run.Artifacts[i].Content = ""
	}
	// Runs keep the stored clone URL so a repository saved with credentials
	// before they were rejected still clones; readers never see them.
	run.Repository = domain.PublicRepositoryContext(run.Repository)
	run.Repositories = append([]domain.RepositoryContext(nil), run.Repositories...)
	for i := range run.Repositories {
		run.Repositories[i] = domain.PublicRepositoryContext(run.Repositories[i])
	}
	run.Input = gitwork.Redact(run.Input)
	newNodes := make(map[string]*domain.NodeRun, len(run.Nodes))
	for k, n := range run.Nodes {
		if n == nil {
			newNodes[k] = nil
			continue
		}
		cp := *n
		cp.FailureKind = n.RecoveryKind()
		cp.RecoveryState = n.EffectiveRecoveryState()
		cp.Error = gitwork.Redact(cp.Error)
		if cp.SquadDecision != nil {
			d := *cp.SquadDecision
			d.Summary = gitwork.Redact(d.Summary)
			cp.SquadDecision = &d
		}
		if summary {
			cp.SquadDecision = nil
			cp.Output = ""
			cp.OutputTail = ""
			cp.Error = clipRunText(cp.Error, 160)
			cp.Feedback = ""
			cp.Activity = ""
		} else {
			cp.Output = clipRunText(n.Output, domain.RunOutputPreviewChars)
			if cp.Status != "failed" {
				cp.OutputTail = ""
			} else if cp.OutputTail == "" && cp.Output != n.Output {
				// SSE can supply the whole output instead of the SQL projection.
				start := len(n.Output)
				for i := 0; i < domain.RunFailureTailChars && start > 0; i++ {
					_, size := utf8.DecodeLastRuneInString(n.Output[:start])
					start -= size
				}
				cp.OutputTail = n.Output[start:]
			}
			cp.Error = clipRunText(cp.Error, 1200)
			cp.Feedback = clipRunText(cp.Feedback, 800)
			cp.Activity = clipRunText(cp.Activity, 300)
		}
		newNodes[k] = &cp
	}
	domain.AttachWaitingApprovers(newNodes, run.WorkflowSnapshot)
	run.Nodes = newNodes
	if summary {
		run.Telemetry = nil
		run.Events = nil
		run.Logs = nil
		run.WorkflowSnapshot = domain.WorkflowDefinition{ID: run.WorkflowSnapshot.ID, Name: run.WorkflowSnapshot.Name, CollaborationMode: run.WorkflowSnapshot.CollaborationMode}
		run.Input = clipRunText(run.Input, 500)
		return run
	}
	run.WorkflowSnapshot = slimWorkflowSnapshot(run.WorkflowSnapshot)
	run.Telemetry = nil
	run.Logs = nil
	if len(run.Events) > 80 {
		run.Events = append([]domain.RunEvent(nil), run.Events[len(run.Events)-80:]...)
	}
	return run
}

// publicLiveRun keeps finished-node output, artifact metadata and admission
// decisions in SSE. Logs and telemetry arrive as deltas.
func publicLiveRun(run domain.Run) domain.Run {
	// A published snapshot can include the full event history. Read admission
	// events from it before the detail view's history cap is applied.
	events := run.Events
	run = publicRun(run, false)
	if run.WorkflowSnapshot.CollaborationMode != "group" && run.WorkflowSnapshot.Squad == nil {
		run.Events = nil
		for _, event := range events {
			if event.Type == domain.RunEventSandboxSelected {
				run.Events = []domain.RunEvent{event}
				break
			}
		}
		if notice := run.AdmissionNoticeEventType(); notice != "" {
			for i := len(events) - 1; i >= 0; i-- {
				if events[i].Type == notice {
					run.Events = append(run.Events, events[i])
					break
				}
			}
		}
	}
	run.Input = clipRunText(run.Input, 500)
	return run
}

func parseQueryInt64(r *http.Request, key string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	return n
}

func parsePageLimit(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return n
}

func slimWorkflowSnapshot(wf domain.WorkflowDefinition) domain.WorkflowDefinition {
	nodes := make([]domain.WorkflowNode, len(wf.Nodes))
	for i, n := range wf.Nodes {
		n.Script = ""
		n.Command = ""
		nodes[i] = n
	}
	wf.Nodes = nodes
	if wf.SOPCheckpoint != nil {
		cp := *wf.SOPCheckpoint
		cp.Workflow = slimWorkflowSnapshot(cp.Workflow)
		cp.Nodes = nil
		wf.SOPCheckpoint = &cp
	}
	for i := range wf.GroupHistory {
		wf.GroupHistory[i].Node.Script = ""
		wf.GroupHistory[i].Node.Command = ""
		wf.GroupHistory[i].State.Output = clipRunText(wf.GroupHistory[i].State.Output, 2500)
	}
	wf.Description = clipRunText(wf.Description, 200)
	return wf
}

func expandedTelemetryEvent(event domain.TelemetryEvent) domain.TelemetryEvent {
	safe := slimTelemetryEvent(event)
	safe.Message = clipRunText(event.Message, 64<<10)
	// The conversation needs the normalized tool identity, not raw provider
	// attributes.
	safe.Tool = event.Tool
	return safe
}

func slimTelemetryEvent(e domain.TelemetryEvent) domain.TelemetryEvent {
	e.Message = clipRunText(e.Message, 800)
	if observability.MatchAdapter(e, "hooks") {
		safe := map[string]any{}
		for _, key := range []string{"hook", "hookId", "hookName", "tool", "executionPhase", "matcher", "language", "durationMs", "exitCode", "stdout", "stderr"} {
			if value, ok := e.Attributes[key]; ok {
				safe[key] = value
			}
		}
		e.Attributes = safe
		e.Source = domain.TelemetrySource{Layer: e.Source.Layer, Adapter: e.Source.Adapter, Provider: e.Source.Provider, Protocol: e.Source.Protocol}
	} else if e.Name == "knowledge.call" {
		safe := map[string]any{}
		for _, key := range []string{"knowledgeReadId", "attempt", "query", "targets", "hits", "origin"} {
			if value, ok := e.Attributes[key]; ok {
				safe[key] = value
			}
		}
		e.Attributes = safe
		e.Source = domain.TelemetrySource{Adapter: e.Source.Adapter, Protocol: e.Source.Protocol}
	} else if e.Category == "artifact" && e.Name == "artifact.published" {
		safe := map[string]any{}
		for _, key := range []string{"artifactId", "path", "mediaType", "size"} {
			if value, ok := e.Attributes[key]; ok {
				safe[key] = value
			}
		}
		e.Attributes = safe
		e.Source = domain.TelemetrySource{Adapter: e.Source.Adapter, Protocol: e.Source.Protocol}
	} else {
		e.Attributes = nil
		e.Source = domain.TelemetrySource{Adapter: e.Source.Adapter, Protocol: e.Source.Protocol}
	}
	e.Metrics = nil
	e.Tool = nil
	e.ModelOperation = nil
	e.SpecVersion = ""
	e.Context = domain.TelemetryContext{NodeID: e.Context.NodeID, RunID: e.Context.RunID, Attempt: e.Context.Attempt}
	return e
}

func slimLogRecord(l domain.LogRecord) domain.LogRecord {
	l.Body = clipRunText(l.Body, 2000)
	l.SpecVersion = ""
	return l
}

func logDumpNodeLabel(nodeID string) string {
	if strings.TrimSpace(nodeID) == "" {
		return "all"
	}
	return nodeID
}

func clipRunText(value string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= n {
		return value
	}
	clipped := string(runes[:n])
	if openIdx := strings.LastIndex(clipped, "[[knowledge:"); openIdx >= 0 {
		if !strings.Contains(clipped[openIdx:], "]]") {
			clipped = strings.TrimRight(clipped[:openIdx], " \t")
		}
	}
	return clipped + "…"
}

func decisionExpectation(nodeID string, expected *domain.NodeDecisionExpectation) []engine.NodeExpectation {
	if expected == nil {
		return nil
	}
	return []engine.NodeExpectation{{NodeID: nodeID, Status: expected.Status, Attempt: expected.Attempt, ReworkCount: expected.ReworkCount}}
}
