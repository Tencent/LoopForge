package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"agentflow/internal/application/rollout"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type flowRequest = rollout.Request

func (h *evolutionHandlers) flowService() rollout.Service {
	return rollout.Service{
		Store: h.repo, Engine: h.engine,
		Preflight: h.preflightReplaySample, Measure: h.measureBenchmark,
		Budget: h.projectBudgetStatus, Credentials: h.sopActorCredentialError,
		CleanInput: func(input string, owner, actor domain.User) string {
			return redactSecretValues(redactAgentToolResult(redactAgentToolResult(input, owner), actor))
		},
		Digest: benchmarkDigest, NewID: randomID, Automatic: evolutionAutoEnabled,
		StartGrace: evoReplayStartGrace, CheckTimeout: evoDefaultReplayTimeout,
		Stale: func(err error) bool { return errors.Is(err, repo.ErrEvoStale) },
	}
}

func (h *evolutionHandlers) sweepFlowRollouts(now time.Time) {
	if err := h.flowService().Sweep(context.Background(), now); err != nil {
		log.Printf("flow releases: %v", err)
	}
}

func (h *evolutionHandlers) flowDecision(c *gin.Context) {
	project, canSave, ok := h.maintenanceScope(c)
	if !ok {
		return
	}
	uid := h.currentUserID(c)
	if !canSave || uid <= 0 || !(domain.CanReviewProjectJoin(project, uid) || h.isPlatformAdmin(c.Request)) {
		c.JSON(403, gin.H{"error": "请由项目负责人或维护者确认这项操作"})
		return
	}
	if !h.requireProjectWriter(c, project.ID) {
		return
	}
	var req flowRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if !decode(c, &req) {
		return
	}
	saved, err := h.flowService().Decide(c.Request.Context(), project, uid, req, time.Now().UTC())
	var conflict *rollout.Conflict
	switch {
	case errors.Is(err, rollout.ErrInvalidRequest):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.As(err, &conflict):
		c.JSON(409, gin.H{"error": conflict.Error()})
	case errors.Is(err, repo.ErrEvoStale), errors.Is(err, repo.ErrEvoBusy):
		c.JSON(409, gin.H{"error": "流程策略已变化，请刷新"})
	case err != nil:
		respond(c, err)
	default:
		c.JSON(200, saved)
	}
}
