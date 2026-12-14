package httpapi

import (
	"net/http"
	"strings"
	stdsync "sync"
	"time"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

// tasksHandlers 持有任务列表/详情与跨领域的任务状态同步节流状态。
// issues 领域经注入的指针触发 syncTasks。
type tasksHandlers struct {
	*deps
	syncTasksMu stdsync.Mutex
	syncTasksAt time.Time
}

func (h *tasksHandlers) tasks(c *gin.Context) {
	h.syncTasks()
	tasks := h.repo.Tasks()
	if allowedProjects, restricted := h.visibleProjectIDSet(c.Request); restricted {
		user, authenticated := h.requestUser(c.Request, true)
		issueProjects := map[string]string{}
		for _, issue := range h.repo.Issues() {
			issueProjects[issue.ID] = issue.ProjectID
		}
		var runHeaders map[string]domain.Run
		visible := make([]domain.Task, 0, len(tasks))
		for _, task := range tasks {
			projectID := issueProjects[task.IssueID]
			if projectID != "" {
				if !allowedProjects[projectID] {
					continue
				}
			} else if task.RunID != "" {
				if runHeaders == nil {
					runHeaders = map[string]domain.Run{}
					if runs, err := h.repo.RunSummariesFor(domain.AnalyticsFilter{}, ""); err == nil {
						for _, run := range runs {
							runHeaders[run.ID] = run
						}
					}
				}
				run, ok := runHeaders[task.RunID]
				if !ok || run.ID == "" {
					continue
				}
				if rp := domain.RunProjectID(run, ""); rp != "" {
					if !allowedProjects[rp] {
						continue
					}
				} else if !authenticated || user.ID <= 0 || run.ExecutionContext.ResponsibleUserID != user.ID {
					continue
				}
			} else {
				continue
			}
			visible = append(visible, publicTask(task))
		}
		c.JSON(200, visible)
		return
	}
	for i := range tasks {
		tasks[i] = publicTask(tasks[i])
	}
	c.JSON(200, tasks)
}

func (h *tasksHandlers) task(c *gin.Context) {
	h.syncTasks()
	task, ok := h.repo.Task(c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	if issue, found := h.repo.Issue(task.IssueID); found && strings.TrimSpace(issue.ProjectID) != "" {
		if !h.requireProjectReader(c, issue.ProjectID) {
			return
		}
	} else if _, restricted := h.visibleProjectIDSet(c.Request); restricted {
		allowed := false
		if task.RunID != "" {
			if run, err := h.repo.RunHeader(task.RunID); err == nil && run.ID != "" {
				if rp := domain.RunProjectID(run, ""); rp != "" {
					if !h.requireProjectReader(c, rp) {
						return
					}
					allowed = true
				} else if user, ok := h.requestUser(c.Request, true); ok && user.ID > 0 && run.ExecutionContext.ResponsibleUserID == user.ID {
					allowed = true
				}
			}
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "只有项目成员、项目 Owner 或平台管理员可以查看该项目的内容"})
			return
		}
	}
	c.JSON(http.StatusOK, publicTask(task))
}

func publicTask(task domain.Task) domain.Task {
	task.Repository = domain.PublicRepositoryContext(task.Repository)
	return task
}

// settleIssueTasks moves one issue's Tasks onto runs that already finished.
// The periodic sync is throttled, so a close right after a run settles would
// otherwise still read the Task as running. Issue status is left to syncTasks.
func (h *tasksHandlers) settleIssueTasks(issueID string) {
	for _, task := range h.repo.Tasks() {
		if task.IssueID != issueID || strings.TrimSpace(task.RunID) == "" {
			continue
		}
		run, ok := h.repo.RunView(task.RunID)
		if !ok || run.HasActiveNode() {
			continue
		}
		status := taskStatusFromRun(run.Status)
		if (status != "completed" && status != "failed" && status != "cancelled") || status == task.Status {
			continue
		}
		_ = h.repo.UpdateTaskStatus(task, status)
	}
}

