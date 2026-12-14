package repo

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

func TestSquadSnapshotIsolationRevisionAndRestart(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	p := domain.Project{ID: "squad-project", Name: "Squad"}
	if err = st.PutProject(p); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "squad-issue", ProjectID: p.ID, Title: "Issue"}
	if err = st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	load := func(project string) *SquadSnapshot {
		got, err := st.IssueSquad(t.Context(), project, issue.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	now := time.Now().UTC()
	m := domain.SquadMembers{ActorID: 2, Users: map[int64]string{2: "M"}, Agents: map[string]string{"a": "A"}}
	apply := func(s *SquadSnapshot, a domain.SquadAction) {
		a.Revision = &s.Revision
		now = now.Add(time.Second)
		if _, err := s.Apply(a, m, now); err != nil {
			t.Fatal(err)
		}
	}
	save := func(s *SquadSnapshot) {
		if err := st.SaveIssueSquad(t.Context(), s); err != nil {
			t.Fatal(err)
		}
	}
	s, stale := load(p.ID), load(p.ID)
	apply(s, domain.SquadAction{Action: "team", AgentIDs: []string{"a"}})
	save(s)
	if err := st.SaveIssueSquad(t.Context(), stale); !errors.Is(err, domain.ErrSquadConflict) {
		t.Fatalf("lost create race: %v", err)
	}
	stale = load(p.ID)
	s = load(p.ID)
	apply(s, domain.SquadAction{Action: "ask", Text: "What?", AgentID: "a"})
	save(s)
	apply(stale, domain.SquadAction{Action: "ask", Text: "stale", AgentID: "a"})
	if err := st.SaveIssueSquad(t.Context(), stale); !errors.Is(err, domain.ErrSquadConflict) {
		t.Fatalf("stale update: %v", err)
	}
	s = load(p.ID)
	if len(s.Tasks) != 1 || s.Tasks[0].AttemptID == "" || s.Tasks[0].Status != "running" || len(s.Messages) != 2 || s.Messages[1].Text != "@A What?" {
		t.Fatalf("reservation missing: %+v", s)
	}
	tsk := &s.Tasks[0]
	s.Fail(tsk, "temporary", now.Add(time.Second))
	save(s)
	s = load(p.ID)
	if len(s.Messages) != 3 || s.Tasks[0].Status != "failed" || s.Tasks[0].Error != "temporary" {
		t.Fatalf("failure not saved %+v", s)
	}
	if got := load("other-project"); len(got.Tasks) != 0 || len(got.Messages) != 0 || got.Revision != 0 {
		t.Fatal("cross-project data")
	}
}

func TestSquadMessagePagesAndIssueCleanup(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err = st.PutProject(domain.Project{ID: "p-pages", Name: "Pages"}); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ID: "issue-pages", ProjectID: "p-pages", Title: "Pages"}
	if err = st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	s, err := st.IssueSquad(ctx, issue.ProjectID, issue.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.UserIDs = []int64{1}
	s.Tasks = append(s.Tasks, domain.SquadTask{ID: "t1", Status: "human", UserID: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()})
	for range 107 {
		s.Messages = append(s.Messages, domain.SquadMessage{ID: domain.NewTraceID(), Kind: "human", UserID: 1, Text: "example", CreatedAt: time.Now()})
	}
	first := s.Messages[0].ID
	if err = st.SaveIssueSquad(ctx, s); err != nil {
		t.Fatal(err)
	}
	got, err := st.IssueSquad(ctx, issue.ProjectID, issue.ID)
	if err != nil || !got.HasMore || len(got.Messages) != 100 {
		t.Fatalf("page size %v %+v", err, got)
	}
	older, more, err := st.IssueSquadBefore(ctx, issue.ProjectID, issue.ID, got.Messages[0].ID)
	if err != nil || more || len(older) != 7 || older[0].ID != first {
		t.Fatalf("missing history %v %d", err, len(older))
	}
	if _, _, err := st.IssueSquadBefore(ctx, "other-project", issue.ID, got.Messages[0].ID); !errors.Is(err, ErrSquadCursor) {
		t.Fatal("foreign cursor")
	}
	if err = st.DeleteIssue(issue.ID); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&squadRow{}, &squadTaskRow{}, &squadMessageRow{}} {
		var count int64
		err = st.DB.Model(model).Where("issue_id = ?", issue.ID).Count(&count).Error
		if err != nil || count != 0 {
			t.Fatalf("%T orphan rows %d: %v", model, count, err)
		}
	}
	if err = st.SaveIssueSquad(ctx, got); err == nil {
		t.Fatal("late reply restored an orphaned group")
	}
}

func TestSquadRollbackRetriesDoNotDuplicateMessagesOrDeletes(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	issue := domain.Issue{ID: "deadlock", ProjectID: "p", Title: "Demo"}
	if err := st.PutProject(domain.Project{ID: issue.ProjectID, Name: "Test"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	load := func() *SquadSnapshot {
		got, err := st.IssueSquad(t.Context(), issue.ProjectID, issue.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	s := load()
	s.Messages = append(s.Messages, domain.SquadMessage{ID: "first", Kind: "human", Text: "one", CreatedAt: time.Now()})
	writes, deletes := 0, 0
	failFirst := func(count *int) func(*gorm.DB) {
		return func(tx *gorm.DB) {
			if tx.Statement.Table != "issue_squad_messages" {
				return
			}
			(*count)++
			if *count == 1 {
				tx.AddError(&mysqldriver.MySQLError{Number: 1213, Message: "rollback victim"})
			}
		}
	}
	if err := st.DB.Callback().Create().Before("gorm:create").Register("test:deadlock_insert", failFirst(&writes)); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveIssueSquad(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if got := load(); writes != 2 || got.Revision != 1 || len(got.Messages) != 1 {
		t.Fatalf("write attempts %d, snapshot %+v", writes, got)
	}
	if err := st.DB.Callback().Delete().Before("gorm:delete").Register("test:deadlock_delete", failFirst(&deletes)); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteIssue(issue.ID); err != nil {
		t.Fatal(err)
	}
	if got := load(); deletes != 2 || got.Revision != 0 || len(got.Messages) != 0 {
		t.Fatalf("delete attempts %d, snapshot %+v", deletes, got)
	}
}
