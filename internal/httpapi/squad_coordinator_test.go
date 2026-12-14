package httpapi

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func setupCoordinator(t *testing.T) (*squadClient, string, string) {
	t.Helper()
	c := newSquadClient(t)
	c.call("owner", "", map[string]any{"action": "team", "agentIds": []string{"expert"}}, 200)
	c.call("owner", "", map[string]any{"action": "task", "title": "Define scope", "userId": c.members["owner"]}, 200)
	first := c.view.Tasks[0].ID
	c.call("owner", "", map[string]any{"action": "task", "title": "Check scope", "agentId": "expert", "dependsOn": []string{first}}, 200)
	second := c.view.Tasks[1].ID
	c.call("owner", "", map[string]any{"action": "submit", "taskId": first, "text": "Reviewed scope"}, 200)
	if c.view.AutoHandoff || len(c.view.Handoffs) > 0 {
		t.Fatal("PM on by default")
	}
	return c, first, second
}

func TestSquadCoordinatorHTTPPermissionsScopeAndReplay(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	c, first, second := setupCoordinator(t)
	for _, user := range []string{"reader", "writer"} {
		c.call(user, "", map[string]any{"action": "coordinate", "enabled": true}, 403)
	}
	c.call("owner", "", map[string]any{"action": "coordinate"}, 400)
	c.call("owner", "", map[string]any{"action": "coordinate", "enabled": true}, 200)
	c.call("reader", "", nil, 200)
	if !c.view.AutoHandoff || len(c.view.Handoffs) != 0 {
		t.Fatal("reader must see mode but cannot launch")
	}
	c.call("owner", "", nil, 200)
	preview := c.view.Handoffs[first]
	if preview.TaskID != second || preview.Digest == "" || c.view.Tasks[1].Status != "blocked" {
		t.Fatal("invalid preview")
	}
	cmd := map[string]any{"action": "approve_next", "taskId": first, "nextTaskId": second, "handoffDigest": preview.Digest}
	c.call("reader", "", cmd, 403)
	c.call("writer", "", cmd, 403)
	agent, _ := c.store.Agent("expert")
	agent.Prompt = "changed after preview"
	if err := c.store.PutAgent(agent); err != nil {
		t.Fatal(err)
	}
	c.call("owner", "", cmd, 409)
	c.call("owner", "", nil, 200)
	if c.view.Tasks[0].Status != "review" || c.view.Tasks[1].Status != "blocked" {
		t.Fatal("stale handoff saved")
	}
	cmd["handoffDigest"] = c.view.Handoffs[first].Digest
	issue, _ := c.store.Issue("squad-i")
	issue.ExecutionRunnerID = "new-target"
	if err := c.store.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	c.call("owner", "", cmd, 409)
	issue.ExecutionRunnerID = ""
	if err := c.store.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	c.call("owner", "", nil, 200)
	cmd["handoffDigest"] = c.view.Handoffs[first].Digest
	cmd["nextTaskId"] = "other"
	c.call("owner", "", cmd, 409)
	cmd["nextTaskId"] = second
	c.call("owner", "", cmd, 200)
	c.call("owner", "", cmd, 409)
	for start := time.Now(); time.Since(start) < 25*time.Second && c.view.Tasks[1].Status == "running"; {
		time.Sleep(50 * time.Millisecond)
		c.call("owner", fmt.Sprintf("?since=%d", c.view.Revision), nil, 200)
	}
	task := c.view.Tasks[1]
	if task.Status != "review" || c.view.Tasks[0].Status != "done" || task.RunID == "" {
		t.Fatalf("PM failed %+v", task)
	}
	run, ok := c.store.RunState(task.RunID)
	if !ok || run.ExecutionContext.ResponsibleUserID != c.members["owner"] || !strings.Contains(run.Input, "已确认交接「Define scope」：Reviewed scope") {
		t.Fatalf("bad handoff %s", task.RunID)
	}
	entries := 0
	for _, msg := range c.view.Messages {
		if msg.Name == "PM" && msg.UserID == c.members["owner"] && msg.TaskID == task.ID {
			entries++
		}
	}
	if entries != 1 {
		t.Fatalf("PM audit count %d", entries)
	}
	c.call("owner", "", map[string]any{"action": "coordinate", "enabled": false}, 200)
	c.call("owner", "", nil, 200)
	if c.view.AutoHandoff {
		t.Fatal("disabled mode did not persist")
	}
}

func TestSquadCoordinatorCompetingReservationsAndFailureRecovery(t *testing.T) {
	c, first, second := setupCoordinator(t)
	c.call("owner", "", map[string]any{"action": "coordinate", "enabled": true}, 200)
	store := c.store
	load := func() *repo.SquadSnapshot {
		s, err := store.IssueSquad(t.Context(), "squad-p", "squad-i")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	winner, loser := load(), load()
	actor := c.members["owner"]
	m := domain.SquadMembers{ActorID: actor, Users: map[int64]string{actor: "owner"}, Agents: map[string]string{"expert": "Expert"}}
	for _, s := range []*repo.SquadSnapshot{winner, loser} {
		_, err := s.Apply(domain.SquadAction{Revision: &s.Revision, Action: "approve_next", TaskID: first, NextTaskID: second}, m, time.Now())
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveIssueSquad(t.Context(), winner); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveIssueSquad(t.Context(), loser); !errors.Is(err, domain.ErrSquadConflict) {
		t.Fatalf("second reservation %v", err)
	}
	next := load()
	if next.Task(second).AttemptID != winner.Task(second).AttemptID || next.Task(first).Status != "done" {
		t.Fatal("lost reservation")
	}
	// Simulate an API restart between committing the reservation and dispatch.
	next.Task(second).UpdatedAt = time.Now().Add(-11 * time.Minute)
	if err := store.SaveIssueSquad(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	c.call("owner", "", nil, 200)
	if c.view.Tasks[1].Status != "failed" || c.view.Tasks[0].Status != "done" || c.view.Tasks[1].RunID != "" {
		t.Fatal("unbound reservation was relaunched")
	}
	c.call("owner", "", map[string]any{"action": "takeover", "taskId": second}, 200)
	if c.view.Tasks[1].Status != "human" {
		t.Fatal("cannot take over")
	}
}
