package repo

import (
	"agentflow/internal/application"
	"agentflow/internal/domain"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestWorkflowReferences(t *testing.T) {
	s := recoveryQueryStore(t)
	prefix := fmt.Sprintf("dep-%d-", time.Now().UnixNano())
	wf := prefix + "target"
	now := time.Now().UTC()
	for i, row := range []struct{ wf, repo, state string }{{wf, "a", "waiting"}, {wf, "a", "running"}, {wf, "a", "succeeded"}, {wf, "A", "running"}, {prefix + "Target", "a", "running"}} {
		run := domain.Run{ID: fmt.Sprintf("%s%d", prefix, i), WorkflowID: row.wf, Repository: domain.RepositoryContext{RepositoryID: row.repo}, Status: row.state, CreatedAt: now.Add(time.Duration(i) * time.Second)}
		if err := s.DB.Table("runs").Create(runRowValues(run)).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, state := range []string{"pending", "open", "closed", "open"} {
		id := fmt.Sprintf("%s%d", prefix, i)
		issue := issueRow{ID: id, WorkflowID: wf, ProjectID: "p", Number: i + 1, Status: state}
		if i == 3 {
			issue.WorkflowID = prefix + "Target"
		}
		if err := s.DB.Create(&issue).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, limit := range []int{0, 1} {
		ids, err := s.ActiveRepositoryRunIDs(wf, "a", limit)
		if err != nil || !slices.Equal(ids, []string{prefix + "1", prefix + "0"}[:2-limit]) {
			t.Fatalf("limit=%d ids=%v err=%v", limit, ids, err)
		}
	}
	refs, err := application.ReadWorkflowReferences(s, wf)
	if err != nil || refs.ActiveRuns != 3 || !slices.Equal(refs.OpenIssues, []string{prefix + "1", prefix + "0"}) {
		t.Fatalf("unexpected references %+v, err=%v", refs, err)
	}
}
