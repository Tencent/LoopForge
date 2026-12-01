package botinteraction

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"context"
	"testing"
	"time"
)

func TestBotRunnerCleanupDoesNotDelayConnections(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	bot := domain.NotificationBot{ID: "retention-channel", ProjectID: "platform", BotID: "fixture", Enabled: true, InteractionEnabled: true}
	if err := store.SaveNotificationBot(bot, "fixture-secret"); err != nil {
		t.Fatal(err)
	}
	id, err := store.StartBotNativeSession(repo.BotNativeSession{UserID: 1, Engine: "codex", RequestedSessionID: "session-123", StorageScope: "assistant-cli-home"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.FinishBotNativeSession(id, "native-123", "completed"); err != nil {
		t.Fatal(err)
	}
	if err := store.DB.Table("bot_native_sessions").Where("id = ?", id).Update("finished_at", time.Now().Add(-100*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	svc := New(store)
	svc.ChannelKind = func(domain.NotificationBot) string { return "fake" }
	fake := newFakeChannel()
	svc.RegisterChannel(fake)
	entered := make(chan struct{})
	svc.NativeLogs = func(ctx context.Context, _ []repo.BotNativeCleanup) []repo.BotNativeCleanupResult {
		close(entered)
		<-ctx.Done()
		return nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	svc.Start(ctx)
	defer func() {
		cancel()
		select {
		case <-svc.Done:
		case <-time.After(time.Second):
			t.Error("service did not stop")
		}
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("retention did not start")
	}
	select {
	case <-fake.conns:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("slow retention blocked channel reconciliation")
	}
}
