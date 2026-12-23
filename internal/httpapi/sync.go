package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/tracker"

	"github.com/gin-gonic/gin"
)

// syncHandlers 暴露外部同步（Gongfeng/TAPD）的配置与触发端点。
type syncHandlers struct {
	*deps
}

func (h *syncHandlers) syncConfig(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		cfg := h.repo.SyncConfig()
		if _, restricted := h.visibleProjectIDSet(c.Request); restricted {
			cfg.LastSyncError = ""
		}
		c.JSON(200, cfg)
		return
	}
	if c.Request.Method == http.MethodPut || c.Request.Method == http.MethodPost {
		var cfg domain.SyncConfig
		if !decode(c, &cfg) {
			return
		}
		if cfg.AutoSyncIntervalSec <= 0 {
			cfg.AutoSyncIntervalSec = 300
		}
		current := h.repo.SyncConfig()
		cfg.LastSyncAt = current.LastSyncAt
		cfg.LastSyncStatus = current.LastSyncStatus
		cfg.LastSyncError = current.LastSyncError
		cfg.PlaybookSeedRev = current.PlaybookSeedRev
		// TAPD workspace/iteration and auto-sync enablement live on projects;
		// sync_config keeps platform MCP addresses + the pull interval.
		cfg.TAPDWorkspaceID = ""
		cfg.TAPDIterationID = ""
		if err := h.repo.PutSyncConfig(cfg); err != nil {
			respond(c, err)
			return
		}
		h.configureSync(cfg)
		h.sync.StartAutoSync(h.repo)
		c.JSON(200, h.repo.SyncConfig())
		return
	}
}

func (h *syncHandlers) syncNow(c *gin.Context) {
	projectID := strings.TrimSpace(c.GetString(syncProjectIDContextKey))
	if projectID == "" {
		projectID = strings.TrimSpace(c.Query("projectId"))
	}
	if projectID == "" && c.Request.Body != nil {
		var body struct {
			ProjectID string `json:"projectId"`
		}
		if !decodeOptional(c, &body) {
			return
		}
		projectID = strings.TrimSpace(body.ProjectID)
	}
	if projectID != "" {
		if _, ok := h.repo.Project(projectID); !ok {
			c.JSON(http.StatusNotFound, map[string]string{"error": "project not found"})
			return
		}
	}
	// Reload MCP auth tokens from ~/.codebuddy/mcp.json in case they refreshed.
	// Refresh the shared client configuration only after this request owns the
	// sync slot, so rejected concurrent requests cannot race the active pull.
	cfg := h.repo.SyncConfig()
	if err := h.sync.StartPull(h.repo, projectID, func() { h.configureSync(cfg) }); err != nil {
		if errors.Is(err, tracker.ErrSyncInProgress) {
			c.JSON(http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		respond(c, err)
		return
	}
	c.JSON(200, map[string]any{"status": "started", "syncing": true, "projectId": projectID})
}

func (h *syncHandlers) visibleSyncLogs(c *gin.Context, projectID string) ([]domain.SyncLog, bool) {
	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		if !h.requireProjectReader(c, projectID) {
			return nil, false
		}
		return h.sync.LogsForProject(projectID), true
	}
	logs := h.sync.Logs()
	allowed, restricted := h.visibleProjectIDSet(c.Request)
	if !restricted {
		return logs, true
	}
	out := make([]domain.SyncLog, 0, len(logs))
	for _, entry := range logs {
		pid := strings.TrimSpace(entry.ProjectID)
		if pid == "" || allowed[pid] {
			out = append(out, entry)
		}
	}
	return out, true
}

func (h *syncHandlers) syncLogs(c *gin.Context) {
	logs, ok := h.visibleSyncLogs(c, c.Query("projectId"))
	if !ok {
		return
	}
	c.JSON(200, logs)
}

func (h *syncHandlers) syncStatus(c *gin.Context) {
	projectID := strings.TrimSpace(c.Query("projectId"))
	logs, ok := h.visibleSyncLogs(c, projectID)
	if !ok {
		return
	}
	c.JSON(200, map[string]any{"syncing": h.sync.IsSyncing(), "config": h.visibleSyncConfig(c, projectID, logs), "logs": logs})
}

// visibleSyncConfig scopes the last-sync summary to the requested project and
// keeps global diagnostics out of configuration readable by restricted users.
func (h *syncHandlers) visibleSyncConfig(c *gin.Context, projectID string, logs []domain.SyncLog) domain.SyncConfig {
	cfg := h.repo.SyncConfig()
	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		cfg.LastSyncAt, cfg.LastSyncStatus, cfg.LastSyncError = summarizeSyncLogs(logs)
		return cfg
	}
	if _, restricted := h.visibleProjectIDSet(c.Request); restricted {
		cfg.LastSyncError = ""
	}
	return cfg
}

// summarizeSyncLogs reports one project's latest sync round: any failed source
// marks the round failed and its messages become the project-scoped error.
func summarizeSyncLogs(logs []domain.SyncLog) (time.Time, string, string) {
	if len(logs) == 0 {
		return time.Time{}, "", ""
	}
	latest := logs[0]
	at := latest.FinishedAt
	if at.IsZero() {
		at = latest.StartedAt
	}
	status := latest.Status
	round := []domain.SyncLog{latest}
	cutoff := latest.StartedAt
	for _, entry := range logs[1:] {
		if entry.StartedAt.IsZero() {
			continue
		}
		if cutoff.Sub(entry.StartedAt) > 15*time.Minute {
			break
		}
		round = append(round, entry)
		cutoff = entry.StartedAt
	}
	var failures []string
	seen := map[string]bool{}
	for _, entry := range round {
		if entry.Status != "failed" {
			continue
		}
		status = "failed"
		if message := strings.TrimSpace(entry.Message); message != "" && !seen[message] {
			seen[message] = true
			failures = append(failures, message)
		}
	}
	if status == "failed" {
		return at, status, strings.Join(failures, "；")
	}
	return at, status, ""
}

func (h *syncHandlers) syncCreate(c *gin.Context) {
	var req struct {
		IssueID string `json:"issueId"`
		Target  string `json:"target"` // gongfeng, tapd
	}
	if !decode(c, &req) {
		return
	}
	if req.IssueID == "" || req.Target == "" {
		c.JSON(400, map[string]string{"error": "issueId and target are required"})
		return
	}
	issue, ok := h.repo.Issue(req.IssueID)
	if !ok {
		c.JSON(404, map[string]string{"error": "issue not found"})
		return
	}
	if (req.Target == "tapd" || req.Target == "gongfeng") && strings.TrimSpace(issue.TapdID) != "" {
		c.JSON(http.StatusConflict, map[string]string{"error": "该平台需求已手动关联 TAPD ID；如需新建外部单据，请先清空统计关联 ID"})
		return
	}
	if req.Target == "gongfeng" && issue.RepositoryID == "" {
		if project, found := h.repo.Project(issue.ProjectID); found {
			issue.RepositoryID = project.DefaultRepositoryID
		}
	}
	var updated domain.Issue
	var err error
	// Reload auth tokens before pushing
	h.configureSync(h.repo.SyncConfig())
	switch req.Target {
	case "gongfeng":
		updated, err = h.sync.CreateGongfengIssue(h.repo, issue)
	case "tapd":
		updated, err = h.sync.CreateTAPDStory(h.repo, issue)
	default:
		c.JSON(400, map[string]string{"error": "target must be gongfeng or tapd"})
		return
	}
	if err != nil {
		respond(c, err)
		return
	}
	stored, _ := h.repo.Issue(updated.ID)
	c.JSON(200, stored)
}
