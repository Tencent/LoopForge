package httpapi

import (
	"net/http"
	"strings"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

// bindIssueRunner applies the requested execution machine. An omitted field
// keeps the stored one, and keeping it unchanged in the same project never
// blocks a save; dispatch checks it again.
func (h issuesHandlers) bindIssueRunner(c *gin.Context, issue *domain.Issue, requested *string, existing domain.Issue, found bool) bool {
	stored := ""
	if found && existing.ProjectID == issue.ProjectID {
		stored = existing.ExecutionRunnerID
	}
	issue.ExecutionRunnerID = stored
	if requested != nil {
		issue.ExecutionRunnerID = strings.TrimSpace(*requested)
	}
	if issue.ExecutionRunnerID == "" || issue.ExecutionRunnerID == stored {
		return true
	}
	user, signedIn := h.requestUser(c.Request, true)
	runner, ok := h.repo.Runner(issue.ExecutionRunnerID)
	if !signedIn || !ok || !h.repo.CanUseRunner(runner, issue.ProjectID, user.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "只能指定已共享给当前项目的执行机器" + unsharedRunnerName(runner, ok, user, signedIn)})
		return false
	}
	return true
}
