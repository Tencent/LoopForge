package httpapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"github.com/gin-gonic/gin"
)

type workingSection struct {
	gitwork.WorkingReview
	RepositoryID string `json:"repositoryId"`
	WorkBranch   string `json:"workBranch"`
}

// workingDiffHTTP keeps the target comparison unchanged and serves explicitly
// labelled, paged index/worktree changes from the run's recorded repositories.
func (h *runsHandlers) workingDiffHTTP(c *gin.Context, run, owner domain.Run, runner string) {
	c.Header("Cache-Control", "private, no-store")
	if user, ok := h.requestUser(c.Request, true); !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后查看运行改动"})
		return
	}
	id, scope := strings.TrimSpace(c.Query("repositoryId")), c.Query("scope")
	limit, err := strconv.Atoi(c.DefaultQuery("maxBytes", "65536"))
	offset, offErr := strconv.Atoi(c.DefaultQuery("offset", "0"))
	state := c.Query("state")
	if run.IsWorkspace() || (scope != "staged" && scope != "unstaged") || err != nil || limit < 1 || limit > gitwork.MaxPatchBytes ||
		offErr != nil || offset < 0 || offset > gitwork.MaxWorkingOffset ||
		(offset > 0 && (id == "" || c.Query("headSha") == "" || !validWorkingState(state))) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择有效的工作区变更范围；续读需要原工作提交和变更状态"})
		return
	}
	var repos []domain.RepositoryContext
	for _, rc := range run.RepositoryContexts() {
		if id == "" || rc.RepositoryID == id {
			repos = append(repos, rc)
		}
	}
	if len(repos) == 0 || (id != "" && len(repos) != 1) {
		c.JSON(http.StatusNotFound, gin.H{"error": "当前运行没有匹配的仓库"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	root := ""
	if runner == "" {
		if owner.WorkspaceRoot == "" {
			owner.WorkspaceRoot, owner.WorkspaceHost = run.WorkspaceRoot, run.WorkspaceHost
		}
		var reason string
		root, reason = h.engine.LocalRunWorkspace(owner)
		if reason != "" {
			c.JSON(http.StatusConflict, gin.H{"error": reason})
			return
		}
		unlock := h.acquireWorkspaceFileSlot(c, owner.ID)
		if unlock == nil {
			return
		}
		defer unlock()
	}
	sections := make([]workingSection, 0, len(repos))
	truncated := false
	for _, rc := range repos {
		out := workingSection{RepositoryID: rc.RepositoryID, WorkBranch: rc.WorkBranch}
		out.Repository, out.Scope = rc.Name, scope
		if rc.ReadOnly || rc.AlignOnly {
			out.Problem = "read_only"
		} else {
			req := domain.WorkingReviewRequest{Scope: scope, Offset: offset, MaxBytes: limit}
			if runner == "" {
				out.WorkingReview = gitwork.WorkspaceWorkingReview(ctx, root, rc, req)
			} else {
				request := domain.RunnerWorkspaceRequest{
					Operation: domain.RunnerWorkspaceOperationWorkingReview, RunID: runnerWorkspaceRunID(run),
					RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout,
					Repositories:  []domain.RepositoryContext{{RepositoryID: rc.RepositoryID, Name: rc.Name, WorkBranch: rc.WorkBranch, WorkspaceDir: rc.WorkspaceDir}},
					WorkingReview: &req,
				}
				response, status, _ := h.requestRunnerWorkspace(ctx, runner, request)
				var section gitwork.WorkingReview
				if status != 0 || response.Status >= 400 || response.Error != "" || json.Unmarshal(response.Payload, &section) != nil ||
					section.Repository != rc.Name || section.Scope != scope || len(section.Diff) > limit ||
					(section.Problem == "" && (!validWorkingHead(section.HeadSHA) || !validWorkingState(section.State) || section.Files == nil)) {
					out.Problem = "runner_unavailable"
				} else {
					out.WorkingReview = section
				}
			}
		}
		if offset > 0 && (out.HeadSHA != c.Query("headSha") || out.State != state || out.Problem != "") {
			c.JSON(http.StatusConflict, gin.H{"error": "工作区变更已变化或无法核实，请重新加载"})
			return
		}
		limit -= len(out.Diff)
		truncated = truncated || out.Truncated
		sections = append(sections, out)
	}
	c.JSON(http.StatusOK, gin.H{"base": "working", "scope": scope, "runId": run.ID, "repositories": sections, "truncated": truncated})
}

func validWorkingState(state string) bool {
	if len(state) != 64 {
		return false
	}
	_, err := hex.DecodeString(state)
	return err == nil && state == strings.ToLower(state)
}

func validWorkingHead(head string) bool {
	if len(head) != 40 && len(head) != 64 {
		return false
	}
	_, err := hex.DecodeString(head)
	return err == nil && head == strings.ToLower(head)
}
