package squad

import (
	"context"
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

type testStore struct {
	reload *Snapshot
	run    domain.Run
}

func (db *testStore) Load(_ context.Context, project, issue string) (*Snapshot, error) {
	if db.reload == nil || project != db.reload.ProjectID || issue != db.reload.IssueID {
		return nil, errors.New("unexpected load")
	}
	return db.reload, nil
}
func (db *testStore) SquadRun(_ context.Context, project, attempt, id string) (domain.Run, error) {
	if project != "p" || attempt == "" || id != "" && db.run.ID != id {
		return domain.Run{}, errors.New("unexpected run lookup")
	}
	return db.run, nil
}
func fixture() (*Snapshot, Access, Command) {
	s := &domain.Squad{ProjectID: "p", IssueID: "i", UserIDs: []int64{1}, AgentIDs: []string{"a"}, Tasks: []domain.SquadTask{{ID: "t", AgentID: "a", Status: "ready", Title: "report"}}}
	a := Access{Project: domain.Project{ID: "p"}, Issue: domain.Issue{ProjectID: "p", ID: "i"}, CanWrite: true, Members: domain.SquadMembers{ActorID: 1, Users: map[int64]string{1: "owner"}, Agents: map[string]string{"a": "writer"}}}
	return &Snapshot{Squad: s}, a, Command{SquadAction: domain.SquadAction{Revision: new(int64), Action: "start", TaskID: "t"}}
}

func TestNoLaunchOnStaleScopeOrWriteConflict(t *testing.T) {
	for _, kind := range []string{"scope", "viewer", "stale", "commit"} {
		t.Run(kind, func(t *testing.T) {
			s, a, cmd := fixture()
			switch kind {
			case "scope":
				a.Issue.ProjectID = "other"
			case "viewer":
				a.CanWrite = false
			case "stale":
				s.Revision++
			}
			saves := 0
			s.Save = func(context.Context) error { saves++; return domain.ErrSquadConflict }
			// A dispatch without a committed reservation would reach a nil launcher.
			_, err := (Service{}).Submit(t.Context(), s, a, cmd, "")
			if err == nil || (saves == 1) != (kind == "commit") {
				t.Fatalf("err=%v saves=%d", err, saves)
			}
			var rejection *Rejection
			if errors.As(err, &rejection) == (kind == "commit") {
				t.Fatalf("wrong failure classification: %v", err)
			}
		})
	}
}

func TestRecoverLaunchAfterDisconnect(t *testing.T) {
	s, a, cmd := fixture()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	saves, calls := 0, 0
	s.Save = func(c context.Context) error { saves++; return c.Err() }
	db := &testStore{}
	h := Service{Store: db, Sanitize: func(int64, string, int) string { return "safe" }}
	h.Launch = func(_ context.Context, _ domain.Issue, _ *domain.Squad, task domain.SquadTask, actor int64) error {
		calls++
		if saves != 1 || actor != 1 || task.AttemptID == "" {
			t.Fatal("launch was not reserved")
		}
		db.run = domain.Run{ID: "run", Status: "succeeded"}
		cancel()
		return context.Canceled
	}
	got, err := h.Submit(ctx, s, a, cmd, "")
	if err != nil {
		t.Fatal(err)
	}
	task := got.Task("t")
	if task.RunID != "run" || task.Status != "review" || calls != 1 || saves != 2 {
		t.Fatalf("recovery %v calls=%d saves=%d", task, calls, saves)
	}
	if _, err = h.Refresh(t.Context(), got, a.Members); err != nil || saves != 2 {
		t.Fatalf("duplicate terminal message: %v saves=%d", err, saves)
	}
}

func TestConcurrentQuestionAnswerCannotReplaceNewAttempt(t *testing.T) {
	first, _, _ := fixture()
	next, _, _ := fixture()
	for _, s := range []*Snapshot{first, next} {
		s.Tasks[0].Question = true
		s.Tasks[0].Status = "running"
		s.Tasks[0].UpdatedAt = time.Now()
	}
	first.Tasks[0].AttemptID = "old"
	next.Tasks[0].AttemptID = "new"
	db := &testStore{reload: first}
	first.Save = func(context.Context) error { db.reload = next; return domain.ErrSquadConflict }
	next.Save = func(context.Context) error { t.Fatal("overwrote a newer question"); return nil }
	err := (Service{Store: db}).RecordAnswer(t.Context(), "p", "i", first.Tasks[0], "writer", "answer", "")
	if err != nil || next.Task("t").Output != "" || next.Task("t").Status != "running" {
		t.Fatalf("late answer: %v", err)
	}
}
