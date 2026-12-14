package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"

	"agentflow/internal/platformupdate"

	"github.com/gin-gonic/gin"
)

type platformUpdateHandlers struct {
	*deps
	catalog *platformupdate.Catalog
	mu      sync.Mutex // serialize worker replacement on this API instance
}

type platformUpdateStatus struct {
	platformupdate.Snapshot
	Current    platformupdate.Build `json:"current"`
	Mode       string               `json:"mode"`
	Available  bool                 `json:"available"`
	CanUpgrade bool                 `json:"canUpgrade"`
	Job        *platformupdate.Job  `json:"job,omitempty"`
}

func (h *platformUpdateHandlers) status(ctx context.Context, snapshot platformupdate.Snapshot, admin bool) (platformUpdateStatus, platformupdate.Installation, error) {
	_, commit := buildCommit()
	current := platformupdate.Current(commit, snapshot.History)
	target, available := snapshot.Update(current.Tag)
	install := platformupdate.Detect(ctx, current)
	status := platformUpdateStatus{Snapshot: snapshot, Current: current, Mode: install.Mode, Available: available}
	if !admin || install.Mode != "compose" {
		return status, install, nil
	}
	job, err := install.Job(ctx)
	if err != nil {
		return status, install, err
	}
	status.Job = job
	// A post-start schema step may fail after the new API is already serving.
	retry := job != nil && job.State == "failed" && job.Target == current.Tag && current.Tag == snapshot.Latest && !snapshot.CheckFailed
	status.CanUpgrade = (job == nil || job.State != "running") && (available && target.CanUpgradeFrom(current.Tag) || retry)
	return status, install, nil
}

func (h *platformUpdateHandlers) versions(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	snapshot := h.catalog.Cached()
	if check := c.Query("check"); check == "auto" || check == "1" {
		snapshot = h.catalog.Check(check == "1")
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	status, _, err := h.status(ctx, snapshot, h.isPlatformAdmin(c.Request))
	if err != nil {
		status.Mode = "unavailable"
	}
	c.JSON(http.StatusOK, status)
}

func (h *platformUpdateHandlers) upgrade(c *gin.Context) {
	if !h.platformAdminWrite(c) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512)
	var input struct {
		Target string `json:"target"`
	}
	if !decodeLimit(c, &input, 4096) {
		return
	}
	if !platformupdate.ValidTag(input.Target) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的平台版本号"})
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	snapshot := h.catalog.Check(true)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	status, install, err := h.status(ctx, snapshot, true)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "无法读取升级任务，请检查 Docker 服务。"})
		return
	}
	if status.Job != nil && status.Job.State == "running" && status.Job.Target == input.Target {
		c.JSON(http.StatusAccepted, status.Job)
		return
	}
	if !status.CanUpgrade || input.Target != snapshot.Latest {
		c.JSON(http.StatusConflict, gin.H{"error": "升级条件已变化，请重新检查更新。"})
		return
	}
	job, err := install.Start(ctx, status.Current, input.Target, status.Job)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "无法启动升级任务，请检查 Docker 服务后重试。"})
		return
	}
	c.JSON(http.StatusAccepted, job)
}
