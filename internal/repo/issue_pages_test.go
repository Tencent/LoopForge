package repo

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestIndependentIssueNumberAndRelationProjection(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	project := "independent"
	if err = st.PutProject(domain.Project{ID: project, Name: "Independent"}); err != nil {
		t.Fatal(err)
	}
	root := domain.Issue{ID: "root", Number: 3, ProjectID: project, Title: "Root", Description: strings.Repeat("x", 64<<10)}
	if err = st.CreateIndependentIssue(t.Context(), root, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err = st.CreateIndependentIssue(t.Context(), root, nil, nil); err == nil {
		t.Fatal("colliding IDs cannot overwrite a requirement")
	}
	child := domain.Issue{ID: "child", ProjectID: project, Title: "Child", ParentID: "root", DependsOn: []string{"prior"}, AutoDispatch: true}
	if err = st.CreateIndependentIssue(t.Context(), child, nil, nil); err == nil {
		t.Fatal("linked issue bypassed relation validation")
	}
	if err = st.PutIssue(child); err != nil {
		t.Fatal(err)
	}
	links, err := st.IssueRelationGraph(t.Context(), project)
	if err != nil || len(links) != 2 {
		t.Fatalf("graph count %d err %v", len(links), err)
	}
	for _, v := range links {
		if v.Description != "" || v.Title != "" {
			t.Fatal("full requirement included in relation graph")
		}
		if v.ID == "child" && (v.ParentID != "root" || !slices.Equal(v.DependsOn, child.DependsOn) || !v.AutoDispatch) {
			t.Fatalf("incomplete graph fields: %+v", v)
		}
	}
	const n = 8
	done := make(chan error, n)
	for i := range n {
		go func() {
			issue := domain.Issue{ID: fmt.Sprintf("request-%d", i), ProjectID: project, Title: "Bulk"}
			done <- st.CreateIndependentIssue(t.Context(), issue, nil, nil)
		}()
	}
	for range n {
		if err = <-done; err != nil {
			t.Fatal(err)
		}
	}
	seen := map[int]bool{}
	for offset := 0; offset < n+2; offset += 3 {
		page, total, err := st.ProjectIssuePage(t.Context(), project, offset, 3)
		if err != nil || total != n+2 {
			t.Fatalf("offset %d total %d err %v", offset, total, err)
		}
		for _, v := range page {
			if seen[v.Number] || v.ProjectID != project || v.Number < 3 || v.Number >= n+5 {
				t.Fatalf("duplicate or unexpected number %d", v.Number)
			}
			seen[v.Number] = true
		}
	}
	if len(seen) != n+2 {
		t.Fatalf("missing numbers %v", seen)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err = st.CreateIndependentIssue(ctx, domain.Issue{ID: "cancelled", ProjectID: project}, nil, nil); err == nil {
		t.Fatal("cancelled write succeeded")
	}
	if _, ok := st.Issue("cancelled"); ok {
		t.Fatal("cancelled issue persisted")
	}
}

func TestSquadPollFollowsExecutionAndQuestionExpiry(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	ctx := t.Context()
	p := "sample"
	if err = st.PutProject(domain.Project{ID: p, Name: "Sample"}); err != nil {
		t.Fatal(err)
	}
	id := "sample-i"
	if err = st.PutIssue(domain.Issue{ID: id, ProjectID: p, Title: "Example"}); err != nil {
		t.Fatal(err)
	}
	s, err := st.IssueSquad(ctx, p, id)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	s.Tasks = []domain.SquadTask{{ID: "q", Status: "running", AttemptID: "pending", Question: true, UpdatedAt: now}, {ID: "job", Status: "running", RunID: "run", RunStatus: "running", AttemptID: "attempt", UpdatedAt: now}}
	if err = st.SaveIssueSquad(ctx, s); err != nil {
		t.Fatal(err)
	}
	check := func(expiry time.Time, want bool) {
		t.Helper()
		result, err := st.IssueSquadPoll(ctx, id, 8, expiry)
		if err != nil || result.Revision != 1 || result.ProjectID != p || !result.MemberWrite || result.Refresh != want {
			t.Fatalf("state %+v err %v want refresh %v", result, err, want)
		}
	}
	earlier := now.Add(-time.Hour)
	check(earlier, true) // missing reservation
	run := domain.Run{ID: "run", WorkflowID: "attempt", Status: "running", CreatedAt: now, ExecutionContext: domain.TelemetryContext{ProjectID: p}}
	if err = st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	check(earlier, false)
	check(now.Add(time.Hour), true)
	run.Status = "succeeded"
	if err = st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	check(earlier, true)
}

// Exercise the startup DDL against an existing, populated table. OpenTest
// uses full AutoMigrate, which alone would not cover this upgrade path.
func TestIssueNumberIndexUpgrade(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const index = "idx_issues_project_number"
	const project = "existing-project"
	issue := domain.Issue{ID: "legacy", Number: 41, ProjectID: project, Title: "Existing requirement"}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	m := st.DB.Migrator()
	if err := m.DropIndex(&issueRow{}, index); err != nil {
		t.Fatal(err)
	}
	if m.HasIndex(&issueRow{}, index) {
		t.Fatal("fixture still has the new index")
	}
	for pass := 1; pass <= 2; pass++ {
		if err := autoMigrateIncremental(st.DB); err != nil {
			t.Fatalf("startup %d: %v", pass, err)
		}
		if !m.HasIndex(&issueRow{}, index) {
			t.Fatalf("startup %d missing number index", pass)
		}
		if got, ok := st.Issue(issue.ID); !ok || got.Number != issue.Number || got.Title != issue.Title {
			t.Fatalf("startup %d corrupted existing issue", pass)
		}
	}
	var plan struct{ Detail string }
	if err := st.DB.Raw("EXPLAIN QUERY PLAN SELECT MAX(number) FROM issues WHERE project_id=?", project).Scan(&plan).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Detail, index) {
		t.Fatalf("number allocation did not use %s: %s", index, plan.Detail)
	}
	t.Log(plan.Detail)
	if n, err := nextIssueNumber(st.DB, project); err != nil || n != 42 {
		t.Fatalf("next number %d err %v", n, err)
	}
}
