package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"github.com/gin-gonic/gin"
)

const localResources = "platform-local"

func (h *runnersHandlers) resourceMachines(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.isPlatformAdmin(c.Request) {
		c.AbortWithStatus(403)
		return
	}
	out := []gin.H{}
	for _, r := range h.repo.Runners() {
		if r.OwnerUserID == 0 {
			out = append(out, gin.H{"id": r.ID, "name": r.Name, "status": r.Status})
		}
	}
	if h.engine != nil && len(h.engine.LocalResourceRoots().Roots) > 0 {
		out = append(out, gin.H{"id": localResources, "name": "Local worker", "status": "online"})
	}
	c.JSON(200, out)
}

type resourceState struct {
	Status   string     `json:"status"`
	Revision int        `json:"revision"`
	Project  string     `json:"project,omitempty"`
	User     int64      `json:"user,omitempty"`
	Issue    int        `json:"issue,omitempty"`
	Task     string     `json:"task,omitempty"`
	LastUsed time.Time  `json:"lastUsed"`
	Saved    *time.Time `json:"saved,omitempty"`
	Failure  string     `json:"failure,omitempty"`
	Release  bool       `json:"release"`
	Archive  bool       `json:"archive"`
	Discard  bool       `json:"discard"`
}

type resourceAction struct {
	RunID    string   `json:"runId"`
	Revision int      `json:"revision"`
	Action   string   `json:"action"`
	Confirm  string   `json:"confirm"`
	IDs      []string `json:"ids"`
}

func (h *runnersHandlers) runnerResources(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil {
		c.AbortWithStatus(401)
		return
	}
	id := c.Param("id")
	admin := h.isPlatformAdmin(c.Request)
	var r domain.Runner
	if id == localResources {
		if !admin || h.engine == nil || len(h.engine.LocalResourceRoots().Roots) == 0 {
			c.AbortWithStatus(403)
			return
		}
	} else {
		r, ok = h.repo.Runner(id)
		if !ok {
			c.AbortWithStatus(404)
			return
		}
		if r.OwnerUserID == 0 && !admin || r.OwnerUserID != 0 && r.OwnerUserID != user.ID {
			c.AbortWithStatus(403)
			return
		}
	}
	if c.Request.Method == http.MethodPost {
		var a resourceAction
		if !decode(c, &a) {
			return
		}
		h.resourceAction(c, r, user.ID, admin, a)
		return
	}
	events, err := h.repo.ResourceEvents(id, r.OwnerUserID)
	if err != nil {
		respond(c, err)
		return
	}
	if c.Query("history") == "1" {
		c.JSON(200, events)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 65*time.Second)
	defer cancel()
	q := domain.ResourceQuery{Sizes: c.Query("sizes") == "1"}
	var sample domain.MachineUsage
	if id == localResources {
		sample = h.engine.LocalResourceRoots().Inventory(ctx, q.Sizes)
	} else if err = h.resourceRPC(ctx, r, q, &sample); err != nil || sample.At.IsZero() {
		c.JSON(503, gin.H{"error": "无法采集资源，请检查 Runner 是否在线并已升级"})
		return
	}
	ids := make([]string, 0, len(sample.Workspaces))
	for _, w := range sample.Workspaces {
		ids = append(ids, w.RunID)
	}
	states, tasks, err := h.resourceStates(r, ids, admin)
	if err != nil {
		respond(c, err)
		return
	}
	for _, w := range sample.Workspaces {
		s := states[w.RunID]
		if w.LastUsed != nil && w.LastUsed.After(s.LastUsed) {
			s.LastUsed = *w.LastUsed
		}
		if w.Busy {
			s.Release = false
			s.Archive = false
			s.Discard = false
		}
		states[w.RunID] = s
	}
	c.JSON(200, gin.H{"machine": sample, "runs": states, "tasks": tasks, "limit": r.MaxConcurrency, "events": events})
}

func (h *runnersHandlers) resourceRPC(ctx context.Context, r domain.Runner, q domain.ResourceQuery, out any) error {
	if h.runnerControls == nil || r.Status != domain.RunnerStatusOnline {
		return errRunnerWorkspaceUnavailable
	}
	res, err := h.runnerControls.requestWorkspace(ctx, r.ID, domain.RunnerWorkspaceRequest{
		Operation: domain.RunnerWorkspaceOperationResources, Resources: &q, WorkspaceRootOwnerID: r.OwnerUserID,
	})
	if err != nil || res.Status != 200 || res.Error != "" {
		return errRunnerWorkspaceUnavailable
	}
	return json.Unmarshal(res.Payload, out)
}

