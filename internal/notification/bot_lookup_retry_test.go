package notification

import (
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Fail one read of the bot configuration. The WeCom session refresh also
// reads the row in a health-update transaction, which must still succeed.
func failBotLookupOnce(t *testing.T, svc *Service, at int) {
	t.Helper()
	reads := 0
	err := svc.Store.DB.Callback().Query().Before("gorm:query").Register("test:fail_bot_lookup", func(tx *gorm.DB) {
		_, inTransaction := tx.Statement.ConnPool.(gorm.TxCommitter)
		if tx.Statement.Table == "notification_bots" && !inTransaction {
			reads++
			if reads == at {
				tx.AddError(errors.New("temporary database read error"))
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBotLookupFailureRetriesBeforeSend(t *testing.T) {
	for _, channel := range []string{domain.BotChannelWeCom, domain.BotChannelFeishu} {
		t.Run(channel, func(t *testing.T) {
			var svc *Service
			var sends func() int
			event := "waiting"
			if channel == domain.BotChannelWeCom {
				service, provider, _, _ := serviceFixture(t)
				svc = service
				sends = func() int { return provider.sent }
			} else {
				service, sender, bot := pushFixture(t, channel)
				svc = service
				bot = verifyTarget(t, svc, bot)
				putPushRun(t, svc, bot, "run.succeeded")
				sends = sender.count
				event = "succeeded"
			}
			initial := sends()
			failBotLookupOnce(t, svc, 2)
			drain(t, svc)
			item := deliveries(t, svc)[event]
			if got := sends() - initial; got != 0 || item.Status != "pending" || item.SendStartedAtUS != 0 {
				t.Fatalf("after failed lookup: sends=%d status=%q started=%d", got, item.Status, item.SendStartedAtUS)
			}
			forceDue(t, svc, item.ID)
			drain(t, svc)
			if got, status := sends()-initial, deliveries(t, svc)[event].Status; got != 1 || status != "sent" {
				t.Fatalf("after recovery: sends=%d status=%q", got, status)
			}
		})
	}
}

func TestInitialBotLookupFailureIsRetryable(t *testing.T) {
	svc, provider, _, _ := serviceFixture(t)
	failBotLookupOnce(t, svc, 1)
	drain(t, svc)
	item := deliveries(t, svc)["waiting"]
	if provider.sent != 0 || item.Status != "pending" {
		t.Fatalf("after failed lookup: sends=%d status=%q", provider.sent, item.Status)
	}
	forceDue(t, svc, item.ID)
	drain(t, svc)
	if provider.sent != 1 || deliveries(t, svc)["waiting"].Status != "sent" {
		t.Fatal("notification did not recover after the initial lookup failed")
	}
}

func TestBotLookupFailurePreservesInterruptedDingTalkPush(t *testing.T) {
	svc, sender, bot := pushFixture(t, domain.BotChannelDingTalk)
	bot = verifyTarget(t, svc, bot)
	putPushRun(t, svc, bot, "run.succeeded")
	item, err := svc.Store.ClaimNotification(time.Now().UTC(), "interrupted")
	if err != nil || item == nil {
		t.Fatal(item, err)
	}
	begun, _, _, err := svc.Store.BeginNotificationPush(*item)
	if err != nil {
		t.Fatal(err)
	}
	expireLease(t, svc, item.ID)
	initial := sender.count()
	failBotLookupOnce(t, svc, 2)
	drain(t, svc)
	got := deliveries(t, svc)["succeeded"]
	if got.SendStartedAtUS != begun.SendStartedAtUS || got.SendKey != begun.SendKey {
		t.Fatal("lost evidence of the previous send")
	}
	forceDue(t, svc, item.ID)
	drain(t, svc)
	if got := deliveries(t, svc)["succeeded"]; got.Status != "send_unknown" || sender.count() != initial {
		t.Fatalf("interrupted send after lookup recovery: status=%q pushes=%d", got.Status, sender.count()-initial)
	}
}

func TestBotLookupDetectsTargetChangeBeforeSend(t *testing.T) {
	svc, provider, bot, _ := serviceFixture(t)
	provider.onSessions = func() {
		bot.Target = &domain.BotChat{ID: "replacement", Type: "group"}
		if err := svc.Store.SaveNotificationBot(bot, ""); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, svc)
	if got := deliveries(t, svc)["waiting"]; got.Status != "expired" || provider.sent != 0 {
		t.Fatalf("after target change: status=%q sends=%d", got.Status, provider.sent)
	}
}
