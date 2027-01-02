package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type weComGroupsProvider struct {
	chats []domain.BotChat
	sent  []string
	fail  bool
}

func (p *weComGroupsProvider) Sessions(context.Context, string, string) ([]domain.BotChat, error) {
	return p.chats, nil
}

func (p *weComGroupsProvider) Send(_ context.Context, _, _, id, _ string) error {
	if p.fail {
		return errors.New("试发失败")
	}
	p.sent = append(p.sent, id)
	return nil
}

func TestWeComGroupLinkRequiresSuccessfulTrial(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	f := cvBNewHTTPFixture(t)
	legacy := domain.BotChat{ID: "legacy", Name: "原接收群", Type: "group"}
	bot := domain.NotificationBot{
		ID: "wecom-groups", BotID: "wecom-app", ProjectID: "platform", OwnerID: f.user.ID,
		Name: "Bot", Enabled: true, Target: &legacy, SecretConfigured: true,
	}
	if err := f.s.SaveNotificationBot(bot, "test-secret"); err != nil {
		t.Fatal(err)
	}
	svc := notification.New(f.s)
	provider := &weComGroupsProvider{chats: []domain.BotChat{
		legacy, {ID: "A", Name: "日报群", Type: "group"},
		{ID: "B", Name: "发布群", Type: "group"}, {ID: "private", Name: "单聊", Type: "single"},
	}}
	svc.Provider = provider
	h := &notificationHandlers{deps: &deps{repo: f.s}, service: svc}
	router := gin.New()
	router.POST("/bots/:id/targets/verify", h.verifyTarget)
	router.DELETE("/bots/:id/targets", h.removeWeComGroup)
	path := "/bots/" + bot.ID + "/targets"
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	verify := func(id string, want int) {
		t.Helper()
		rec := request(http.MethodPost, path+"/verify", `{"targetId":"`+id+`"}`)
		if rec.Code != want {
			t.Fatalf("verify %q got %d, want %d: %s", id, rec.Code, want, rec.Body.String())
		}
	}
	verify("private", http.StatusConflict)
	verify("missing", http.StatusConflict)
	verify("A", http.StatusOK)
	provider.fail = true
	verify("B", http.StatusBadGateway)
	stored, err := f.s.NotificationBot(bot.ID)
	if err != nil || stored.NotificationTarget("B") != nil {
		t.Fatalf("failed trial stored B: %+v, %v", stored, err)
	}
	provider.fail = false
	verify("B", http.StatusOK)
	verify("A", http.StatusOK)
	stored, err = f.s.NotificationBot(bot.ID)
	if err != nil || len(stored.GroupTargets) != 2 || stored.NotificationTarget("A") == nil ||
		stored.NotificationTarget("B") == nil || stored.NotificationTarget("").ID != legacy.ID ||
		!slices.Equal(provider.sent, []string{"A", "B", "A"}) {
		t.Fatalf("incorrect recipients or trials: %+v, sent=%v, %v", stored, provider.sent, err)
	}

	rec := request(http.MethodDelete, path+"?targetId=A", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unlink: %d %s", rec.Code, rec.Body.String())
	}
	stored, err = f.s.NotificationBot(bot.ID)
	if err != nil || stored.NotificationTarget("A") != nil || stored.NotificationTarget("B") == nil ||
		stored.NotificationTarget("").ID != legacy.ID {
		t.Fatalf("unlink changed another target: %+v, %v", stored, err)
	}
}
