package httpapi

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

const runListMaxLimit = 200

type runListQuery struct {
	filter       domain.AnalyticsFilter
	status       string
	sortByUpdate bool
	limit        int // zero retains the legacy array response
	offset       int
}

type runListPage struct {
	Items   []domain.Run `json:"items"`
	Total   int          `json:"total"`
	Offset  int          `json:"offset"`
	Limit   int          `json:"limit"`
	HasMore bool         `json:"hasMore"`
}

func parseRunListQuery(c *gin.Context) (runListQuery, error) {
	q := runListQuery{
		filter: domain.AnalyticsFilter{
			ProjectID:  c.Query("projectId"),
			WorkflowID: strings.TrimSpace(c.Query("workflowId")),
		},
		status: strings.TrimSpace(c.Query("status")),
	}
	switch q.status {
	case "", "queued", "running", "waiting", "succeeded", "failed", "cancelled":
	default:
		return q, fmt.Errorf("invalid run status")
	}
	switch strings.TrimSpace(c.Query("sort")) {
	case "", "createdAt":
	case "updatedAt":
		q.sortByUpdate = true
	default:
		return q, fmt.Errorf("sort must be createdAt or updatedAt")
	}
	for _, bound := range []struct {
		name   string
		target *time.Time
	}{{"from", &q.filter.From}, {"to", &q.filter.To}} {
		if raw := strings.TrimSpace(c.Query(bound.name)); raw != "" {
			at, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return q, fmt.Errorf("invalid %s timestamp (expected RFC3339)", bound.name)
			}
			*bound.target = at.UTC()
		}
	}
	if !q.filter.From.IsZero() && !q.filter.To.IsZero() && q.filter.From.After(q.filter.To) {
		return q, fmt.Errorf("from must be at or before to")
	}
	query := c.Request.URL.Query()
	if query.Has("limit") {
		n, err := strconv.Atoi(strings.TrimSpace(query.Get("limit")))
		if err != nil || n < 1 {
			return q, fmt.Errorf("limit must be a positive integer")
		}
		q.limit = min(n, runListMaxLimit)
	}
	if query.Has("offset") {
		if q.limit == 0 {
			return q, fmt.Errorf("offset requires limit")
		}
		n, err := strconv.Atoi(strings.TrimSpace(query.Get("offset")))
		if err != nil || n < 0 {
			return q, fmt.Errorf("offset must be a non-negative integer")
		}
		q.offset = n
	}
	return q, nil
}

// Preserve the repository's createdAt/ID ordering unless updatedAt is
// requested. Only authorized visible runs are passed to this method.
func (q runListQuery) order(runs []domain.Run) {
	if !q.sortByUpdate {
		return
	}
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].UpdatedAt.Equal(runs[j].UpdatedAt) {
			return runs[i].ID > runs[j].ID
		}
		return runs[i].UpdatedAt.After(runs[j].UpdatedAt)
	})
}

func (q runListQuery) page(runs []domain.Run) runListPage {
	total := len(runs)
	offset := min(q.offset, total)
	end := offset + min(q.limit, total-offset)
	items := runs[offset:end]
	if items == nil {
		items = []domain.Run{}
	}
	return runListPage{Items: items, Total: total, Offset: offset, Limit: q.limit, HasMore: end < total}
}
