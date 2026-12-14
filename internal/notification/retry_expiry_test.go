package notification

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// A manager's retry restarts the 24h validity window: an old failure is
// resent, while a delivery that nobody retried still expires.
func TestRetryRestartsDeliveryValidityWindow(t *testing.T) {
	old := time.Now().UTC().Add(-25 * time.Hour)
	seed := func(t *testing.T, svc *Service, bot domain.NotificationBot, id, status string) domain.NotificationDelivery {
		t.Helper()
		item := domain.NotificationDelivery{
			ID: id, ProjectID: bot.ProjectID, BotID: bot.ID, EventType: "failed",
			TargetID: bot.Target.ID, TargetName: bot.Target.Name, TargetType: bot.Target.Type,
			Content: "hello", ContentSource: "template", Status: status,
			CreatedAt: old, NextAttemptAt: old,
		}
		if err := svc.Store.CreateNotificationDelivery(item); err != nil {
			t.Fatal(err)
		}
		return item
	}
	status := func(t *testing.T, svc *Service, projectID, id string) domain.NotificationDelivery {
		t.Helper()
		items, err := svc.Store.NotificationDeliveries(projectID)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range items {
			if got.ID == id {
				return got
			}
		}
		t.Fatalf("delivery %s missing", id)
		return domain.NotificationDelivery{}
	}

	t.Run("retried old failure is sent", func(t *testing.T) {
		svc, provider, bot, _ := serviceFixture(t)
		item := seed(t, svc, bot, "old-failed", "failed")
		if err := svc.Store.RetryNotification(item.ProjectID, item.ID); err != nil {
			t.Fatal(err)
		}
		if processed, err := svc.ProcessOne(context.Background()); err != nil || !processed {
			t.Fatalf("processed %v err %v", processed, err)
		}
		got := status(t, svc, item.ProjectID, item.ID)
		if provider.sent != 1 || got.Status != "sent" {
			t.Fatalf("retried delivery not sent: sent=%d status=%q detail=%q", provider.sent, got.Status, got.LastError)
		}
		if got.RequeuedAt == nil || got.CreatedAt.After(old.Add(time.Minute)) {
			t.Fatalf("retry must keep createdAt and record requeuedAt: %+v", got)
		}
	})

	t.Run("old pending delivery without a retry still expires", func(t *testing.T) {
		svc, provider, bot, _ := serviceFixture(t)
		item := seed(t, svc, bot, "old-pending", "pending")
		if _, err := svc.ProcessOne(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := status(t, svc, item.ProjectID, item.ID); provider.sent != 0 || got.Status != "expired" {
			t.Fatalf("stale delivery sent=%d status=%q", provider.sent, got.Status)
		}
	})
}