func (h *runnersHandlers) resourceStates(r domain.Runner, ids []string, admin bool) (map[string]resourceState, map[string]int, error) {
	runs, meta, err := h.repo.ResourceRuns(ids)
	if err != nil {
		return nil, nil, err
	}
	tasks := map[string]int{}
	activity := map[string]string{}
	if r.ID != "" {
		active, err := h.repo.ResourceTasks(r.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, t := range active {
			status := t.Status
			if t.Action == domain.RunnerTaskActionCleanupRun {
				status = "cleanup"
			}
			tasks[status]++
			if activity[t.RunID] == "" || activity[t.RunID] == "queued" {
				activity[t.RunID] = status
			}
		}
	}
	now := time.Now().UTC()
	out := map[string]resourceState{}
	projects := map[string]string{}
	for id, run := range runs {
		ec := run.ExecutionContext
		// The machine may report arbitrary IDs. Never disclose another machine's
		// run metadata, even for a member who owns a shared Runner.
		if ec.ExecutionRunnerID != r.ID || r.ID != "" && ec.ExecutionMode != domain.ExecutionModeRunner {
			continue
		}
		m := meta[id]
		s := resourceState{Status: run.Status, Revision: run.Revision, Issue: ec.IssueNumber, User: ec.ResponsibleUserID, Task: activity[id], Saved: m.SavedAt, LastUsed: run.UpdatedAt}
		if _, ok := projects[ec.ProjectID]; !ok {
			projects[ec.ProjectID] = ec.ProjectID
			if p, ok := h.repo.Project(ec.ProjectID); ok {
				projects[ec.ProjectID] = p.Name
			}
		}
		s.Project = projects[ec.ProjectID]
		if m.LastUsedAt.After(s.LastUsed) {
			s.LastUsed = m.LastUsedAt
		}
		if m.Error != "" {
			s.Failure = archiveFailureKind(m.Error)
		}
		available := !run.WorkspaceEditUntil.After(now) && !run.WorkspaceCleanupNotBefore.After(now) && (m.LeaseUntil == nil || m.LeaseUntil.Before(now))
		inactive := run.Status != "running" && run.Status != "queued"
		s.Release = available && (inactive && s.Task == "" || r.ID != "" && s.Task == "queued")
		s.Archive = admin && available && inactive && s.Task == "" && run.WorkspaceCleanedAt.IsZero() && ec.ParentRunID == "" && (ec.WorkspaceRunID == "" || ec.WorkspaceRunID == run.ID) && repo.WorkspaceArchiveReady(run, m, now)
		s.Discard = s.Archive && m.Error != "" && m.SaveFailures > 0
		out[id] = s
	}
	return out, tasks, nil
}

func (h *runnersHandlers) resourceAction(c *gin.Context, r domain.Runner, user int64, admin bool, a resourceAction) {
	if !runtime.ValidResourceRunID(a.RunID) || len(a.IDs) > 256 || a.Action != "release" && a.Action != "archive" && a.Action != "discard" {
		c.AbortWithStatus(400)
		return
	}
	if r.ID != "" && r.Status != domain.RunnerStatusOnline {
		c.AbortWithStatus(503)
		return
	}
	if a.Action != "release" && !admin {
		c.AbortWithStatus(403)
		return
	}
	if a.Action == "discard" && a.Confirm != a.RunID {
		c.AbortWithStatus(400)
		return
	}
	states, _, err := h.resourceStates(r, []string{a.RunID}, admin)
	if err != nil {
		respond(c, err)
		return
	}
	s, ok := states[a.RunID]
	if !ok || s.Revision != a.Revision || a.Action == "release" && (!s.Release || len(a.IDs) == 0) || a.Action == "archive" && !s.Archive || a.Action == "discard" && !s.Discard {
		c.JSON(409, gin.H{"error": "资源已变化、正在使用或不属于该机器，请刷新"})
		return
	}
	event := repo.RunnerResourceEvent{UserID: user, RunID: a.RunID, RunnerID: c.Param("id"), OwnerID: r.OwnerUserID, Action: a.Action}
	if err = h.repo.StartResourceAction(&event); err != nil {
		respond(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()
	outcome := "completed"
	if a.Action == "release" {
		if r.ID == "" {
			err = h.engine.ReleaseLocalContainers(ctx, a.RunID, a.IDs)
		} else {
			var success bool
			err = h.resourceRPC(ctx, r, domain.ResourceQuery{Release: a.RunID, IDs: a.IDs}, &success)
			if err == nil && !success {
				err = errors.New("runner refused")
			}
		}
	} else if h.engine != nil {
		err = h.engine.ReclaimResourceWorkspace(ctx, r.ID, a.RunID, a.Revision, a.Action == "discard")
		if r.ID != "" {
			outcome = "queued"
		}
	} else {
		err = repo.ErrWorkspaceInUse
	}
	if err != nil {
		outcome = "unconfirmed"
	}
	if logErr := h.repo.FinishResourceAction(event.ID, outcome); logErr != nil {
		respond(c, logErr)
		return
	}
	if err != nil {
		c.JSON(409, gin.H{"error": "未确认回收完成，请刷新检查资源、归档状态及空闲保护期"})
		return
	}
	c.JSON(200, gin.H{"outcome": outcome})
}

// Keep host paths and provider output out of the browser.
func archiveFailureKind(message string) string {
	msg := strings.ToLower(message)
	for _, kind := range []struct {
		code    string
		matches []string
	}{
		{"count", []string{"file count limit"}},
		{"limit", []string{"超限", "超过", "too large", "exceeds", "limit exceeded"}},
		{"disk", []string{"no space left", "disk quota"}},
		{"permission", []string{"permission denied", "access denied"}},
		{"timeout", []string{"deadline exceeded", "timeout", "超时"}},
		{"offline", []string{"unavailable", "offline", "离线"}},
	} {
		for _, word := range kind.matches {
			if strings.Contains(msg, word) {
				return kind.code
			}
		}
	}
	return "checkpoint"
}
