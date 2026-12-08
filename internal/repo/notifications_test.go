package repo

import (
	"agentflow/internal/domain"
	"fmt"
	"gorm.io/gorm"
	"os"
	"sync"
	"testing"
	"time"
)

func notificationFixture(t *testing.T, s *Store, suffix string) (domain.NotificationBot, domain.Run) {
	t.Helper()
	bot := domain.NotificationBot{ID: "bot-" + suffix, ProjectID: "project-" + suffix, Name: "通知 Bot", BotID: "wecom-test", Enabled: true, SecretConfigured: true, Target: &domain.BotChat{ID: "chat-test", Name: "研发群", Type: "group"}}
	if err := s.PutProject(domain.Project{ID: bot.ProjectID, Name: "研发项目"}); err != nil {
		t.Fatal(err)
	}
	// Stores opened with Open (MySQL tests) have no keyring until the
	// process installs one; secrets are sealed, so tests install the test key.
	if s.credentialKeyring() == nil {
		s.SetCredentialKeyring(testCredentialKeyring)
	}
	if err := s.SaveNotificationBot(bot, "ciphertext-not-a-real-secret"); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ID: "agent", Name: "工程师", Type: "agent", Notifications: []domain.NodeNotification{{BotID: bot.ID, Events: []string{"succeeded", "failed", "waiting"}}}}
	run := domain.Run{ID: "run-" + suffix, WorkflowID: "wf-" + suffix, Status: "running", ExecutionContext: domain.TelemetryContext{ProjectID: bot.ProjectID}, WorkflowSnapshot: domain.WorkflowDefinition{ID: "wf-" + suffix, ProjectID: bot.ProjectID, Name: "交付流程", Nodes: []domain.WorkflowNode{node}}, Nodes: map[string]*domain.NodeRun{"agent": {NodeID: "agent", Status: "succeeded", Attempt: 1}}, Events: []domain.RunEvent{{ID: "event-" + suffix, NodeID: "agent", Type: "node.failed", Timestamp: time.Now().UTC()}}}
	return bot, run
}
func TestNotificationOutboxAtomicAndIdempotent(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, run := notificationFixture(t, s, "atomic")
	// An invalid persisted Bot forces enqueue failure, rolling back the run event and header.
	if err = s.DB.Model(&notificationBotRow{}).Where("id = ?", bot.ID).Update("payload", []byte(`not-json`)).Error; err != nil {
		t.Fatal(err)
	}
	if err = s.PutRun(run); err == nil {
		t.Fatal("expected rollback")
	}
	if _, ok := s.RunState(run.ID); ok {
		t.Fatal("run committed despite outbox failure")
	}
	if err = s.SaveNotificationBot(bot, ""); err == nil {
		t.Fatal("corrupt bot should not be silently overwritten")
	}
	if err = s.DB.Where("id = ?", bot.ID).Delete(&notificationBotRow{}).Error; err != nil {
		t.Fatal(err)
	}
	if err = s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	items, err := s.NotificationDeliveries(bot.ProjectID)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected one delivery: %v %+v", err, items)
	}
	// Cross-project references in a snapshot must never enqueue messages.
	other := run
	other.ID = "other-run"
	other.ExecutionContext.ProjectID = "another-project"
	if err = s.PutRun(other); err != nil {
		t.Fatal(err)
	}
	items, _ = s.NotificationDeliveries(bot.ProjectID)
	if len(items) != 1 {
		t.Fatal("cross-project enqueue")
	}
	// A stale lease owner cannot complete a reclaimed job.
	first, err := s.ClaimNotification(time.Now().UTC(), "owner-1")
	if err != nil || first == nil {
		t.Fatal(err)
	}
	if row, err := s.ClaimNotification(time.Now().UTC(), "owner-2"); err != nil || row != nil {
		t.Fatalf("concurrent claimant got row: %v", err)
	}
	if err = s.DB.Model(first).Update("lease_until", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	second, err := s.ClaimNotification(time.Now().UTC(), "owner-2")
	if err != nil || second == nil {
		t.Fatal(err)
	}
	if err = s.FinishNotification(*first, "sent", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	items, _ = s.NotificationDeliveries(bot.ProjectID)
	if items[0].Status != "sending" {
		t.Fatal("stale owner completed job")
	}
	if err = s.FinishNotification(*second, "sent", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	items, _ = s.NotificationDeliveries(bot.ProjectID)
	if items[0].Status != "sent" {
		t.Fatal("current owner could not finish")
	}
}

func TestApprovalReminderDeduplicatesAnOriginThatMatchesTheWorkflowBinding(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, run := notificationFixture(t, s, "shared-recipient")
	run.Status = "waiting"
	run.Nodes["agent"].Status = "waiting_approval"
	run.Events[0].Type = "gate.waiting"
	if err := s.RecordBotChatOrigin(domain.BotChatOrigin{ConfigID: bot.ID, ProjectID: bot.ProjectID,
		ConversationID: "conv", ChatType: bot.Target.Type, ChatID: bot.Target.ID, SenderID: "sender", RunID: run.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	run.Events = append(run.Events, domain.RunEvent{ID: "again", NodeID: "agent", Type: "approval.waiting", Timestamp: run.Events[0].Timestamp.Add(time.Second)})
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	items, err := s.NotificationDeliveries(bot.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	var immediate, followUp int
	for _, item := range items {
		if item.EventType == domain.NotificationEventWaitingReminder {
			followUp++
		} else if item.EventType == "waiting" {
			immediate++
		}
	}
	if immediate != 2 || followUp != 1 {
		t.Fatalf("got %d waiting notices and %d follow-ups, want 2 and 1", immediate, followUp)
	}
}

func TestWorkflowNotificationValidation(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, run := notificationFixture(t, s, "validation")
	w := run.WorkflowSnapshot
	if err = s.PutWorkflow(w); err != nil {
		t.Fatal(err)
	}
	w, _ = s.Workflow(w.ID)
	w.Nodes[0].Notifications[0].Template = "{{secret}}"
	if err = s.PutWorkflow(w); err == nil {
		t.Fatal("unknown template variable accepted")
	}
	w.Nodes[0].Notifications[0].Template = ""
	w.ProjectID = "foreign"
	if err = s.PutWorkflow(w); err == nil {
		t.Fatal("cross-project bot accepted")
	}
	w.ProjectID = run.ExecutionContext.ProjectID
	w.Shared = true
	if err = s.PutWorkflow(w); err == nil {
		t.Fatal("project bot leaked into shared workflow")
	}
}
func TestMySQLNotificationConcurrentClaims(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("local MySQL DSN not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, run := notificationFixture(t, s, fmt.Sprint(time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = s.DeleteNotificationBot(bot.ID)
		_ = s.DB.Where("project_id = ?", bot.ProjectID).Delete(&domain.NotificationDelivery{}).Error
	})
	if err = s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			row, err := s.ClaimNotification(time.Now().UTC(), fmt.Sprint(i))
			if err != nil {
				t.Errorf("claim: %v", err)
			}
			if row != nil {
				mu.Lock()
				count++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if count != 1 {
		t.Fatalf("got %d claimants", count)
	}
}

// A failed enclosing transaction must roll back outbox insertion even after a valid enqueue.
func TestNotificationEnqueueRollback(t *testing.T) {
	s, _ := OpenTest()
	defer s.Close()
	bot, run := notificationFixture(t, s, "rollback")
	_ = s.DB.Transaction(func(tx *gorm.DB) error {
		if err := s.NotificationsRepo.enqueueRunNotifications(tx, run, run.Events[0], 0); err != nil {
			t.Fatal(err)
		}
		return fmt.Errorf("abort")
	})
	items, _ := s.NotificationDeliveries(bot.ProjectID)
	if len(items) != 0 {
		t.Fatal("outbox escaped transaction")
	}
}

func TestNotificationHumanDecisionEvents(t *testing.T) {
	for _, tc := range []struct{ kind, trigger string }{
		{"agent.turns.declined", "failed"}, {"agent.turns.exhausted", "waiting"}, {"agent.loop.exhausted", "waiting"}, {"node.paused", "waiting"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			s, err := OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			bot, run := notificationFixture(t, s, tc.kind)
			run.Events[0].Type = tc.kind
			if err = s.PutRun(run); err != nil {
				t.Fatal(err)
			}
			items, err := s.NotificationDeliveries(bot.ProjectID)
			if err != nil || len(items) != 1 || items[0].EventType != tc.trigger {
				t.Fatalf("event not covered: %v %+v", err, items)
			}
		})
	}
}
func TestDisabledBotDoesNotPreventEditingItsWorkflow(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, run := notificationFixture(t, s, "disabled-flow")
	bot.Enabled = false
	if err = s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	if err = s.PutWorkflow(run.WorkflowSnapshot); err != nil {
		t.Fatal(err)
	}
	if err = s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	items, _ := s.NotificationDeliveries(bot.ProjectID)
	if len(items) != 0 {
		t.Fatal("disabled bot enqueued notification")
	}
}

func TestRunNotificationBindings(t *testing.T) {
	sopBindings := []domain.NotificationBinding{{BotID: "bot-sop", Events: []string{"succeeded", "failed"}, Scope: "run"}}
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Notifications: sopBindings, Nodes: []domain.WorkflowNode{{ID: "agent", Type: "agent"}}}}
	sopNode := domain.WorkflowNode{Type: "agent", Notifications: sopBindings}
	nodeFailed := []domain.RunEvent{{NodeID: "agent", Type: "node.failed"}}

	got := runNotificationBindings(run, domain.WorkflowNode{ID: "agent"}, "failed")
	if len(got) != 1 || got[0].BotID != "bot-sop" || got[0].Scope != "node" || fmt.Sprint(got[0].Events) != "[waiting failed]" {
		t.Fatalf("workflow node should use LOOP reminder bindings, got %+v", got)
	}
	if got := runNotificationBindings(run, sopNode, "succeeded"); fmt.Sprint(got) != fmt.Sprint(sopBindings) {
		t.Fatalf("LOOP node on success should keep its own bindings, got %+v", got)
	}
	run.Events = nodeFailed
	if got := runNotificationBindings(run, sopNode, "failed"); fmt.Sprint(got) != fmt.Sprint(sopBindings) {
		t.Fatalf("LOOP node after a node failure should keep its own bindings, got %+v", got)
	}
	run.Events = nil
	got = runNotificationBindings(run, sopNode, "failed")
	if len(got) != 1 || got[0].BotID != "bot-sop" || got[0].Scope != "run" || fmt.Sprint(got[0].Events) != "[failed]" || got[0].WaitingPolicy != "actionable" {
		t.Fatalf("LOOP node failing without node failure should fall back to run-scoped failed reminders, got %+v", got)
	}
	if fmt.Sprint(sopBindings[0].Events) != "[succeeded failed]" {
		t.Fatalf("fallback must not mutate the workflow bindings, got %+v", sopBindings)
	}
}

func TestRunHasNodeFailureEvent(t *testing.T) {
	cases := []struct {
		name   string
		events []domain.RunEvent
		want   bool
	}{
		{"empty", nil, false},
		{"run-level failure", []domain.RunEvent{{Type: "node.failed"}}, false},
		{"node success", []domain.RunEvent{{NodeID: "agent", Type: "node.succeeded"}}, false},
		{"node failure", []domain.RunEvent{{NodeID: "agent", Type: "node.succeeded"}, {NodeID: "agent", Type: "node.failed"}}, true},
		{"declined turns", []domain.RunEvent{{NodeID: "agent", Type: "agent.turns.declined"}}, true},
	}
	for _, tc := range cases {
		if got := runHasNodeFailureEvent(tc.events); got != tc.want {
			t.Errorf("%s: runHasNodeFailureEvent = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSharedWorkflowFallbackToProjectEnabledBot(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.credentialKeyring() == nil {
		s.SetCredentialKeyring(testCredentialKeyring)
	}
	const projectID = "project-shared-fallback"
	if err := s.PutProject(domain.Project{ID: projectID, Name: "PromptAtlas"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	tgBot := domain.NotificationBot{
		ID:        "bot-tg-fallback",
		ProjectID: projectID,
		Channel:   domain.BotChannelTelegram,
		Name:      "Telegram Bot",
		BotID:     "musa_assistant_bot",
		Enabled:   true,
		Target:    &domain.BotChat{ID: "1817542369", Name: "Operator", Type: "single", VerifiedAt: &now},
	}
	if err := s.SaveNotificationBot(tgBot, "secret-token"); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Create(&domain.BotUserBinding{
		ID:               botIdentityID(tgBot.IdentityScope(), "1817542369"),
		ConfigID:         tgBot.ID,
		Channel:          domain.BotChannelTelegram,
		BotID:            tgBot.IdentityScope(),
		SenderID:         "1817542369",
		UserID:           1,
		TargetVerifiedAt: &now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	sharedRun := domain.Run{
		ID:               "run-shared-wait",
		WorkflowID:       "lf-sop-fullstack-delivery",
		Status:           "waiting",
		ExecutionContext: domain.TelemetryContext{ProjectID: projectID, Language: "vi-VN"},
		WorkflowSnapshot: domain.WorkflowDefinition{
			ID:     "lf-sop-fullstack-delivery",
			Name:   "Triển khai Fullstack",
			Shared: true,
			Nodes: []domain.WorkflowNode{
				{ID: "accept", Name: "Phê duyệt", Type: "approval"},
			},
		},
		Nodes: map[string]*domain.NodeRun{
			"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1},
		},
		Events: []domain.RunEvent{
			{ID: "evt-wait-1", NodeID: "accept", Type: "gate.waiting", Timestamp: now},
		},
	}
	if err := s.PutRun(sharedRun); err != nil {
		t.Fatal(err)
	}
	items, err := s.NotificationDeliveries(projectID)
	if err != nil {
		t.Fatal(err)
	}
	var waitingItems []domain.NotificationDelivery
	for _, it := range items {
		if it.EventType == "waiting" {
			waitingItems = append(waitingItems, it)
		}
	}
	if len(waitingItems) != 1 || waitingItems[0].BotID != tgBot.ID || waitingItems[0].NodeID != "accept" {
		t.Fatalf("expected 1 immediate waiting alert for shared SOP, got %+v (all=%+v)", waitingItems, items)
	}

	// Custom project workflow without Shared/Generic and without explicit bindings should not receive fallback alerts.
	customRun := sharedRun
	customRun.ID = "run-custom-nowait"
	customRun.WorkflowSnapshot.Shared = false
	customRun.WorkflowSnapshot.Generic = false
	customRun.Events = []domain.RunEvent{{ID: "evt-wait-2", NodeID: "accept", Type: "gate.waiting", Timestamp: now}}
	if err := s.PutRun(customRun); err != nil {
		t.Fatal(err)
	}
	afterCustom, _ := s.NotificationDeliveries(projectID)
	if len(afterCustom) != len(items) {
		t.Fatalf("custom workflow without explicit notification config should not trigger fallback, got %+v", afterCustom)
	}
}
