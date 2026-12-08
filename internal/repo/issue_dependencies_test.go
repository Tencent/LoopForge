package repo

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// An edit that read the project before a concurrent save must not leave two
// requirements waiting on each other: the check runs again under the save lock.
func TestPutIssueCheckedRejectsAStaleDependencyGraph(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "dep-lock", Name: "Deps", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	a := domain.Issue{ID: "dep-lock-a", ProjectID: "dep-lock", Title: "A", Status: "todo"}
	b := domain.Issue{ID: "dep-lock-b", ProjectID: "dep-lock", Title: "B", Status: "todo"}
	for _, issue := range []domain.Issue{a, b} {
		if err := st.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	// A passes its own check against the snapshot both editors read.
	stale := st.ProjectIssues("dep-lock")
	if err := domain.ValidateIssueRelations(a, stale, locale.Chinese); err != nil {
		t.Fatalf("the stale snapshot already rejects A: %v", err)
	}
	// B saves B → A while A still holds the stale snapshot.
	b.DependsOn = []string{a.ID}
	if err := st.PutIssue(b); err != nil {
		t.Fatal(err)
	}
	a.DependsOn = []string{b.ID}
	err = st.PutIssueChecked(a, locale.Chinese, domain.ValidateIssueRelations)
	var relation *domain.IssueRelationError
	if !errors.As(err, &relation) {
		t.Fatalf("A saved over B's newer link: %v", err)
	}
	stored, _ := st.Issue(a.ID)
	if len(stored.DependsOn) != 0 {
		t.Fatalf("the rejected save was stored: %+v", stored.DependsOn)
	}
	// An edit that clears the link saves normally.
	a.DependsOn = nil
	if err := st.PutIssueChecked(a, locale.Chinese, domain.ValidateIssueRelations); err != nil {
		t.Fatalf("clearing the dependency = %v", err)
	}
}
