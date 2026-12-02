package httpapi

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/cronexpr"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestScheduleCronPreviewUsesSchedulerTimeZone(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	uri := "/api/schedule-jobs/cron-preview?cron=" + url.QueryEscape("0 9 * * 1-5")
	result := requestJSON[struct {
		Timezone string      `json:"timezone"`
		Next     []time.Time `json:"next"`
	}](t, f.h, http.MethodGet, uri, nil, http.StatusOK)
	if result.Timezone != cronexpr.Location.String() || len(result.Next) != 3 {
		t.Fatalf("preview = %+v", result)
	}
	for i, at := range result.Next {
		local := at.In(cronexpr.Location)
		if local.Minute() != 0 || local.Hour() != 9 || local.Weekday() < time.Monday || local.Weekday() > time.Friday || i > 0 && !at.After(result.Next[i-1]) {
			t.Fatalf("invalid Cron execution %d = %s", i, local)
		}
	}
	requestJSON[map[string]string](t, f.h, http.MethodGet, "/api/schedule-jobs/cron-preview?cron=invalid", nil, http.StatusBadRequest)
}

// Saving a job only schedules it: the response carries the computed first run
// one period after it was switched on (issue #3), and the client cannot
// forge the anchor.
func TestScheduleJobResponsesCarryNextRunAt(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutWorkflow(domain.WorkflowDefinition{ID: "scheduled-wf", Name: "Scheduled", SandboxProfileID: "test-native"}); err != nil {
		t.Fatal(err)
	}
	h := New(st, engine.New(st, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
	forged := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	created := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs", map[string]any{
		"projectId": "platform", "workflowId": "scheduled-wf", "intervalSec": 3600, "enabled": true,
		"enabledAt": forged, "nextRunAt": forged,
	}, http.StatusOK)
	if created.EnabledAt.IsZero() || created.EnabledAt.Equal(forged) || !created.LastRunAt.IsZero() {
		t.Fatalf("enabledAt must be server-managed: %+v", created)
	}
	if created.NextRunAt == nil || !created.NextRunAt.Equal(created.EnabledAt.Add(time.Hour)) {
		t.Fatalf("nextRunAt = %v, enabledAt = %s", created.NextRunAt, created.EnabledAt)
	}
	listed := requestJSON[[]domain.ScheduleJob](t, h, http.MethodGet, "/api/schedule-jobs", nil, http.StatusOK)
	if len(listed) != 1 || listed[0].NextRunAt == nil || !listed[0].NextRunAt.Equal(*created.NextRunAt) {
		t.Fatalf("listed jobs = %+v", listed)
	}
	stored, _ := st.ScheduleJob(created.ID)
	if stored.NextRunAt != nil {
		t.Fatal("nextRunAt is computed on read, never stored")
	}

	off := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs/"+created.ID+"/enabled", map[string]any{"enabled": false}, http.StatusOK)
	if off.Enabled || off.NextRunAt != nil {
		t.Fatalf("a stopped job has no next run: %+v", off)
	}
	on := requestJSON[domain.ScheduleJob](t, h, http.MethodPost, "/api/schedule-jobs/"+created.ID+"/enabled", map[string]any{"enabled": true}, http.StatusOK)
	if !on.EnabledAt.After(created.EnabledAt) && !on.EnabledAt.Equal(created.EnabledAt) || on.NextRunAt == nil || !on.NextRunAt.Equal(on.EnabledAt.Add(time.Hour)) {
		t.Fatalf("re-enabled job: %+v", on)
	}
}
