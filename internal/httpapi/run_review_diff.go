package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"github.com/gin-gonic/gin"
)

// reviewDiff accepts only repository IDs recorded on this run. A working
// comparison is explicit and never accepts a caller-supplied path or ref.
func (h *runsHandlers) reviewDiff(c *gin.Context, run, owner domain.Run, runnerID string) {
	c.Header("Cache-Control", "private, no-store")
	switch c.Query("base") {
	case "target":
		h.targetDiffHTTP(c, run, owner, runnerID)
		return
	case "working":
		h.workingDiffHTTP(c, run, owner, runnerID)
		return
	case "", "recorded":
		if c.Query("offset") != "" || c.Query("headSha") != "" || c.Query("targetSha") != "" {
			c.JSON(400, gin.H{"error": "仅目标分支对比支持按版本续读"})
			return
		}
	default:
		c.JSON(400, gin.H{"error": "base 必须为 target、working 或 recorded"})
		return
	}
	if user, ok := h.requestUser(c.Request, true); !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后查看运行改动"})
		return
	}
	if run.IsWorkspace() {
		c.JSON(400, gin.H{"error": "请选择有仓库基线的 LOOP 运行"})
		return
	}
	budget, err := strconv.Atoi(c.DefaultQuery("maxBytes", "65536"))
	if err != nil || budget < 1 || budget > gitwork.MaxPatchBytes {
		c.JSON(400, gin.H{"error": "maxBytes 必须在 1 到 1048576 之间"})
		return
	}
	selected := strings.TrimSpace(c.Query("repositoryId"))
	repos := run.RepositoryContexts()
	if selected != "" {
		var matches []domain.RepositoryContext
		for _, r := range repos {
			if r.RepositoryID == selected {
				matches = append(matches, r)
			}
		}
		if len(matches) == 0 {
			c.JSON(404, gin.H{"error": "本次运行不包含该仓库"})
			return
		}
		repos = matches
	}
	if len(repos) == 0 {
		c.JSON(409, gin.H{"error": "本次运行没有记录代码仓库"})
		return
	}
	var sections []gitwork.ReviewDiff
	if runnerID == "" {
		_, root, reason := h.localBrowseRoot(run, owner)
		if reason != "" {
			c.JSON(409, gin.H{"error": reason})
			return
		}
		sections = gitwork.WorkspaceReviewDiff(c.Request.Context(), root, repos)
	} else {
		if machine, found := h.repo.Runner(runnerID); found && machine.Status == domain.RunnerStatusOffline {
			c.JSON(http.StatusConflict, gin.H{"error": "执行机器当前离线，请在机器重新连接后查看已提交的改动"})
			return
		}
		request := domain.RunnerWorkspaceRequest{RunID: runnerWorkspaceRunID(run), RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout, Operation: domain.RunnerWorkspaceOperationReviewDiff, Repositories: repos}
		response, status, reason := h.requestRunnerWorkspace(c.Request.Context(), runnerID, request)
		if status != 0 {
			c.JSON(status, gin.H{"error": reason})
			return
		}
		if response.Error != "" || response.Status >= http.StatusBadRequest {
			if response.Status == http.StatusNotFound || response.Status == http.StatusGone {
				c.JSON(http.StatusGone, gin.H{"error": "执行机器上的工作区已回收或不存在"})
				return
			}
			c.JSON(runnerWorkspaceErrorStatus(response.Status), gin.H{"error": "执行机器无法读取工作区，请核对远程工作区状态和 Runner 版本"})
			return
		}
		if err := json.Unmarshal(response.Payload, &sections); err != nil {
			c.JSON(502, gin.H{"error": "执行机器返回了无效的代码变更"})
			return
		}
	}
	if len(sections) != len(repos) {
		c.JSON(409, gin.H{"error": "工作区不可用或仓库结果不完整"})
		return
	}
	items := make([]gin.H, 0, len(sections))
	truncated := false
	for i, section := range sections {
		if section.Repository != repos[i].Name {
			c.JSON(502, gin.H{"error": "执行机器返回的仓库与运行记录不一致"})
			return
		}
		if len(section.Diff) > budget {
			end := budget
			for end > 0 && !utf8.RuneStart(section.Diff[end]) {
				end--
			}
			section.Diff = section.Diff[:end]
			section.Truncated = true
		}
		budget -= len(section.Diff)
		truncated = truncated || section.Truncated
		items = append(items, gin.H{"repositoryId": repos[i].RepositoryID, "repository": section.Repository, "diff": section.Diff, "problem": section.Problem, "truncated": section.Truncated})
	}
	c.JSON(200, gin.H{"base": "recorded", "runId": run.ID, "truncated": truncated, "repositories": items})
}
