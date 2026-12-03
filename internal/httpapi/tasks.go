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

	statuses := h.repo.RunStatuses()
	activeRuns := h.repo.RunsWithActiveNodes()
	tasks := h.repo.Tasks()
	for i, task := range tasks {
		runStatus, ok := statuses[task.RunID]
		if !ok {
			// A settled run may be deleted after cancellation while its task is
			// still marked running.  Leaving that dangling relation untouched
			// makes the issue look permanently active and the LOOP pane wait for a
			// run that can never appear.  A non-empty missing RunID is terminal;
			// converge active task states so the issue can be dispatched again.
			if strings.TrimSpace(task.RunID) != "" && (task.Status == "queued" || task.Status == "dispatched" || task.Status == "running") {
				_ = h.repo.UpdateTaskStatus(task, "cancelled")
				tasks[i].Status = "cancelled"
			}
			continue
		}
		status := taskStatusFromRun(runStatus)
		if activeRuns[task.RunID] && (status == "failed" || status == "cancelled") {
			status = "running"
		}
		if status == "" || status == task.Status {
			continue
		}
		_ = h.repo.UpdateTaskStatus(task, status)
		tasks[i].Status = status
	}
	latest := latestTaskByIssue(tasks)
	for issueID, task := range keepLiveLanes(tasks, latest) {
		latest[issueID] = task
	}
	h.syncIssuesToLatestTask(latest)
}

// keepLiveLanes keeps a requirement on a lane that is still working when the
// newest-CreatedAt choice settled it on a lane that already finished.
//
// CreatedAt is not always a lane's creation order: PutTask stamps it when the
// row is first written and dispatch writes the task before it starts the run,
// so a lane that waits behind the executor limit can carry a later instant
// than a re-dispatched lane that already reached a gate and settled. On an
// exact tie taskNewer already prefers the live lane; this covers the strictly
// later settled lane. Among several live lanes a freshly queued one (the
// engine has not started it yet) outranks a running one, then the ID keeps the
// choice stable.
func keepLiveLanes(tasks []domain.Task, latest map[string]domain.Task) map[string]domain.Task {
	live := map[string]domain.Task{}
	for _, task := range tasks {
		if !laneLive(task.Status) {
			continue
		}
		prev, ok := live[task.IssueID]
		if !ok || (task.Status == "queued" && prev.Status != "queued") ||
			(task.Status == prev.Status && task.ID > prev.ID) {
			live[task.IssueID] = task
		}
	}
	out := make(map[string]domain.Task, len(live))
	for issueID, task := range live {
		if chosen, ok := latest[issueID]; ok && laneLive(chosen.Status) {
			continue
		}
		out[issueID] = task
	}
	return out
}

// latestTaskByIssue picks each issue's newest task: the later CreatedAt wins.
// An exact tie needs the same instant down to the nanosecond stored in the
// payload: dispatch stamps each task with time.Now(), so freshly created
// lanes never tie, and the store returns rows in no defined order (payloadList
// has no ORDER BY and the sort in TasksRepo.Tasks is not stable), so the input
// order must not decide one. On a tie the live lane wins (queued/dispatched/
// running over settled lanes): linking an issue to its latest task exists to
// keep the requirement 进行中 while a lane still works, and ID text is not a
// creation signal ("task-<unixnano>" rerun lanes sort before "task-primary-
// <hash>" ones). Two live or two settled lanes fall back to the ID for a
// stable, repeatable choice. Tasks without an IssueID are skipped.
func latestTaskByIssue(tasks []domain.Task) map[string]domain.Task {
	latest := map[string]domain.Task{}
	for _, task := range tasks {
		if task.IssueID == "" {
			continue
		}
		prev, ok := latest[task.IssueID]
		if !ok || taskNewer(task, prev) {
			latest[task.IssueID] = task
		}
	}
	return latest
}

// taskNewer reports whether a is the lane to link the issue to: a strictly
// later CreatedAt always wins; on an exact tie a live lane outranks a settled
// one, then the ID keeps the choice stable whatever order the store returned.
func taskNewer(a, b domain.Task) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	liveA, liveB := laneLive(a.Status), laneLive(b.Status)
	if liveA != liveB {
		return liveA
	}
	return a.ID > b.ID
}

// laneLive reports whether a task status means the lane is still working.
// It mirrors the statuses issueStatusFromLatestTask maps to 进行中.
func laneLive(status string) bool {
	switch status {
	case "queued", "dispatched", "running":
		return true
	}
	return false
}

// syncIssuesToLatestTask points every issue at its latest task and derives the
// issue status from it, patching only issues whose linkage or status changed.
func (h *tasksHandlers) syncIssuesToLatestTask(latest map[string]domain.Task) {
	for _, issue := range h.repo.Issues() {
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

// markIssueRunActive points a just-dispatched requirement at its new task and
// marks it 进行中. Every dispatch is a new lane of work: a delivered requirement
// (已完成) and one whose earlier LOOP settled (评审中/已阻塞/已取消) must show it
// while the new run works, not after the run's first node starts.
func markIssueRunActive(d *deps, issueID, taskID string) {
	if issueID == "" || taskID == "" || d == nil || d.repo == nil {
		return
	}
	_, _ = d.repo.PatchIssue(issueID, func(current *domain.Issue) error {
		if strings.EqualFold(current.Status, "closed") {
			return nil
		}
		current.LatestTaskID = taskID
		current.Status = "in_progress"
		return nil
	})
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
	case "running", "queued", "dispatched":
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