// syncTasks 由 issues/tasks 两个领域共同触发，2 秒内只跑一轮。
func (h *tasksHandlers) syncTasks() {
	h.syncTasksMu.Lock()
	defer h.syncTasksMu.Unlock()
	if time.Since(h.syncTasksAt) < 2*time.Second {
		return
	}
	h.syncTasksAt = time.Now()

	states, err := h.repo.TaskSyncStates()
	if err != nil {
		return
	}
	tasks := make([]domain.Task, 0, len(states))
	conflicts := make(map[string]bool)
	for _, state := range states {
		task := state.TaskHeader()
		status := taskStatusFromRun(state.RunStatus)
		if !state.RunFound {
			// A deleted run must not leave its task permanently running. A
			// reservation without a run ID, on the other hand, is still valid.
			if strings.TrimSpace(task.RunID) != "" && (task.Status == "queued" || task.Status == "dispatched" || task.Status == "running") {
				status = "cancelled"
			}
		} else if state.Active && (status == "failed" || status == "cancelled") {
			status = "running"
		}
		if status != "" && status != task.Status {
			if saved, err := h.repo.ApplyTaskSyncStatus(state, status); err != nil || !saved {
				// Do not publish an older task as latest if the newest changed
				// underneath us. Re-evaluate this issue on the next sync.
				conflicts[task.IssueID] = true
				continue
			}
			task.Status = status
		}
		tasks = append(tasks, task)
	}
	latest := latestTaskByIssue(tasks)
	for issue := range conflicts {
		delete(latest, issue)
	}
	h.syncIssuesToLatestTask(latest)
}

// latestTaskByIssue picks each issue's newest task: the later CreatedAt wins,
// and on a tie the larger ID wins. Tasks without an IssueID are skipped.
func latestTaskByIssue(tasks []domain.Task) map[string]domain.Task {
	latest := map[string]domain.Task{}
	for _, task := range tasks {
		if task.IssueID == "" {
			continue
		}
		prev, ok := latest[task.IssueID]
		if !ok || task.CreatedAt.After(prev.CreatedAt) || (task.CreatedAt.Equal(prev.CreatedAt) && task.ID > prev.ID) {
			latest[task.IssueID] = task
		}
	}
	return latest
}

// syncIssuesToLatestTask points every issue at its latest task and derives the
// issue status from it, patching only issues whose linkage or status changed.
func (h *tasksHandlers) syncIssuesToLatestTask(latest map[string]domain.Task) {
	ids := make([]string, 0, len(latest))
	for id := range latest {
		ids = append(ids, id)
	}
	issues, err := h.repo.IssueTaskStates(ids)
	if err != nil {
		return
	}
	for _, issue := range issues {
		task, ok := latest[issue.ID]
		if !ok {
			continue
		}
		next := issue
		next.LatestTaskID = task.ID
		next.Status = issueStatusFromLatestTask(issue, task.Status)
		if next.LatestTaskID == issue.LatestTaskID && next.Status == issue.Status {
			continue
		}
		_, _ = h.repo.PatchIssue(issue.ID, func(current *domain.Issue) error {
			current.LatestTaskID = task.ID
			current.Status = issueStatusFromLatestTask(*current, task.Status)
			return nil
		})
	}
}

// rejectBlockedIssueRun 由 tasks/runs 两个领域共同调用（跨领域共享走包级函数）。
func rejectBlockedIssueRun(d *deps, c *gin.Context, runID string) bool {
	run, ok := d.repo.RunView(runID)
	if !ok {
		return false
	}
	issueID := strings.TrimSpace(run.ExecutionContext.IssueID)
	if issueID == "" {
		return false
	}
	issue, found := d.repo.Issue(issueID)
	if !found {
		return false
	}
	reason := issue.ExecutionBlockedReason()
	if reason == "" {
		return false
	}
	c.JSON(409, map[string]string{"error": reason})
	return true
}

func taskStatusFromRun(runStatus string) string {
	return map[string]string{"queued": "queued", "running": "running", "waiting": "running", "succeeded": "completed", "failed": "failed", "cancelled": "cancelled"}[runStatus]
}

func issueStatusFromLatestTask(issue domain.Issue, taskStatus string) string {
	if strings.EqualFold(issue.Status, "closed") {
		return "closed"
	}
	if issue.TrackerClosed() {
		return "closed"
	}
	if issue.DeliveryLocked() {
		return "done"
	}
	switch taskStatus {
	case "running":
		return "in_progress"
	case "completed":
		if issue.Status == "done" {
			return "done"
		}
		return "in_review"
	case "failed":
		return "blocked"
	case "cancelled":
		if issue.Status == "done" {
			return "done"
		}
		return "cancelled"
	default:
		return issue.Status
	}
}
