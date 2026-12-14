package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Keep the same project visibility as GET /api/runs. The client still applies
// its current project filter and designated-approver rules on every switch.
func (h *runsHandlers) approvalBadge(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	runs, err := h.repo.ApprovalBadgeRuns(c.Request.Context())
	if err != nil {
		respond(c, err)
		return
	}
	user, identified := h.requestUser(c.Request, true)
	restricted := authRequired() && identified && !h.isPlatformAdmin(c.Request)
	var allowed map[string]bool
	if restricted {
		var ids []string
		seen := map[string]bool{}
		for _, run := range runs {
			if id := run.ExecutionContext.ProjectID; id != "" && !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		allowed, err = h.repo.ApprovalProjectAccess(c.Request.Context(), user.ID, ids)
		if err != nil {
			respond(c, err)
			return
		}
	}
	out := make([]gin.H, 0, len(runs))
	for _, run := range runs {
		ctx := run.ExecutionContext
		if restricted {
			if ctx.ProjectID == "" {
				if user.ID <= 0 || ctx.ResponsibleUserID != user.ID {
					continue
				}
			} else if !allowed[ctx.ProjectID] {
				continue
			}
		}
		row := gin.H{"id": run.ID, "status": run.Status, "pauseRequested": run.PauseRequested,
			"executionContext": gin.H{"projectId": ctx.ProjectID, "issueId": ctx.IssueID, "responsibleUserId": ctx.ResponsibleUserID}}
		if run.Repository.RepositoryID != "" {
			row["repository"] = gin.H{"repositoryId": run.Repository.RepositoryID}
		}
		if len(run.Nodes) > 0 {
			nodes := gin.H{}
			for id, node := range run.Nodes {
				nodes[id] = gin.H{"status": node.Status, "approvers": node.Approvers}
			}
			row["nodes"] = nodes
		}
		out = append(out, row)
	}
	c.JSON(http.StatusOK, out)
}
