package httpapi

import (
	"agentflow/internal/botinteraction"
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"agentflow/internal/repo"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type webhookAPIChannel struct {
	sent []botinteraction.OutboundMessage
}

func (f *webhookAPIChannel) Kind() string { return domain.BotChannelWeComWebhook }
func (f *webhookAPIChannel) Verify(_ context.Context, _ domain.NotificationBot, cred botinteraction.Credential) (botinteraction.Verification, error) {
	_, err := botinteraction.WeComWebhookKey(cred.Secret)
	return botinteraction.Verification{}, err
}
func (f *webhookAPIChannel) Connect(context.Context, domain.NotificationBot, botinteraction.Credential, botinteraction.InboundSink) (botinteraction.Conn, error) {
	return nil, errors.New("not used")
}
func (f *webhookAPIChannel) Push(_ context.Context, _ domain.NotificationBot, _ botinteraction.Credential, msg botinteraction.OutboundMessage) botinteraction.SendResult {
	f.sent = append(f.sent, msg)
	return botinteraction.SendResult{Outcome: botinteraction.Delivered}
}

func TestWeComWebhookBotAPI(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.PutProject(domain.Project{ID: "p", Name: "测试项目"}); err != nil {
		t.Fatal(err)
	}
	svc := notification.New(s)
	fake := &webhookAPIChannel{}
	svc.Interactions.RegisterChannel(fake)
	h := &notificationHandlers{deps: &deps{repo: s}, service: svc}
	g := gin.New()
	g.POST("/bots", h.bots)
	g.PUT("/bots/:id", h.bot)
	g.POST("/bots/:id/test", h.test)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req)
		return rec
	}
	const key = "693a91f6-7a0c-4bc4-97a0-0ec2b1fa5aaa"
	url := "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + key
	for _, body := range []string{
		`{"projectId":"p","name":"群","channel":"wecom_webhook","secret":"https://attacker.example/send?key=` + key + `","enabled":true}`,
		`{"projectId":"p","name":"群","channel":"wecom_webhook","secret":"` + url + `","enabled":true,"interactionEnabled":true}`,
		`{"projectId":"p","name":"群","channel":"wecom_webhook","secret":"` + url + `","enabled":true,"mentions":{"userIds":["<bad>"]}}`,
	} {
		if rsp := request("POST", "/bots", body); rsp.Code != 400 {
			t.Fatalf("accepted %s: %d %s", body, rsp.Code, rsp.Body.String())
		}
	}
	if rsp := request("POST", "/bots", `{"projectId":"p","name":"Bot","botId":"wecom","secret":"s","enabled":true,"mentions":{"userIds":["zhangsan"]}}`); rsp.Code != 400 {
		t.Fatalf("AI Bot accepted mentions: %d", rsp.Code)
	}
	rsp := request("POST", "/bots", `{"projectId":"p","name":"群","channel":"wecom_webhook","botId":"ignored","secret":"`+url+`","enabled":true,"mentions":{"userIds":["zhangsan"],"mobiles":["13800001111"],"events":["failed"]}}`)
	if rsp.Code != 200 || strings.Contains(rsp.Body.String(), key) {
		t.Fatalf("create: %d %s", rsp.Code, rsp.Body.String())
	}
	var bot domain.NotificationBot
	_ = json.Unmarshal(rsp.Body.Bytes(), &bot)
	if !strings.HasPrefix(bot.BotID, "webhook-") || bot.TenantState != "" || bot.Target == nil || bot.Target.ID != "webhook" || bot.Health != "ready" ||
		bot.Mentions == nil || bot.Mentions.UserIDs[0] != "zhangsan" || bot.Mentions.Mobiles[0] != "13800001111" {
		t.Fatalf("created = %+v", bot)
	}
	if secret, _ := s.BotCredential(bot.ID); secret != key {
		t.Fatalf("stored secret = %q, want the bare key", secret)
	}
	// A new address keeps the identity; omitted mentions stay, an empty object clears them.
	other := "0b1c2d3e-4f5a-6b7c-8d9e-0f1a2b3c4d5e"
	rsp = request("PUT", "/bots/"+bot.ID, `{"name":"群","channel":"wecom_webhook","secret":"`+other+`","enabled":true}`)
	var updated domain.NotificationBot
	_ = json.Unmarshal(rsp.Body.Bytes(), &updated)
	if rsp.Code != 200 || updated.BotID != bot.BotID || updated.Mentions == nil {
		t.Fatalf("update: %d %+v", rsp.Code, updated)
	}
	if rsp = request("POST", "/bots/"+bot.ID+"/test", ""); rsp.Code != 200 || !strings.Contains(rsp.Body.String(), "Webhook 所在群聊") {
		t.Fatalf("test: %d %s", rsp.Code, rsp.Body.String())
	}
	if len(fake.sent) != 1 || fake.sent[0].Mentions.Mobiles[0] != "13800001111" {
		t.Fatalf("test message = %+v", fake.sent)
	}
	rsp = request("PUT", "/bots/"+bot.ID, `{"name":"群","enabled":true,"mentions":{}}`)
	var cleared domain.NotificationBot
	_ = json.Unmarshal(rsp.Body.Bytes(), &cleared)
	if rsp.Code != 200 || cleared.Mentions != nil || cleared.Channel != domain.BotChannelWeComWebhook {
		t.Fatalf("clear mentions: %d %+v", rsp.Code, cleared)
	}
}
