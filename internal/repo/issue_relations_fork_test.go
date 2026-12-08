package repo

import (
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// TestPutIssueWithRelationsKeepsLinksWrittenAfterTheEditRead pins the fork
// the HTTP save path has to rule out: the editor sends the issue as it read
// it, and a relation written after that read must not be dropped — and must
// not let a now-invalid graph (here: a requirement waiting on itself) be
// stored by the next save.
func TestPutIssueWithRelationsKeepsLinksWrittenAfterTheEditRead(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "fork-proj", Name: "Fork", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	a := domain.Issue{ID: "fork-a", ProjectID: "fork-proj", Title: "A", Status: "backlog"}
	b := domain.Issue{ID: "fork-b", ProjectID: "fork-proj", Title: "B", Status: "backlog"}
	for _, issue := range []domain.Issue{a, b} {
		if err := st.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	// Editor 1 loads B (no prerequisites) and only renames it later.
	loaded := b
	// Editor 2 links B to A first.
	b.DependsOn = []string{a.ID}
	if err := st.PutIssue(b); err != nil {
		t.Fatal(err)
	}
	loaded.Title = "B renamed"
	err = st.PutIssueWithRelations(loaded, nil, func(v *domain.Issue, projectIssues []domain.Issue) error {
		return domain.ValidateIssueRelations(*v, projectIssues, locale.Chinese)
	})
	if err != nil {
		t.Fatalf("rename over a newer link: %v", err)
	}
	stored, _ := st.Issue(b.ID)
	if len(stored.DependsOn) != 1 || stored.DependsOn[0] != a.ID {
		t.Fatalf("the rename dropped the newer link: %+v", stored.DependsOn)
	}
}
