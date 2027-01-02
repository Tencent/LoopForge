package repo

import (
	"agentflow/internal/domain"
	"fmt"
	"gorm.io/gorm"
	"os"
	"strings"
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
	w.Shared = false
	w.Nodes[0].NotificationMentions = &domain.BotMentions{UserIDs: []string{"not a user id"}}
	if err = s.PutWorkflow(w); err == nil || !strings.Contains(err.Error(), "提醒成员") {
		t.Fatalf("invalid node members accepted, err=%v", err)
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
	t.Cleanup(s.Close)
	bot, run := notificationFixture(t, s, fmt.Sprint(time.Now().UnixNano()))
	t.Cleanup(func() {
		if err := s.DeleteNotificationBot(bot.ID); err != nil {
			t.Error(err)
		}
		if err := s.DB.Where("project_id = ?", bot.ProjectID).Delete(&domain.NotificationDelivery{}).Error; err != nil {
			t.Error(err)
		}
		if err := s.DB.Where("id = ?", bot.ProjectID).Delete(&projectRow{}).Error; err != nil {
			t.Error(err)
		}
	})
	// This outbox fixture holds a platform slot while it is running.
	// Remove it before closing the store so later admission tests start clean.
	admissionMySQLCleanup(t, s, []string{run.ID})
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

func TestNodeRemindersUseTheNodeMembersOrTheLOOPMembers(t *testing.T) {
	loop := []domain.NotificationBinding{{BotID: "bot-sop", Events: []string{"succeeded"}, Scope: "run", Mentions: &domain.BotMentions{UserIDs: []string{"zhangsan"}}}}
	review := domain.WorkflowNode{ID: "review", Type: "agent", NotificationMentions: &domain.BotMentions{UserIDs: []string{"lisi"}, Mobiles: []string{"13800000000"}}}
	build := domain.WorkflowNode{ID: "build", Type: "agent"}
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Notifications: loop, Nodes: []domain.WorkflowNode{review, build}}}

	got := runNotificationBindings(run, review, "")
	if len(got) != 1 || got[0].Mentions == nil || fmt.Sprint(got[0].Mentions.UserIDs, got[0].Mentions.Mobiles) != "[lisi] [13800000000]" {
		t.Fatalf("a node with members should remind them, got %+v", got)
	}
	got = runNotificationBindings(run, build, "")
	if len(got) != 1 || got[0].Mentions == nil || fmt.Sprint(got[0].Mentions.UserIDs) != "[zhangsan]" {
		t.Fatalf("a node without members should remind the LOOP members, got %+v", got)
	}
	got = runNotificationBindings(run, domain.WorkflowNode{Type: "agent", Notifications: domain.WorkflowNotifications(run.WorkflowSnapshot)}, "succeeded")
	if len(got) != 1 || got[0].Mentions == nil || fmt.Sprint(got[0].Mentions.UserIDs) != "[zhangsan]" {
		t.Fatalf("the LOOP completion report should remind the LOOP members, got %+v", got)
	}
	if fmt.Sprint(loop[0].Mentions.UserIDs) != "[zhangsan]" {
		t.Fatalf("node members must not change the LOOP binding, got %+v", loop[0].Mentions)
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

func TestNotificationCompactModeOmitsErrorDetailsAndKeepsURL(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bot, run := notificationFixture(t, s, "compact")
	includeDetails := false
	bot.IncludeNotificationDetails = &includeDetails
	if err := s.SaveNotificationBot(bot, ""); err != nil {
		t.Fatal(err)
	}
	run.Events[0].Type = "node.failed"
	run.Events[0].Message = "SENSITIVE_STACK_TRACE_LINE"
	run.Nodes["agent"].Error = "SENSITIVE_STACK_TRACE_LINE"
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	items, err := s.NotificationDeliveries(bot.ProjectID)
	if err != nil || len(items) != 1 {
		t.Fatalf("deliveries = %+v err=%v", items, err)
	}
	if strings.Contains(items[0].Content, "SENSITIVE_STACK_TRACE_LINE") {
		t.Fatalf("compact delivery leaked error details: %q", items[0].Content)
	}
	if !strings.Contains(items[0].Content, domain.NotificationURLMarker) {
		t.Fatalf("compact delivery missing URL marker: %q", items[0].Content)
	}
}
