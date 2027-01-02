package httpapi

import (
	"net/http"
	"testing"

	"agentflow/internal/domain"
)

func TestIssueUpdateAuditUsesValuesAfterSaveNormalization(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const id = "issue-audit-normalize"
	if err := f.s.PutIssue(domain.Issue{ID: id, ProjectID: "platform", Title: "旧标题", Status: "done", Kind: "requirement", Source: "local"}); err != nil {
		t.Fatal(err)
	}
	before, _ := f.s.Issue(id)
	if before.AutomationState != "ignored" {
		t.Fatalf("seeded automationState = %q, want ignored", before.AutomationState)
	}

	rec := cvBRequest(t, f, http.MethodPut, "/api/issues", map[string]any{
		"id": id, "projectId": "platform", "title": "新标题", "status": "done",
		"kind": "requirement", "source": "local", "automationState": "eligible",
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	stored, _ := f.s.Issue(id)
	if stored.AutomationState != "ignored" {
		t.Fatalf("saved automationState = %q, want ignored", stored.AutomationState)
	}
	if len(stored.Operations) == 0 {
		t.Fatal("no operation recorded")
	}
	last := stored.Operations[len(stored.Operations)-1]
	if last.Action != "update" {
		t.Fatalf("last operation action = %q, want update", last.Action)
	}
	titleChanged := false
	for _, change := range last.Changes {
		if change.Field == "定时 LOOP" {
			t.Errorf("audit recorded a 定时 LOOP change that was not saved: %+v", change)
		}
		if change.Field == "标题" && change.Before == "旧标题" && change.After == "新标题" {
			titleChanged = true
		}
	}
	if !titleChanged {
		t.Errorf("the real title change is missing from the audit: %+v", last.Changes)
	}
}
