package notification

import (
	"agentflow/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestBotRunnerReportDeliveryContextAndFallback(t *testing.T) {
	svc, _, bot, run := serviceFixture(t)
	calls := 0
	svc.GenerateReport = func(_ context.Context, execution ReportExecution, _ string, _ string) (domain.AINotificationContent, error) {
		calls++
		if execution.Run.ID != run.ID || execution.Bot.ID != bot.ID || execution.Bot.ProjectID != run.ExecutionContext.ProjectID {
			t.Fatal("delivery lost authoritative channel context")
		}
		return domain.AINotificationContent{Body: "report"}, nil
	}
	request := domain.NotificationReportRequest{Binding: domain.NotificationBinding{BotID: bot.ID, Scope: "run", ContentMode: "ai", Events: []string{"succeeded"}}}
	raw, _ := json.Marshal(request)
	item := domain.NotificationDelivery{ID: "report-item", BotID: bot.ID, ProjectID: bot.ProjectID, RunID: run.ID, ReportModel: "codex:fixture-model", ReportRequest: string(raw)}
	if err := svc.generateReport(t.Context(), &item); err != nil || item.ReportState != "generated" || calls != 1 {
		t.Fatalf("item=%+v calls=%d err=%v", item, calls, err)
	}
	other := bot
	other.ID = "other-bot"
	other.BotID = "other-app"
	if err := svc.Store.SaveNotificationBot(other, "other-test-secret"); err != nil {
		t.Fatal(err)
	}
	request.Binding.BotID = other.ID
	raw, _ = json.Marshal(request)
	item.ReportRequest = string(raw)
	item.ReportState = ""
	if err := svc.generateReport(t.Context(), &item); err != nil || item.ReportState != "fallback" || calls != 1 {
		t.Fatalf("mismatched delivery=%+v calls=%d err=%v", item, calls, err)
	}
	request.Binding.BotID = bot.ID
	raw, _ = json.Marshal(request)
	item.ReportRequest = string(raw)
	item.ProjectID = "another-project"
	item.ReportState = ""
	if err := svc.generateReport(t.Context(), &item); err != nil || item.ReportState != "fallback" || calls != 1 {
		t.Fatalf("cross-project delivery=%+v calls=%d err=%v", item, calls, err)
	}
	after, _ := svc.Store.RunState(run.ID)
	if after.Status != run.Status {
		t.Fatal("report generation reran or changed LOOP")
	}
}

func TestBotReportDisabledDuringGenerationDoesNotSendFallback(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprint(fallback), func(t *testing.T) {
			svc, provider, bot, run := serviceFixture(t)
			svc.Store.DB.Where("run_id = ?", run.ID).Delete(&domain.NotificationDelivery{})
			run.WorkflowSnapshot.Notifications = []domain.NotificationBinding{{BotID: bot.ID, Scope: "run", Events: []string{"succeeded"}, ContentMode: "ai"}}
			run.Status = "succeeded"
			run.Nodes["n"].Status = "succeeded"
			run.Events = []domain.RunEvent{{ID: "complete", Type: "run.succeeded", Timestamp: time.Now().UTC()}}
			if err := svc.Store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			svc.GenerateReport = func(context.Context, ReportExecution, string, string) (domain.AINotificationContent, error) {
				current, _ := svc.Store.NotificationBot(bot.ID)
				current.Enabled = false
				if err := svc.Store.SaveNotificationBot(current, ""); err != nil {
					t.Fatal(err)
				}
				if fallback {
					return domain.AINotificationContent{}, errors.New("unavailable")
				}
				return domain.AINotificationContent{Body: "obsolete report"}, nil
			}
			if _, err := svc.ProcessOne(t.Context()); err != nil {
				t.Fatal(err)
			}
			items, _ := svc.Store.NotificationDeliveries(bot.ProjectID)
			if provider.sent != 0 || len(items) != 1 || items[0].Status != "send_unknown" {
				t.Fatalf("sent=%d items=%+v", provider.sent, items)
			}
		})
	}
}

func TestBotReportDestinationRevokedBeforeSend(t *testing.T) {
	for _, change := range []string{"disable", "target"} {
		t.Run(change, func(t *testing.T) {
			svc, provider, bot, run := serviceFixture(t)
			svc.Store.DB.Where("run_id = ?", run.ID).Delete(&domain.NotificationDelivery{})
			run.WorkflowSnapshot.Notifications = []domain.NotificationBinding{{BotID: bot.ID, Scope: "run", Events: []string{"succeeded"}, ContentMode: "ai"}}
			run.Status = "succeeded"
			run.Nodes["n"].Status = "succeeded"
			run.Events = []domain.RunEvent{{ID: "complete", Type: "run.succeeded", Timestamp: time.Now().UTC()}}
			if err := svc.Store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			svc.GenerateReport = func(context.Context, ReportExecution, string, string) (domain.AINotificationContent, error) {
				return domain.AINotificationContent{Body: "report"}, nil
			}
			provider.onSessions = func() {
				current, _ := svc.Store.NotificationBot(bot.ID)
				if change == "disable" {
					current.Enabled = false
				} else {
					current.Target = &domain.BotChat{ID: "new-target", Type: "group"}
				}
				if err := svc.Store.SaveNotificationBot(current, ""); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := svc.ProcessOne(t.Context()); err != nil {
				t.Fatal(err)
			}
			if provider.sent != 0 {
				t.Fatalf("sent to a revoked destination: %d", provider.sent)
			}
		})
	}
}
