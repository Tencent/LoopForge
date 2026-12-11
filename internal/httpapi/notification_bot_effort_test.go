package httpapi

import (
	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"agentflow/internal/repo"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// A Bot can pin the reasoning effort of its model. The level belongs to a
// concrete model, is checked on save and resets when the model changes.
func TestNotificationBotReasoningEffort(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.PutUser(domain.User{LoginName: "owner"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := s.UserByLoginName("owner")
	if err = s.PutProject(domain.Project{ID: "effort-project", Name: "Effort", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	d := &deps{repo: s, authClient: auth.NewClient(auth.Config{SessionSecret: "effort-test-secret"})}
	svc := notification.New(s)
	svc.Provider = &botAPIProvider{}
	h := &notificationHandlers{deps: d, service: svc}
	g := gin.New()
	g.POST("/bots", h.bots)
	g.PUT("/bots/:id", h.bot)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		token, err := d.authClient.SignUser(&auth.User{ID: owner.ID, LoginName: owner.LoginName, AuthTime: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req.WithContext(context.Background()))
		return rec
	}
	if rsp := request("POST", "/bots", `{"projectId":"effort-project","name":"Bot","botId":"wecom","secret":"s","enabled":true,"effort":"high"}`); rsp.Code != 400 {
		t.Fatalf("effort without a concrete model: %d %s", rsp.Code, rsp.Body.String())
	}
	rsp := request("POST", "/bots", `{"projectId":"effort-project","name":"Bot","botId":"wecom","secret":"s","enabled":true,"model":"codex:custom-model","effort":" High "}`)
	if rsp.Code != 200 {
		t.Fatalf("create: %d %s", rsp.Code, rsp.Body.String())
	}
	bots, _ := s.NotificationBots("effort-project")
	if len(bots) != 1 || bots[0].Effort != "high" {
		t.Fatalf("effort not saved: %+v", bots)
	}
	id := bots[0].ID
	if rsp = request("PUT", "/bots/"+id, `{"name":"Bot","botId":"wecom","enabled":true,"model":"codex:custom-model","effort":"ultra"}`); rsp.Code != 400 || !strings.Contains(rsp.Body.String(), "ultra") {
		t.Fatalf("unsupported level accepted: %d %s", rsp.Code, rsp.Body.String())
	}
	// Saving other fields keeps the level.
	if rsp = request("PUT", "/bots/"+id, `{"name":"Renamed","botId":"wecom","enabled":true}`); rsp.Code != 200 {
		t.Fatal(rsp.Body.String())
	}
	if bot, _ := s.NotificationBot(id); bot.Effort != "high" {
		t.Fatalf("rename dropped the effort: %+v", bot)
	}
	// A different model without a level starts at its default.
	if rsp = request("PUT", "/bots/"+id, `{"name":"Bot","botId":"wecom","enabled":true,"model":"codex:other-model"}`); rsp.Code != 200 {
		t.Fatal(rsp.Body.String())
	}
	if bot, _ := s.NotificationBot(id); bot.Model != "codex:other-model" || bot.Effort != "" {
		t.Fatalf("model change kept the old effort: %+v", bot)
	}
	if rsp = request("PUT", "/bots/"+id, `{"name":"Bot","botId":"wecom","enabled":true,"model":"codex:other-model","effort":""}`); rsp.Code != 200 {
		t.Fatal(rsp.Body.String())
	}
	// A level saved by someone whose catalog lists it is kept when another
	// maintainer saves other fields, even if their catalog lacks it.
	stored, _ := s.NotificationBot(id)
	stored.Effort = "ultra"
	if err := s.SaveNotificationBot(stored, ""); err != nil {
		t.Fatal(err)
	}
	if rsp = request("PUT", "/bots/"+id, `{"name":"Renamed again","botId":"wecom","enabled":true,"model":"codex:other-model"}`); rsp.Code != 200 {
		t.Fatalf("unchanged level revalidated: %d %s", rsp.Code, rsp.Body.String())
	}
	if bot, _ := s.NotificationBot(id); bot.Effort != "ultra" {
		t.Fatalf("unchanged level dropped: %+v", bot)
	}
	stored.Model = "legacy-model"
	if err := s.SaveNotificationBot(stored, ""); err != nil {
		t.Fatal(err)
	}
	rsp = request("PUT", "/bots/"+id, `{"name":"Renamed","botId":"wecom","enabled":true,"model":"codebuddy:legacy-model"}`)
	if rsp.Code != 200 {
		t.Fatal(rsp.Body.String())
	}
	if bot, _ := s.NotificationBot(id); bot.Effort != stored.Effort {
		t.Fatal("qualifying the saved model reset its effort")
	}
	// Default model aliases take no level, the same way calls resolve them.
	for _, model := range []string{"default", "codebuddy:default-model", "codebuddy:default", "codex:default"} {
		body := `{"name":"Bot","botId":"wecom","enabled":true,"model":"` + model + `","effort":"high"}`
		if rsp = request("PUT", "/bots/"+id, body); rsp.Code != 400 {
			t.Fatalf("%s accepted a level: %d %s", model, rsp.Code, rsp.Body.String())
		}
	}
}

// A stored level the caller's model no longer offers falls back to the
// model default instead of failing the reply or report.
func TestFeatureModelEffortFallsBackToDefault(t *testing.T) {
	user := domain.User{ID: 7}
	ctx := context.Background()
	if got := featureModelEffort(ctx, user, "codex:custom-model", "high"); got != "high" {
		t.Fatalf("supported level dropped: %q", got)
	}
	if got := featureModelEffort(ctx, user, "codex:custom-model", "ultra"); got != "" {
		t.Fatalf("unsupported level kept: %q", got)
	}
	if got := featureModelEffort(ctx, user, "codex:custom-model", ""); got != "" {
		t.Fatalf("empty level changed: %q", got)
	}
}
