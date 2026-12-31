package schedule

import (
	"slices"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

func TestEligibleIssuesFiltersUndispatchable(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutTask(domain.Task{ID: "t", IssueID: "has-task", RunID: "r", Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	svc := New(st, tracker.NewService(), nil)
	matched := []domain.Issue{
		{ID: "ok", Status: "todo"},
		{ID: "has-task", Status: "todo"},
		{ID: "legacy-task", Status: "todo", LatestTaskID: "old-task"},
		{ID: "merged", Status: "todo", DeliveryState: "merged"},
		{ID: "gf-closed", Status: "todo", Source: "gongfeng", ExternalRef: &domain.ExternalRef{ExternalState: "closed"}},
		{ID: "done", Status: "done"},
		{ID: "closed", Status: "closed"},
		{ID: "cancelled", Status: "cancelled"},
		{ID: "ignored", Status: "todo", AutomationState: "ignored"},
		{ID: "own-wf", Status: "todo", WorkflowID: "issue-wf"},
	}
	got := func(job domain.ScheduleJob) []string {
		var ids []string
		eligible, err := svc.eligibleIssues(job, matched)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range eligible {
			ids = append(ids, issue.ID)
		}
		return ids
	}
	if ids := got(domain.ScheduleJob{WorkflowID: "wf"}); !slices.Equal(ids, []string{"ok", "own-wf"}) {
		t.Fatalf("eligible = %v", ids)
	}
	if ids := got(domain.ScheduleJob{UseIssueWorkflow: true}); !slices.Equal(ids, []string{"own-wf"}) {
		t.Fatalf("issue-workflow eligible = %v", ids)
	}
}
