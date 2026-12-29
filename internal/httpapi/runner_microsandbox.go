package httpapi

import (
	"net/http"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

// Microsandbox dedicated report endpoint and display helpers.
// All handlers belong to runnersHandlers (FR-004, machine plane).

// 路由: g.POST("/runners/microsandbox/report", h.runnerMicrosandboxReport)
func (h *runnersHandlers) runnerMicrosandboxReport(c *gin.Context) {
	runner, ok := h.runnerSessionAuth(c)
	if !ok {
		return
	}
	var input domain.MicrosandboxReport
	if !decode(c, &input) {
		return
	}
	now := time.Now().UTC()
	if err := domain.ValidateMicrosandboxReport(input, now); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Machine identity comes exclusively from the Bearer session; runnerId in
	// body is never trusted. Reports never refresh runners.last_seen_at.
	if err := h.repo.ApplyRunnerMicrosandboxReport(runner.ID, input); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store microsandbox report"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"onlineSeq":  runner.OnlineSeq,
		"serverTime": now,
	})
}

// microsandboxPersonalSharedReadyCount counts ready personal/shared machines deduplicated
// by machine identity (full load still counts; per-viewer CanUseInConversation gate).
func microsandboxPersonalSharedReadyCount(views []repo.RunnerProjectView) int {
	seen := map[string]bool{}
	count := 0
	for _, view := range views {
		if view.CanUseInConversation && !seen[view.ID] {
			seen[view.ID] = true
			msb := domain.BuildMicrosandboxView(view.Runner, true)
			if msb.CountedReady {
				count++
			}
		}
	}
	return count
}
