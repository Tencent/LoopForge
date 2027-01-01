package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func runsListFixture(t *testing.T) cvBHTTPFixture {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	runs := []domain.Run{
		{ID: "run-a1", WorkflowID: "wf-a", Status: "succeeded", CreatedAt: base, UpdatedAt: base.Add(time.Hour),
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID}},
		{ID: "run-a2", WorkflowID: "wf-a", Status: "failed", CreatedAt: base.Add(2 * time.Hour), UpdatedAt: base.Add(3 * time.Hour),
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID}},
		{ID: "run-b1", WorkflowID: "wf-b", Status: "succeeded", CreatedAt: base.Add(4 * time.Hour), UpdatedAt: base.Add(5 * time.Hour),
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID}},
	}
	for _, run := range runs {
		run.Nodes = map[string]*domain.NodeRun{"work": {NodeID: "work", Status: run.Status}}
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func runsListIDs(t *testing.T, f cvBHTTPFixture, path string) []string {
	t.Helper()
	rec := cvBRequest(t, f, http.MethodGet, path, nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
	}
	var runs []domain.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatalf("GET %s response is not Run[]: %v: %s", path, err, rec.Body.String())
	}
	ids := make([]string, 0, len(runs))
	for _, run := range runs {
		ids = append(ids, run.ID)
	}
	return ids
}

func TestRunsListFiltersByWorkflowStatusAndTime(t *testing.T) {
	f := runsListFixture(t)
	cases := []struct {
		path string
		want string
	}{
		{"/api/runs?workflowId=wf-a", "run-a2,run-a1"},
		{"/api/runs?status=failed", "run-a2"},
		{"/api/runs?status=succeeded", "run-b1,run-a1"},
		{"/api/runs?status=succeeded,failed&workflowId=wf-a", "run-a2,run-a1"},
		{"/api/runs?workflowId=wf-b&status=failed", ""},
		{"/api/runs?from=2026-12-20T12:00:00Z", "run-b1,run-a2"},
		{"/api/runs?to=2026-12-20T12:00:00Z", "run-a2,run-a1"},
		{"/api/runs?from=2026-12-20T11:00:00Z&to=2026-12-20T13:00:00Z", "run-a2"},
	}
	for _, tc := range cases {
		got := strings.Join(runsListIDs(t, f, tc.path), ",")
		if got != tc.want {
			t.Fatalf("GET %s ids = %q want %q", tc.path, got, tc.want)
		}
	}
}

func TestRunsListPaginationKeepsArrayWithoutLimit(t *testing.T) {
	f := runsListFixture(t)
	rec := cvBRequest(t, f, http.MethodGet, "/api/runs?workflowId=wf-a", nil, true)
	if rec.Code != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(rec.Body.String()), "[") {
		t.Fatalf("GET without limit must stay an array: %d %s", rec.Code, rec.Body.String())
	}
	rec = cvBRequest(t, f, http.MethodGet, "/api/runs?workflowId=wf-a&limit=1&offset=1", nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("paged GET = %d: %s", rec.Code, rec.Body.String())
	}
	var page runListPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || page.Offset != 1 || page.Limit != 1 || page.HasMore || len(page.Items) != 1 || page.Items[0].ID != "run-a1" {
		t.Fatalf("page = %+v", page)
	}
	rec = cvBRequest(t, f, http.MethodGet, "/api/runs?limit=2&offset=0", nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("paged GET = %d: %s", rec.Code, rec.Body.String())
	}
	page = runListPage{}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 || !page.HasMore {
		t.Fatalf("page = %+v", page)
	}
	rec = cvBRequest(t, f, http.MethodGet, "/api/runs?limit=1&offset=99", nil, true)
	page = runListPage{}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 0 || page.HasMore {
		t.Fatalf("out-of-range page = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRunsListRejectsInvalidQuery(t *testing.T) {
	f := runsListFixture(t)
	for _, path := range []string{
		"/api/runs?from=bad",
		"/api/runs?to=bad",
		"/api/runs?limit=x",
		"/api/runs?limit=1&offset=-1",
	} {
		rec := cvBRequest(t, f, http.MethodGet, path, nil, true)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestRunsListEmptyArrayWithoutLimit(t *testing.T) {
	f := runsListFixture(t)
	for _, query := range []string{"workflowId=missing", "from=2099-01-01T00:00:00Z", "status=missing"} {
		rec := cvBRequest(t, f, http.MethodGet, "/api/runs?"+query, nil, true)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Fatalf("GET %s = %d %s", query, rec.Code, rec.Body.String())
		}
	}
}

func TestRunsListLoadsNodesOnlyForVisiblePage(t *testing.T) {
	f := runsListFixture(t)
	var runQueries, nodeQueries, nodeRows int64
	callback := f.s.DB.Callback().Query()
	const id = "test:count_run_list_page_queries"
	if err := callback.After("gorm:query").Register(id, func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "runs":
			runQueries++
		case "run_nodes":
			nodeQueries++
			nodeRows += tx.RowsAffected
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = callback.Remove(id) })

	for _, tc := range []struct {
		query       string
		status      int
		runs, nodes int64
	}{
		{"limit=invalid", http.StatusBadRequest, 0, 0},
		{"status=missing&limit=1", http.StatusOK, 1, 0},
		{"workflowId=wf-a&limit=1&offset=1", http.StatusOK, 1, 1},
	} {
		t.Run(tc.query, func(t *testing.T) {
			runQueries, nodeQueries, nodeRows = 0, 0, 0
			rec := cvBRequest(t, f, http.MethodGet, "/api/runs?"+tc.query, nil, true)
			if rec.Code != tc.status || runQueries != tc.runs || nodeQueries != tc.nodes || nodeRows != tc.nodes {
				t.Fatalf("HTTP %d, run queries %d, node queries %d, node rows %d: %s", rec.Code, runQueries, nodeQueries, nodeRows, rec.Body)
			}
		})
	}
}
