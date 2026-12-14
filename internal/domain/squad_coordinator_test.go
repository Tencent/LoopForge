package domain

import (
	"errors"
	"testing"
	"time"
)

func TestSquadCoordinatorSelectsOnlyNewlyEligibleAI(t *testing.T) {
	now := time.Now().UTC()
	s := Squad{
		Revision: 3, AgentIDs: []string{"a"}, UserIDs: []int64{1},
		Tasks: []SquadTask{
			{ID: "review", Status: "review", UserID: 1, Output: "proposal"},
			{ID: "parallel", Status: "review", UserID: 1},
			{ID: "done", Status: "done"},
			{ID: "independent", Status: "ready", AgentID: "a"},
			{ID: "failed", Status: "failed", AgentID: "a", DependsOn: []string{"review"}},
			{ID: "unavailable", Status: "blocked", AgentID: "gone", DependsOn: []string{"review"}},
			{ID: "question", Status: "blocked", AgentID: "a", Question: true, DependsOn: []string{"review"}},
			{ID: "person", Status: "blocked", UserID: 1, DependsOn: []string{"review"}},
			{ID: "join", Status: "blocked", AgentID: "a", DependsOn: []string{"review", "parallel"}},
			{ID: "first", Status: "blocked", AgentID: "a", DependsOn: []string{"done", "review"}},
			{ID: "another", Status: "blocked", AgentID: "a", DependsOn: []string{"review"}},
		},
	}
	m := SquadMembers{ActorID: 1, Users: map[int64]string{1: "owner"}, Agents: map[string]string{"a": "QA"}}
	cmd := SquadAction{Action: "approve_next", Revision: &s.Revision, TaskID: "review", NextTaskID: "first"}
	if _, err := s.Apply(cmd, m, now); !errors.Is(err, ErrSquadConflict) {
		t.Fatalf("PM off: %v", err)
	}
	on := true
	if _, err := s.Apply(SquadAction{Action: "coordinate", Enabled: &on, Revision: &s.Revision}, m, now); err != nil {
		t.Fatal(err)
	}
	options := s.Handoffs(m.Agents)
	if len(options) != 1 || options["review"].TaskID != "first" || options["review"].Others != 1 {
		t.Fatalf("options=%v", options)
	}
	cmd.NextTaskID = "independent"
	if _, err := s.Apply(cmd, m, now); !errors.Is(err, ErrSquadConflict) || s.Task("review").Status != "review" {
		t.Fatalf("wrong target: %v", err)
	}
	cmd.NextTaskID = "first"
	id, err := s.Apply(cmd, m, now)
	if err != nil || id != "first" || s.Task(id).AttemptID == "" || s.Task(id).Status != "running" || s.Task("review").Status != "done" ||
		s.Task("person").Status != "human" || s.Task("failed").Status != "failed" || s.Task("join").Status != "blocked" || s.Task("another").Status != "ready" ||
		s.Task("independent").Status != "ready" || s.Handoffs(m.Agents)["parallel"].TaskID != "join" {
		t.Fatalf("unexpected coordination %v: %+v", err, s.Tasks)
	}
	if _, err = s.Apply(cmd, m, now); !errors.Is(err, ErrSquadConflict) {
		t.Fatal("approved twice")
	}
}

func TestSquadCoordinatorNeverDispatchesOnRejectOrRetry(t *testing.T) {
	s := Squad{AutoHandoff: true, AgentIDs: []string{"a"}, UserIDs: []int64{1}, Tasks: []SquadTask{
		{ID: "r", Status: "review", AgentID: "a"},
		{ID: "after", Status: "blocked", AgentID: "a", DependsOn: []string{"r"}},
	}}
	m := SquadMembers{ActorID: 1, Users: map[int64]string{1: "owner"}, Agents: map[string]string{"a": "A"}}
	apply := func(cmd SquadAction) string {
		cmd.Revision = &s.Revision
		id, err := s.Apply(cmd, m, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if apply(SquadAction{Action: "reject", TaskID: "r", Text: "Needs evidence"}) != "" || s.Task("r").Status != "ready" || s.Task("after").Status != "blocked" || len(s.Handoffs(m.Agents)) != 0 {
		t.Fatal("rejected work advanced")
	}
	apply(SquadAction{Action: "start", TaskID: "r"})
	s.Propose(s.Task("r"), "A", "evidence", nil, time.Now())
	if apply(SquadAction{Action: "approve", TaskID: "r"}) != "" || s.Task("after").Status != "ready" {
		t.Fatal("ordinary approval started a run")
	}
}
