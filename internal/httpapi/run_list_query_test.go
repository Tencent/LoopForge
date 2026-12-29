package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunsListFilterAndPage(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutUser(domain.User{LoginName: "run-filter-owner"}); err != nil {
		t.Fatal(err)
	}
	user, ok := f.s.UserByLoginName("run-filter-owner")
	if !ok {
		t.Fatal("missing test user")
	}
	f.user = user
	const project = "run-filter-visible"
	if err := f.s.PutProject(domain.Project{ID: project, Name: project, OwnerID: user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutProject(domain.Project{ID: "run-filter-hidden", Name: "hidden", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	put := func(id, workflow, status, projectID string, date time.Time) {
		t.Helper()
		if err := f.s.PutRun(domain.Run{
			ID: id, WorkflowID: workflow, Status: status,
			ExecutionContext: domain.TelemetryContext{ProjectID: projectID},
			CreatedAt:        date, UpdatedAt: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	put("match-a", "wf-filter", "succeeded", project, from)
	put("match-b", "wf-filter", "succeeded", project, to)
	put("match-c", "wf-filter", "succeeded", project, to)
	put("early", "wf-filter", "succeeded", project, from.Add(-time.Hour))
	put("late", "wf-filter", "succeeded", project, to.Add(time.Hour))
	put("wrong-status", "wf-filter", "failed", project, to)
	put("hidden-match", "wf-filter", "succeeded", "run-filter-hidden", to)
	for i := 0; i < 35; i++ {
		put(fmt.Sprintf("distractor-%02d", i), "wf-unrelated", "succeeded", project, to.Add(time.Duration(i+1)*time.Hour))
	}

	q := url.Values{"workflowId": {"wf-filter"}, "status": {"succeeded"}, "from": {from.Format(time.RFC3339)}, "to": {to.Format(time.RFC3339)}}
	ids := func(runs []domain.Run) []string {
		t.Helper()
		out := make([]string, 0, len(runs))
		for _, run := range runs {
			out = append(out, run.ID)
		}
		return out
	}
	t.Run("legacy array with filters", func(t *testing.T) {
		rec := cvBRequest(t, f, http.MethodGet, "/api/runs?"+q.Encode(), nil, true)
		var got []domain.Run
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("GET filtered runs: %d %s", rec.Code, rec.Body.String())
		}
		if want := []string{"match-c", "match-b", "match-a"}; !reflect.DeepEqual(ids(got), want) {
			t.Fatalf("filtered IDs: got %v, want %v", ids(got), want)
		}
	})
	t.Run("visible totals and pages", func(t *testing.T) {
		for _, tc := range []struct {
			offset, expectedOffset int
			ids                    []string
			more                   bool
		}{{0, 0, []string{"match-c", "match-b"}, true}, {2, 2, []string{"match-a"}, false}, {99, 3, []string{}, false}} {
			rec := cvBRequest(t, f, http.MethodGet, "/api/runs?"+q.Encode()+fmt.Sprintf("&limit=2&offset=%d", tc.offset), nil, true)
			var page struct {
				Items   []domain.Run `json:"items"`
				Total   int          `json:"total"`
				Offset  int          `json:"offset"`
				Limit   int          `json:"limit"`
				HasMore bool         `json:"hasMore"`
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
				t.Fatalf("page offset=%d: expected page object, HTTP %d, body prefix: %.220s", tc.offset, rec.Code, rec.Body.String())
			}
			if page.Total != 3 || page.Offset != tc.expectedOffset || page.Limit != 2 || page.HasMore != tc.more || !reflect.DeepEqual(ids(page.Items), tc.ids) {
				t.Fatalf("page offset=%d: total=%d offset=%d limit=%d more=%v ids=%v", tc.offset, page.Total, page.Offset, page.Limit, page.HasMore, ids(page.Items))
			}
		}
	})
	t.Run("invalid parameters", func(t *testing.T) {
		for _, query := range []string{"from=not-a-timestamp", "to=bad", "from=2026-01-02T00%3A00%3A00Z&to=2026-01-01T00%3A00%3A00Z", "status=bogus", "limit=no", "limit=0", "limit=2&offset=-1", "offset=1"} {
			if got := cvBRequest(t, f, http.MethodGet, "/api/runs?"+query, nil, true); got.Code != 400 {
				t.Errorf("query %s: status %d, want 400", query, got.Code)
			}
		}
	})
	t.Run("assistant filters before truncation and exposes continuation", func(t *testing.T) {
		h := &assistantHandlers{deps: &deps{repo: f.s}, api: f.h}
		text, err := h.callAssistantPlatform(context.Background(), user, project, assistantMCPCall{Server: "agentflow", Tool: "runs_list", Arguments: map[string]any{"query": map[string]any{
			"workflowId": "wf-filter", "status": "succeeded", "from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339), "limit": "2", "offset": "0",
		}}})
		if err != nil {
			t.Fatal(err)
		}
		var page struct {
			Runs    []assistantRunBrief `json:"runs"`
			Total   int                 `json:"total"`
			Shown   int                 `json:"shown"`
			Offset  int                 `json:"offset"`
			Limit   int                 `json:"limit"`
			HasMore bool                `json:"hasMore"`
		}
		if err := json.Unmarshal([]byte(text), &page); err != nil {
			t.Fatalf("decode assistant listing: %v", err)
		}
		if page.Total != 3 || page.Shown != 2 || page.Offset != 0 || page.Limit != 2 || !page.HasMore || len(page.Runs) != 2 || page.Runs[0].ID != "match-c" || page.Runs[1].ID != "match-b" {
			t.Fatalf("assistant total=%d shown=%d offset=%d limit=%d more=%v IDs=%v", page.Total, page.Shown, page.Offset, page.Limit, page.HasMore, page.Runs)
		}
		text, err = h.callAssistantPlatform(context.Background(), user, project, assistantMCPCall{Tool: "runs_list"})
		if err != nil {
			t.Fatal(err)
		}
		var first struct {
			Total      int                 `json:"total"`
			Shown      int                 `json:"shown"`
			Offset     int                 `json:"offset"`
			NextOffset int                 `json:"nextOffset"`
			HasMore    bool                `json:"hasMore"`
			Runs       []assistantRunBrief `json:"runs"`
		}
		if err := json.Unmarshal([]byte(text), &first); err != nil {
			t.Fatal(err)
		}
		if first.Total != 41 || first.Shown != 30 || first.NextOffset != 30 || !first.HasMore || len(first.Runs) != 30 {
			t.Fatalf("default assistant page total=%d shown=%d nextOffset=%d more=%v", first.Total, first.Shown, first.NextOffset, first.HasMore)
		}
		text, err = h.callAssistantPlatform(context.Background(), user, project, assistantMCPCall{Tool: "runs_list", Arguments: map[string]any{"query": map[string]any{"offset": strconv.Itoa(first.NextOffset)}}})
		if err != nil {
			t.Fatal(err)
		}
		var last struct {
			Total   int                 `json:"total"`
			Shown   int                 `json:"shown"`
			Offset  int                 `json:"offset"`
			HasMore bool                `json:"hasMore"`
			Runs    []assistantRunBrief `json:"runs"`
		}
		if err := json.Unmarshal([]byte(text), &last); err != nil {
			t.Fatal(err)
		}
		if last.Total != 41 || last.Shown != 11 || last.Offset != 30 || last.HasMore || len(last.Runs) != 11 {
			t.Fatalf("last assistant page total=%d shown=%d offset=%d more=%v", last.Total, last.Shown, last.Offset, last.HasMore)
		}
		seen := map[string]bool{}
		for _, run := range append(first.Runs, last.Runs...) {
			if seen[run.ID] {
				t.Fatalf("duplicate ID across pages: %s", run.ID)
			}
			seen[run.ID] = true
		}
		if len(seen) != 41 || !seen["match-a"] || seen["hidden-match"] {
			t.Fatalf("unexpected enumerated IDs %v", seen)
		}
	})
}

func TestAssistantRunsPageBudgetPreservesContinuation(t *testing.T) {
	h := &assistantHandlers{}
	page := runListPage{
		Total:   70,
		Offset:  40,
		Limit:   30,
		HasMore: false,
	}
	for i := 0; i < page.Limit; i++ {
		run := diagnosisTestRun()
		run.ID = fmt.Sprintf("run-page-%02d", i)
		// Enough failed nodes to push the compact assistant page over its byte budget.
		for j := 0; j < 20; j++ {
			id := fmt.Sprintf("node-%d", j)
			run.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "failed", Error: strings.Repeat("X", 500)}
			run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, domain.WorkflowNode{ID: id, Name: id})
		}
		page.Items = append(page.Items, run)
	}
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	untrimmed := h.assistantRunResult("runs_list", raw)
	if len(untrimmed) <= assistantToolResultBudget {
		t.Fatalf("fixture should exceed budget: %d", len(untrimmed))
	}
	got := fitAssistantToolResult("runs_list", string(untrimmed))
	var wrapped struct {
		Notice string `json:"notice"`
		Result struct {
			Runs       []assistantRunBrief `json:"runs"`
			Total      int                 `json:"total"`
			Shown      int                 `json:"shown"`
			Offset     int                 `json:"offset"`
			NextOffset int                 `json:"nextOffset"`
			HasMore    bool                `json:"hasMore"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got), &wrapped); err != nil {
		t.Fatal(err)
	}
	actual := len(wrapped.Result.Runs)
	if wrapped.Notice == "" || actual == 0 || actual >= page.Limit || wrapped.Result.Total != page.Total ||
		wrapped.Result.Shown != actual || wrapped.Result.Offset != page.Offset ||
		wrapped.Result.NextOffset != page.Offset+actual || !wrapped.Result.HasMore {
		t.Fatalf("trimmed continuation inconsistent: total=%d shown=%d actual=%d offset=%d next=%d", wrapped.Result.Total, wrapped.Result.Shown, actual, wrapped.Result.Offset, wrapped.Result.NextOffset)
	}
}

func TestAssistantRunsPageBudgetRetryWhenNoItemFits(t *testing.T) {
	h := &assistantHandlers{}
	run := diagnosisTestRun()
	for j := 0; j < 300; j++ {
		id := fmt.Sprintf("long-node-%d", j)
		run.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "failed", Error: strings.Repeat("X", 500)}
		run.WorkflowSnapshot.Nodes = append(run.WorkflowSnapshot.Nodes, domain.WorkflowNode{ID: id, Name: id})
	}
	page := runListPage{Items: []domain.Run{run}, Total: 2, Offset: 0, Limit: 1, HasMore: true}
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	got := fitAssistantToolResult("runs_list", string(h.assistantRunResult("runs_list", raw)))
	var wrapped struct {
		Notice string `json:"notice"`
		Result struct {
			Runs        []assistantRunBrief `json:"runs"`
			Shown       int                 `json:"shown"`
			Offset      int                 `json:"offset"`
			NextOffset  *int                `json:"nextOffset"`
			RetryOffset *int                `json:"retryOffset"`
			HasMore     bool                `json:"hasMore"`
			Note        string              `json:"note"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got), &wrapped); err != nil {
		t.Fatal(err)
	}
	p := wrapped.Result
	if wrapped.Notice == "" || len(p.Runs) != 0 || p.Shown != 0 || p.Offset != 0 || p.NextOffset != nil || p.RetryOffset == nil || *p.RetryOffset != 0 || !p.HasMore || !strings.Contains(p.Note, "fields=id,status") {
		t.Fatalf("oversized first run must not advance: %+v", p)
	}
	// Following the retry instruction allows the model to enumerate this
	// item without dropping the original pagination boundary.
	narrow := projectAssistantResult(string(h.assistantRunResult("runs_list", raw)), []string{"id", "status"})
	narrow = fitAssistantToolResult("runs_list", narrow)
	var retry struct {
		Runs       []assistantRunBrief `json:"runs"`
		NextOffset int                 `json:"nextOffset"`
		HasMore    bool                `json:"hasMore"`
	}
	if err := json.Unmarshal([]byte(narrow), &retry); err != nil {
		t.Fatal(err)
	}
	if len(retry.Runs) != 1 || retry.NextOffset != 1 || !retry.HasMore {
		t.Fatalf("narrow projection did not preserve forward continuation: %+v", retry)
	}
}
