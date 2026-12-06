package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTelegramCreateDerivesBotIDAndAutoLocksTenant(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/bot987654321:tok-abc/getMe" {
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":987654321,"is_bot":true,"first_name":"LF Bot","username":"lf_notify_bot"}}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
	}))
	defer srv.Close()
	t.Setenv("AGENTFLOW_TELEGRAM_API_BASE", srv.URL)

	f := cvBNewHTTPFixture(t)
	nh := &notificationHandlers{deps: &deps{repo: f.s, engine: f.e}, service: notification.New(f.s)}

	rec := cvBDirectHandlerRequest(t, f, http.MethodPost, "/api/notification-bots", map[string]any{
		"projectId":          "platform",
		"name":               "Telegram Notify",
		"channel":            "telegram",
		"botId":              "",
		"secret":             "987654321:tok-abc",
		"enabled":            true,
		"interactionEnabled": true,
	}, nh.bots, nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("create telegram bot status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created domain.NotificationBot
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Channel != domain.BotChannelTelegram || created.BotID != "987654321" {
		t.Fatalf("unexpected bot identity: %+v", created)
	}
	if created.TenantState != domain.BotTenantLocked || created.TenantKey != "tg:987654321" || created.TenantName != "@lf_notify_bot" {
		t.Fatalf("expected auto-locked tenant for Telegram, got: %+v", created)
	}
	if created.Health != "ready" {
		t.Fatalf("expected health=ready, got %q", created.Health)
	}

	tenantRec := cvBDirectHandlerRequest(t, f, http.MethodGet, "/api/notification-bots/"+created.ID+"/tenant", nil, nh.tenant, map[string]string{"id": created.ID}, true)
	if tenantRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for Telegram /tenant endpoint, got %d (%s)", tenantRec.Code, tenantRec.Body.String())
	}
}
