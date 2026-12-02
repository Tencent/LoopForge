package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestAssignedApprovalOutboxUsesEligiblePrivateRecipients(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	bot, run := notificationFixture(t, store, "assigned-review")
	bot.InteractionEnabled = true
	if err := store.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	const owner, reviewer, viewer, unassigned, inactive = 41, 42, 43, 44, 45
	for id, login := range map[int64]string{
		owner: "project-owner", reviewer: "reviewer", viewer: "viewer", unassigned: "developer", inactive: "inactive",
	} {
		if err := store.PutUser(domain.User{ID: id, LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.SetUserDisabled(inactive, true, "owner"); err != nil {
		t.Fatal(err)
	}
	project, found := store.Project(bot.ProjectID)
	if !found {
		t.Fatal("fixture project is absent")
	}
	project.OwnerID = owner
	project.Members = []domain.ProjectMember{
		{UserID: reviewer, Role: "member", Duties: []string{"testing"}},
		{UserID: viewer, Role: "viewer", Duties: []string{"testing"}},
		{UserID: unassigned, Role: "member", Duties: []string{"development"}},
		{UserID: inactive, Role: "member", Duties: []string{"testing"}},
	}
	if err := store.PutProject(project); err != nil {
		t.Fatal(err)
	}

	for _, binding := range []struct {
		sender  string
		userID  int64
		created time.Time
	}{
		{"owner-im", owner, now},
		{"reviewer-current", reviewer, now},
		{"reviewer-old", reviewer, now.Add(-time.Hour)},
		{"viewer-im", viewer, now},
		{"developer-im", unassigned, now},
		{"inactive-im", inactive, now},
	} {
		if err := store.DB.Create(&domain.BotUserBinding{
			ID: botIdentityID(bot.IdentityScope(), binding.sender), ConfigID: bot.ID, BotID: bot.IdentityScope(),
			SenderID: binding.sender, UserID: binding.userID, CreatedAt: binding.created,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	node := &run.WorkflowSnapshot.Nodes[0]
	node.Type = "approval"
	node.Approval = domain.ApprovalPolicy{UserIDs: []int64{owner}, Duties: []string{"testing"}}
	run.Status = "waiting"
	run.Nodes[node.ID].Status = "waiting_approval"
	run.Events[0].Type = "gate.waiting"
	if err := store.RecordBotChatOrigin(domain.BotChatOrigin{
		ConfigID: bot.ID, ProjectID: bot.ProjectID, ConversationID: "group-conversation",
		ChatType: "group", ChatID: bot.Target.ID, SenderID: "developer-im", RunID: run.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}

	items, err := store.NotificationDeliveries(bot.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	byTarget := map[string]map[string]int{
		"owner-im":         {},
		"reviewer-current": {},
	}
	for _, delivery := range items {
		kinds, expected := byTarget[delivery.TargetID]
		if !expected || delivery.Origin != domain.NotificationOriginApproval || delivery.TargetType != "single" {
			t.Fatalf("unexpected approval delivery to %s (%s, %s)", delivery.TargetID, delivery.Origin, delivery.TargetType)
		}
		kinds[delivery.EventType]++
	}
	for target, kinds := range byTarget {
		if kinds["waiting"] != 1 || kinds[domain.NotificationEventWaitingReminder] != 1 || len(kinds) != 2 {
			t.Fatalf("%s should receive one notice and one reminder, got %v", target, kinds)
		}
	}
}
