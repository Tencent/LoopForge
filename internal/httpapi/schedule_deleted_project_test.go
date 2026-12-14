package httpapi

import (
	"net/http"
	"testing"

	"agentflow/internal/domain"
)

// A deleted project's jobs were turned off before deletion; turning one back
// on must wait until the project is restored. Editing or disabling stays open.
func TestScheduleOfDeletedProjectCannotBeEnabled(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "cvb-gone", Key: "GONE", Name: "Gone", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutWorkflow(domain.WorkflowDefinition{ID: "cvb-gone-wf", Name: "Gone LOOP", ProjectID: "cvb-gone", SandboxProfileID: "test-native", Version: 1}); err != nil {
		t.Fatal(err)
	}
	job := map[string]any{"id": "cvb-gone-job", "name": "Trigger", "projectId": "cvb-gone", "workflowId": "cvb-gone-wf", "intervalSec": 60}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs", job, true); rec.Code != http.StatusOK {
		t.Fatalf("create = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodDelete, "/api/projects/cvb-gone", nil, true); rec.Code != http.StatusOK {
		t.Fatalf("delete project = %d: %s", rec.Code, rec.Body.String())
	}

	if rec := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs/cvb-gone-job/enabled", map[string]any{"enabled": true}, true); rec.Code != http.StatusConflict {
		t.Fatalf("enable on deleted project = %d: %s", rec.Code, rec.Body.String())
	}
	enabled := map[string]any{"id": "cvb-gone-job", "name": "Trigger", "projectId": "cvb-gone", "workflowId": "cvb-gone-wf", "intervalSec": 60, "enabled": true}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/schedule-jobs", enabled, true); rec.Code != http.StatusConflict {
		t.Fatalf("save enabled on deleted project = %d: %s", rec.Code, rec.Body.String())
	}
	if stored, _ := f.s.ScheduleJob("cvb-gone-job"); stored.Enabled {
		t.Fatal("deleted project's job was enabled")
	}
	renamed := map[string]any{"id": "cvb-gone-job", "name": "Renamed", "projectId": "cvb-gone", "workflowId": "cvb-gone-wf", "intervalSec": 60}
	if rec := cvBRequest(t, f, http.MethodPut, "/api/schedule-jobs", renamed, true); rec.Code != http.StatusOK {
		t.Fatalf("edit disabled job = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs/cvb-gone-job/enabled", map[string]any{"enabled": false}, true); rec.Code != http.StatusOK {
		t.Fatalf("disable = %d: %s", rec.Code, rec.Body.String())
	}

	if rec := cvBRequest(t, f, http.MethodPost, "/api/projects/cvb-gone/restore", nil, true); rec.Code != http.StatusOK {
		t.Fatalf("restore = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodPost, "/api/schedule-jobs/cvb-gone-job/enabled", map[string]any{"enabled": true}, true); rec.Code != http.StatusOK {
		t.Fatalf("enable after restore = %d: %s", rec.Code, rec.Body.String())
	}
}
