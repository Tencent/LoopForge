package httpapi

import (
	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

// Summaries can contain many attempts on the same machine. Keep the grant
// cache local to this response and recheck on every write.
func (d deps) markRunnerControls(c *gin.Context, runs []domain.Run) {
	type target struct {
		project, runner string
		owner           int64
	}
	seen := make(map[target]bool)
	actor := d.requestRunnerActor(c)
	for i := range runs {
		ec := runs[i].ExecutionContext
		if ec.ExecutionRunnerID == "" && ec.PrivateRunnerOwnerID == 0 {
			continue
		}
		key := target{ec.ProjectID, ec.ExecutionRunnerID, ec.PrivateRunnerOwnerID}
		denied, ok := seen[key]
		if !ok {
			denied = !d.runnerActorAllowed(runs[i], actor)
			seen[key] = denied
		}
		runs[i].RunnerControlDenied = denied
	}
}
