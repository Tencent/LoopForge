package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// The fixture deliberately disagrees in creation and update order, including
// ties across the 30-row boundary. PutRun owns its update timestamp, so set
// known timestamps in the disposable test DB after inserting each fixture.
func runsSortFixture(t *testing.T) (cvBHTTPFixture, []string, []string) {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	const count = 41
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	var created, updated []string
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("order-%02d", i)
		status := "succeeded"
		if i%2 == 0 {
			status = "failed"
		}
		run := domain.Run{ID: id, WorkflowID: "ordered", Status: status,
			CreatedAt:        base.Add(time.Duration(i/2) * time.Minute),
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID},
			Nodes:            map[string]*domain.NodeRun{"work": {NodeID: "work", Status: status}},
		}
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
		if err := f.s.DB.Table("runs").Where("id = ?", id).UpdateColumn("updated_at", base.Add(time.Duration(100-i/4)*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
		created = append([]string{id}, created...)
	}
	for start := 0; start < count; start += 4 {
		for i := min(start+3, count-1); i >= start; i-- {
			updated = append(updated, fmt.Sprintf("order-%02d", i))
		}
	}
	for _, run := range []domain.Run{
		{ID: "wrong-workflow", WorkflowID: "other", Status: "succeeded", CreatedAt: base, ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID}},
		{ID: "wrong-status", WorkflowID: "ordered", Status: "cancelled", CreatedAt: base, ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID}},
		{ID: "other-project", WorkflowID: "ordered", Status: "failed", CreatedAt: base, ExecutionContext: domain.TelemetryContext{ProjectID: "foreign", ResponsibleUserID: f.user.ID}},
	} {
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return f, created, updated
}

func TestRunsListSortUpdatedAt(t *testing.T) {
	f, created, updated := runsSortFixture(t)
	const query = "/api/runs?projectId=platform&workflowId=ordered&status=failed,succeeded"
	t.Run("legacy array preserves creation ordering", func(t *testing.T) {
		if got := runsListIDs(t, f, query); !slices.Equal(got, created) {
			t.Fatalf("creation order = %v, want %v", got, created)
		}
	})
	t.Run("updated array order", func(t *testing.T) {
		if got := runsListIDs(t, f, query+"&sort=updatedAt"); !slices.Equal(got, updated) {
			t.Fatalf("update order = %v, want %v", got, updated)
		}
	})
	t.Run("explicit updated pages before hydration", func(t *testing.T) {
		var nodes int64
		const callbackID = "test:run_sort_hydrated_node_count"
		cb := f.s.DB.Callback().Query()
		if err := cb.After("gorm:query").Register(callbackID, func(tx *gorm.DB) {
			if tx.Statement.Table == "run_nodes" {
				nodes += tx.RowsAffected
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cb.Remove(callbackID) })
		var got []string
		for _, offset := range []int{0, 30} {
			nodes = 0
			rec := cvBRequest(t, f, http.MethodGet, fmt.Sprintf("%s&sort=updatedAt&limit=30&offset=%d", query, offset), nil, true)
			var page runListPage
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
				t.Fatalf("unexpected page: %d %s", rec.Code, rec.Body.String())
			}
			wantCount := min(30, len(updated)-offset)
			var metadata struct{ Sort string }
			if err := json.Unmarshal(rec.Body.Bytes(), &metadata); err != nil || metadata.Sort != "updatedAt" {
				t.Errorf("missing explicit sort metadata: %q, err=%v", metadata.Sort, err)
			}
			if page.Total != len(updated) || page.Offset != offset || page.Limit != 30 || page.HasMore != (offset+wantCount < len(updated)) || len(page.Items) != wantCount || nodes != int64(wantCount) {
				t.Fatalf("page metadata total=%d offset=%d limit=%d count=%d hasMore=%t hydrated nodes=%d", page.Total, page.Offset, page.Limit, len(page.Items), page.HasMore, nodes)
			}
			for _, run := range page.Items {
				got = append(got, run.ID)
			}
		}
		if !slices.Equal(got, updated) {
			t.Fatalf("paged order = %v, want %v", got, updated)
		}
	})
	t.Run("explicit created page", func(t *testing.T) {
		rec := cvBRequest(t, f, http.MethodGet, query+"&sort=createdAt&limit=2", nil, true)
		var p runListPage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil || len(p.Items) != 2 || p.Items[0].ID != created[0] || p.Items[1].ID != created[1] {
			t.Fatalf("created page = %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("sparse IDs before updated page", func(t *testing.T) {
		ids := strings.Join([]string{updated[0], updated[30], updated[40], updated[0], "missing", "other-project", "wrong-status"}, ",")
		rec := cvBRequest(t, f, http.MethodGet, query+"&sort=updatedAt&limit=1&offset=0&ids="+ids, nil, true)
		var p runListPage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.Total != 3 || len(p.Items) != 1 || p.Items[0].ID != updated[0] || !p.HasMore {
			t.Fatalf("sparse page = %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("unknown sort rejects", func(t *testing.T) {
		rec := cvBRequest(t, f, http.MethodGet, query+"&sort=invalid&limit=1", nil, true)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid sort = %d", rec.Code)
		}
	})
}

func TestAssistantRunListGatewayExplicitUpdatedAtSort(t *testing.T) {
	f, _, updated := runsSortFixture(t)
	gw := &agentToolGateway{deps: &deps{repo: f.s, engine: f.e, api: f.h}}
	session := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "platform", User: f.user, UserID: f.user.ID}
	tool := agentToolDescriptor{Kind: "agentflow", UpstreamName: "runs_list"}
	text, err := gw.dispatch(t.Context(), session, tool, map[string]any{"query": map[string]any{"workflowId": "ordered", "status": "failed,succeeded", "limit": 1, "sort": "updatedAt"}})
	var p struct {
		Total, Shown, NextOffset int
		Runs                     []assistantRunBrief
	}
	if err != nil || json.Unmarshal([]byte(text), &p) != nil || p.Total != 41 || p.Shown != 1 || p.NextOffset != 1 || len(p.Runs) != 1 || p.Runs[0].ID != updated[0] {
		t.Fatalf("explicit sort page = %s; err=%v", text, err)
	}
}
