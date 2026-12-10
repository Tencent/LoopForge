package repo

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestPutIssueWithRelationsChecksTheGraphTheSaveBeforeItWrote(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	a := domain.Issue{ID: "rel-a", ProjectID: "platform", Title: "A", Status: "backlog"}
	b := domain.Issue{ID: "rel-b", ProjectID: "platform", Title: "B", Status: "backlog"}
	for _, issue := range []domain.Issue{a, b} {
		if err := st.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	validate := func(v *domain.Issue, projectIssues []domain.Issue) error {
		return domain.ValidateIssueRelations(*v, projectIssues, locale.Chinese)
	}

	entered, release := make(chan struct{}, 2), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		a.DependsOn = []string{b.ID}
		first <- st.PutIssueWithRelations(a, nil, nil, func(v *domain.Issue, projectIssues []domain.Issue) error {
			entered <- struct{}{}
			<-release
			return validate(v, projectIssues)
		}, nil)
	}()
	<-entered
	second := make(chan error, 1)
	go func() {
		b.DependsOn = []string{a.ID}
		second <- st.PutIssueWithRelations(b, nil, nil, func(v *domain.Issue, projectIssues []domain.Issue) error {
			entered <- struct{}{}
			return validate(v, projectIssues)
		}, nil)
	}()
	select {
	case <-entered:
		t.Fatal("the second save read the graph before the first one wrote")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := <-second; err == nil || !strings.Contains(err.Error(), "循环等待") {
		t.Fatalf("second save = %v, want the cycle the first save completes", err)
	}
	if stored, _ := st.Issue(b.ID); len(stored.DependsOn) != 0 {
		t.Fatalf("the rejected save was written: %+v", stored.DependsOn)
	}
}
