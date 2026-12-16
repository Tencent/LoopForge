package httpapi

import (
	"net/http"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

// Manual defaults are optional on servers that only support shared project machines.
type manualRunnerDefaults interface {
	ResolveManualRunnerDefaults(int64, string) repo.RunnerDefaults
}

// runnerDiscovery is intentionally narrower than the machine management API.
// Only shared machines may be bound to a requirement, including the caller's own.
func (h *runnersHandlers) runnerDiscovery(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后查看执行机器"})
		return
	}
	projectID := strings.TrimSpace(c.Query("projectId"))
	if projectID != "" {
		project, found := h.repo.Project(projectID)
		if !found || project.ArchivedAt != nil || !project.HasWritableMember(user.ID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "没有该项目的执行权限"})
			return
		}
	}
	manual, supportsOwn := any(h.repo).(manualRunnerDefaults)
	resolve := h.repo.ResolveRunnerDefaults
	if supportsOwn {
		resolve = manual.ResolveManualRunnerDefaults
	}
	list := h.repo.RunnersForUser(user.ID, projectID)
	if projectID != "" {
		list = slices.DeleteFunc(list, func(m repo.RunnerProjectView) bool {
			return !m.CanUseInProject && !(supportsOwn && m.OwnerUserID == user.ID)
		})
	}
	ids := make([]string, 0, len(list))
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	loads, err := h.repo.RunnerLoadSnapshots(ids)
	if err != nil {
		respond(c, err)
		return
	}
	platform, err := h.platformRunnerStatus(c.Request.Context(), projectID, false)
	if err != nil {
		respond(c, err)
		return
	}
	defaults := resolve(user.ID, projectID)
	mode := defaults.ProjectRunnerMode
	if mode == "" {
		mode = domain.RunnerSelectionModePlatform
	}
	defaultID := ""
	items := make([]gin.H, 0, len(ids))
	for _, m := range list {
		if m.ID == defaults.Runner.ID {
			defaultID, mode = m.ID, "runner"
		}
		runtimes := make([]gin.H, 0, len(m.Runtimes))
		for _, rt := range m.Runtimes {
			runtimes = append(runtimes, gin.H{"provider": rt.Provider, "status": rt.Status, "version": rt.Version})
		}
		scope := "owner"
		if m.CanUseInProject {
			scope = "members"
			if m.SharedWithProject(projectID) {
				scope = "project"
			}
		}
		items = append(items, gin.H{"id": m.ID, "name": m.Name, "owned": m.OwnerUserID == user.ID,
			"sharingScope": scope, "canUseForOwnRuns": m.OwnerUserID == user.ID && (projectID == "" || supportsOwn || m.CanUseInProject),
			"canUseInProject": m.CanUseInProject, "canAutoAssign": m.CanUseInProject, "os": m.OS, "arch": m.Arch, "runnerVersion": m.RunnerVersion,
			"status": m.Status, "lastSeenAt": m.LastSeenAt, "runLimit": m.RunLimit, "maxConcurrency": m.MaxConcurrency, "load": loads[m.ID],
			"nativeSandboxAvailable": m.NativeSandboxAvailable, "supportsDockerLimits": m.SupportsDockerSandboxLimits(),
			"allowPrivilegedSandbox": m.AllowPrivilegedSandbox, "runtimes": runtimes})
	}
	c.JSON(http.StatusOK, gin.H{"projectId": projectID, "defaultRunnerId": defaultID, "defaultMode": mode, "runners": items,
		"platform": gin.H{"name": platform.Name, "status": platform.Status, "runLimit": platform.RunLimit, "load": platform.Load, "cloudPool": platform.CloudPool, "cloudPoolOnline": platform.CloudPoolOnline}})
}
