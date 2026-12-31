package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestNotificationChildApprovalUsesParentIssue(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, child := notificationFixture(t, s, "linked")
	child.ExecutionContext.ParentRunID = "middle"
	child.Status = "waiting"
	child.Nodes["agent"].Status = "waiting_approval"
	child.Events[0].Type = "gate.waiting"
	issue := domain.Issue{ID: "req", ProjectID: bot.ProjectID, Title: "跨节点验收"}
	if err := s.PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	for _, run := range []domain.Run{
		{ID: "root", ExecutionContext: domain.TelemetryContext{ProjectID: bot.ProjectID}},
		{ID: "middle", ExecutionContext: domain.TelemetryContext{ProjectID: bot.ProjectID, ParentRunID: "root"}},
	} {
		if err := s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutTask(domain.Task{ID: "task", RunID: "root", IssueID: issue.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordBotChatOrigin(domain.BotChatOrigin{ConfigID: bot.ID, ProjectID: bot.ProjectID,
		ConversationID: "conv", ChatType: "group", ChatID: "original-chat", SenderID: "sender", RunID: child.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(child); err != nil {
		t.Fatal(err)
	}
	items, err := s.NotificationDeliveries(bot.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	targets := map[string]bool{}
	for _, item := range items {
		if !strings.Contains(item.Content, issue.Title) {
			t.Errorf("missing issue in %s: %s", item.TargetID, item.Content)
		}
		targets[item.TargetID] = true
	}
	if !targets[bot.Target.ID] || !targets["original-chat"] {
		t.Fatalf("missing delivery targets: %v", targets)
	}
	child.ExecutionContext.ProjectID = "another"
	if _, ok := s.IssuesRepo.notificationIssue(s.DB, child, "another"); ok {
		t.Fatal("inherited issue crossed a project boundary")
	}
	child.ExecutionContext.ParentRunID = child.ID
	if _, ok := s.IssuesRepo.notificationIssue(s.DB, child, "another"); ok {
		t.Fatal("cyclic parent should stay unlinked")
	}
}
