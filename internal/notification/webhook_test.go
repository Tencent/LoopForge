package notification

import (
	"agentflow/internal/botinteraction"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"context"
	"errors"
	"strings"
	"testing"
)

// webhookFixture: a WeCom group webhook that reminds zhangsan on failures
// only. No member binding or enterprise confirmation exists.
func webhookFixture(t *testing.T) (*Service, *fakePushChannel, domain.NotificationBot) {
	t.Helper()
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	store.PutUser(domain.User{ID: 42, LoginName: "owner"})
	store.PutProject(domain.Project{ID: "p", OwnerID: 42})
	svc := New(store)
	svc.PublicURL = "https://platform.example"
	fake := &fakePushChannel{kind: domain.BotChannelWeComWebhook}
	svc.Interactions.RegisterChannel(fake)
	target := domain.WeComWebhookTarget()
	bot := domain.NotificationBot{ID: "cfg-webhook", ProjectID: "p", OwnerID: 42, Name: "研发群", Channel: domain.BotChannelWeComWebhook, BotID: "webhook-1", Enabled: true, Target: &target,
		Mentions: &domain.BotMentions{UserIDs: []string{"zhangsan"}, Events: []string{"failed"}}}
	if err = store.SaveNotificationBot(bot, "key"); err != nil {
		t.Fatal(err)
	}
	bot, _ = store.NotificationBot(bot.ID)
	return svc, fake, bot
}

func TestWebhookDeliversMarkdownAndRemindsOnSelectedEvents(t *testing.T) {
	svc, fake, bot := webhookFixture(t)
	if bot.TenantState != "" || bot.Target == nil || bot.Target.ID != "webhook" {
		t.Fatalf("stored webhook = %+v", bot)
	}
	targets, err := svc.Sessions(context.Background(), bot)
	if err != nil || len(targets) != 1 || targets[0].Type != "group" {
		t.Fatalf("targets = %+v %v", targets, err)
	}
	putPushRun(t, svc, bot, "run.succeeded", "node.failed")
	drain(t, svc)
	got := deliveries(t, svc)
	for _, ev := range []string{"succeeded", "failed"} {
		if got[ev].Status != "sent" {
			t.Fatalf("%s = %+v", ev, got[ev])
		}
	}
	if len(fake.sent) != 2 {
		t.Fatalf("pushes = %d", len(fake.sent))
	}
	for _, msg := range fake.sent {
		failed := msg.InteractionID == got["failed"].ID
		if msg.ChatType != "group" || msg.Card != nil || msg.Markdown == "" {
			t.Fatalf("message = %+v", msg)
		}
		if failed && (!strings.HasPrefix(msg.Markdown, "### ") || strings.HasPrefix(msg.Text, "#")) {
			t.Fatalf("failed node message lost its Markdown: %+v", msg)
		}
		if reminded := strings.Join(msg.Mentions.UserIDs, ","); failed != (reminded == "zhangsan") {
			t.Fatalf("failed=%t reminded %q", failed, reminded)
		}
	}
}

func TestWebhookTestMessageCarriesTheReminder(t *testing.T) {
	svc, fake, bot := webhookFixture(t)
	target, err := svc.SendWebhookTest(context.Background(), bot)
	if err != nil || target.ID != "webhook" {
		t.Fatalf("test = %+v %v", target, err)
	}
	if msg := fake.sent[0]; strings.Join(msg.Mentions.UserIDs, ",") != "zhangsan" || !strings.HasPrefix(msg.Markdown, "### 平台通知测试") {
		t.Fatalf("test message = %+v", msg)
	}
	items, _ := svc.Store.NotificationDeliveries("p")
	if len(items) != 1 || items[0].EventType != "test" || items[0].Status != "sent" {
		t.Fatalf("test delivery = %+v", items)
	}
	fake.results = []botinteraction.SendResult{{Outcome: botinteraction.Rejected, Code: "credential_invalid", SafeDetail: "Webhook 地址无效"}}
	var failed *PushTargetError
	if _, err := svc.SendWebhookTest(context.Background(), bot); !errors.As(err, &failed) || failed.Error() != "Webhook 地址无效" {
		t.Fatalf("rejected test = %v", err)
	}
	bot.Enabled = false
	if _, err := svc.SendWebhookTest(context.Background(), bot); err == nil {
		t.Fatal("disabled webhook sent a test")
	}
}
