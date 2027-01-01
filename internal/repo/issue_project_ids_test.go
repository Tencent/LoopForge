package repo

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestIssueProjectIDsBatchAndSkipUnneededRows(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	var rows []issueRow
	var ids []string
	for i := 0; i < 501; i++ {
		id := fmt.Sprintf("visible-%d", i)
		rows = append(rows, issueRow{ID: id, ProjectID: "alpha", Payload: mustJSON(domain.Issue{ID: id, ProjectID: "alpha", Description: strings.Repeat("x", 2048)})})
		ids = append(ids, id, id)
	}
	if err := s.DB.CreateInBatches(rows, 50).Error; err != nil {
		t.Fatal(err)
	}
	var selections [][]string
	var reject bool
	fault := errors.New("injected issue lookup failure")
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:issue-project-ids", func(q *gorm.DB) {
		if q.Statement.Table != "issues" {
			return
		}
		selections = append(selections, q.Statement.Selects)
		if reject {
			q.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}

	linked := domain.Run{ExecutionContext: domain.TelemetryContext{ProjectID: "stamped", IssueID: ids[0]}}
	if got, err := s.RunIssueProjectIDs([]domain.Run{linked, {}}); err != nil || len(got) != 0 || len(selections) != 0 {
		t.Fatalf("stamped run consulted issues: %#v %v %v", got, selections, err)
	}
	got, err := s.IssueProjectIDs(append(ids, "", "absent"))
	if err != nil || len(got) != 501 || got[ids[0]] != "alpha" || got[ids[len(ids)-1]] != "alpha" || len(selections) != 2 {
		t.Fatalf("got %d links, queries=%v err=%v", len(got), selections, err)
	}
	for _, selects := range selections {
		if !reflect.DeepEqual(selects, []string{"id", "project_id"}) {
			t.Fatalf("unexpected columns %v", selects)
		}
	}
	legacy := domain.Run{ExecutionContext: domain.TelemetryContext{IssueID: ids[1]}}
	fallback, err := s.RunIssueProjectIDs([]domain.Run{legacy, linked})
	if err != nil || len(fallback) != 1 || domain.RunProjectID(legacy, fallback[ids[1]]) != "alpha" || domain.RunProjectID(linked, fallback[ids[0]]) != "stamped" {
		t.Fatalf("unexpected project mapping: %#v %v", fallback, err)
	}
	reject = true
	if partial, err := s.RunIssueProjectIDs([]domain.Run{legacy}); !errors.Is(err, fault) || partial != nil {
		t.Fatalf("must not treat failure as an unlinked issue: %#v %v", partial, err)
	}
}

func TestTaskContextsAndRunScopeUseOnlyAccessibleLinks(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, project := range []string{"first", "other"} {
		if err := s.PutIssue(domain.Issue{ID: "issue-" + project, ProjectID: project, Title: project}); err != nil {
			t.Fatal(err)
		}
	}
	for id, ctx := range map[string]domain.TelemetryContext{
		"replay":   {ProjectID: "first", Purpose: domain.RunPurposeEvolutionReplay},
		"direct":   {ProjectID: "first", IssueID: "issue-other"},
		"legacy":   {IssueID: "issue-first"},
		"outside":  {IssueID: "issue-other"},
		"personal": {ResponsibleUserID: 77},
	} {
		if err := s.PutRun(domain.Run{ID: id, Kind: "workspace", ExecutionContext: ctx, Status: "succeeded"}); err != nil {
			t.Fatal(err)
		}
		// Current writes stamp the linked project during admission. Preserve the
		// original empty stamp to exercise rows created by older releases.
		if ctx.ProjectID == "" && ctx.IssueID != "" {
			if err := s.DB.Model(&runRow{}).Where("id = ?", id).Update("execution_context", mustJSON(ctx)).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	contexts, err := s.TaskRunContexts([]string{"direct", "missing", "personal", "replay", "direct"})
	if err != nil || len(contexts) != 2 || contexts["direct"].ProjectID != "first" || contexts["personal"].ResponsibleUserID != 77 {
		t.Fatalf("unexpected task contexts: %#v %v", contexts, err)
	}
	f := domain.AnalyticsFilter{ProjectID: " first ", ProjectIDs: []string{"first", "other"}, PersonalOwnerID: 77}
	got, err := s.RunSummaryHeadersFor(f, "")
	if err != nil || len(got) != 2 {
		t.Fatalf("wanted direct and legacy, got %d %v", len(got), err)
	}
	for _, run := range got {
		if run.ID != "direct" && run.ID != "legacy" {
			t.Fatalf("unexpected run %s", run.ID)
		}
	}
	f.ProjectIDs = []string{"other"}
	if got, err = s.RunSummaryHeadersFor(f, ""); err != nil || len(got) != 0 {
		t.Fatalf("intersection was not empty: %d %v", len(got), err)
	}
	f.ProjectIDs = nil
	fault := errors.New("injected issue read error")
	if err := s.DB.Callback().Query().Before("gorm:query").Register("test:fail-project-lookup", func(q *gorm.DB) {
		if q.Statement.Table == "issues" {
			q.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if got, err = s.RunSummaryHeadersFor(f, ""); !errors.Is(err, fault) || got != nil {
		t.Fatalf("scope failure should be reported, got %d %v", len(got), err)
	}
}

func TestAnalyticsReadsOnlyIssuesInProjectScope(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, id := range []string{"alpha", "beta", "gamma"} {
		if err := s.PutIssue(domain.Issue{ID: "issue-" + id, ProjectID: id, Status: "in_progress", Description: strings.Repeat(id, 4096)}); err != nil {
			t.Fatal(err)
		}
	}

	// The final totals alone cannot detect a full-table read followed by
	// in-memory filtering. Count the issue rows actually returned by SQL.
	var rows atomic.Int64
	if err := s.DB.Callback().Query().After("gorm:query").Register("test:analytics-issue-rows", func(q *gorm.DB) {
		if q.Statement.Table == "issues" {
			rows.Add(q.RowsAffected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []domain.AnalyticsFilter{
		{ProjectID: "alpha"},
		{ProjectID: "empty"},
		{ProjectIDs: []string{"beta", "gamma"}},
		{ProjectID: "alpha", ProjectIDs: []string{"gamma"}},
		{ProjectIDs: []string{}, PersonalOwnerID: 7},
		{},
	} {
		var want int64
		for _, id := range []string{"alpha", "beta", "gamma"} {
			if f.MatchesProject(id) {
				want++
			}
		}
		for _, scope := range []string{"overview", "dashboard", ""} {
			f.Scope = scope
			rows.Store(0)
			snapshot := s.Analytics(f)
			if n := rows.Load(); n != want || int64(snapshot.Summary.InProgressIssues) != want || len(snapshot.DataErrors) != 0 {
				t.Errorf("scope=%q project=%q projects=%#v read %d rows, WIP=%d, errors=%v, want %d", f.Scope, f.ProjectID, f.ProjectIDs, n, snapshot.Summary.InProgressIssues, snapshot.DataErrors, want)
			}
		}
	}
}

// Project-only list and analytics queries need a usable leftmost prefix.
func TestIssueIndexStartsWithProject(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	var columns []string
	if err := s.DB.Raw("SELECT name FROM pragma_index_info('idx_issues_project_status') ORDER BY seqno").Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(columns, []string{"project_id", "status"}) {
		t.Fatalf("issue index = %v, want project_id then status", columns)
	}
}
