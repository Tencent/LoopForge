package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func (h *squadHandlers) assemble(c *gin.Context, issue domain.Issue, s *domain.Squad, m domain.SquadMembers, a domain.SquadAction, in issueLoopRequest) (string, error) {
	return deliveryPlanner(h.deps).Assemble(c.Request.Context(), issue, s, m, a.Revision, in, locale.Request(c.Request))
}
