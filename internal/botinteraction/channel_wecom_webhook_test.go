package botinteraction

import (
	"agentflow/internal/domain"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testWebhookKey = "693a91f6-7a0c-4bc4-97a0-0ec2b1fa5aaa"

func TestWeComWebhookKeyOnlyAcceptsTheOfficialEndpoint(t *testing.T) {
	for _, raw := range []string{testWebhookKey, " https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + testWebhookKey + " "} {
		if key, err := WeComWebhookKey(raw); err != nil || key != testWebhookKey {
			t.Errorf("%q = %q %v", raw, key, err)
		}
	}
	for _, raw := range []string{
		"",
		"short",
		"http://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + testWebhookKey,
		"https://attacker.example/cgi-bin/webhook/send?key=" + testWebhookKey,
		"https://qyapi.weixin.qq.com/cgi-bin/other?key=" + testWebhookKey,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=bad/key&x=1",
	} {
		if _, err := WeComWebhookKey(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestWeComWebhookBodyRemindsMembers(t *testing.T) {
	markdown := wecomWebhookBody(OutboundMessage{Text: "失败", Markdown: "### 失败\n**节点**"})
	if markdown["msgtype"] != "markdown" || markdown["markdown"].(map[string]string)["content"] != "### 失败\n**节点**" {
		t.Fatalf("plain markdown = %+v", markdown)
	}
	users := wecomWebhookBody(OutboundMessage{Text: "失败", Markdown: "### 失败", Mentions: domain.BotMentions{UserIDs: []string{"zhangsan", "lisi"}}})
	if got := users["markdown"].(map[string]string)["content"]; got != "### 失败\n<@zhangsan><@lisi>" {
		t.Fatalf("userid reminder = %q", got)
	}
	text := wecomWebhookBody(OutboundMessage{Text: "失败", Markdown: "### 失败", Mentions: domain.BotMentions{UserIDs: []string{"zhangsan"}, Mobiles: []string{"13800001111"}, All: true}})
	body := text["text"].(map[string]any)
	if text["msgtype"] != "text" || body["content"] != "失败" ||
		strings.Join(body["mentioned_list"].([]string), ",") != "zhangsan,@all" ||
		strings.Join(body["mentioned_mobile_list"].([]string), ",") != "13800001111" {
		t.Fatalf("text reminder = %+v", text)
	}
	long := strings.Repeat("长", 3000)
	cut := wecomWebhookBody(OutboundMessage{Text: long, Markdown: long, Mentions: domain.BotMentions{UserIDs: []string{"zhangsan"}}})["markdown"].(map[string]string)["content"]
	if len(cut) > wecomWebhookMarkdownLimit || !strings.HasSuffix(cut, "…\n<@zhangsan>") {
		t.Fatalf("truncated markdown: %d bytes, tail %q", len(cut), cut[len(cut)-20:])
	}
	cutText := wecomWebhookBody(OutboundMessage{Text: long, Mentions: domain.BotMentions{All: true}})["text"].(map[string]any)["content"].(string)
	if len(cutText) > wecomWebhookTextLimit || !strings.HasSuffix(cutText, "…") {
		t.Fatalf("truncated text: %d bytes", len(cutText))
	}
}

func TestWeComWebhookPushClassifiesTheAnswer(t *testing.T) {
	var answer string
	var status int
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/webhook/send" || r.URL.Query().Get("key") != testWebhookKey || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	channel := &wecomWebhookChannel{api: server.URL, http: server.Client()}
	msg := OutboundMessage{Text: "完成", Markdown: "### 完成", Mentions: domain.BotMentions{UserIDs: []string{"zhangsan"}}}
	for _, tc := range []struct {
		status  int
		answer  string
		outcome SendOutcome
		code    string
	}{
		{200, `{"errcode":0,"errmsg":"ok"}`, Delivered, ""},
		{200, `{"errcode":45009,"errmsg":"api freq out of limit"}`, NotDelivered, "45009"},
		{200, `{"errcode":93000,"errmsg":"invalid webhook url"}`, Rejected, "credential_invalid"},
		{200, `{"errcode":40008}`, Rejected, "40008"},
		{200, `not json`, Unknown, "unparsed"},
		{502, ``, Unknown, "502"},
		{429, ``, NotDelivered, "429"},
	} {
		status, answer = tc.status, tc.answer
		res := channel.Push(context.Background(), domain.NotificationBot{}, Credential{Secret: testWebhookKey}, msg)
		if res.Outcome != tc.outcome || res.Code != tc.code || strings.Contains(res.SafeDetail, testWebhookKey) {
			t.Errorf("%d %s = %+v", tc.status, tc.answer, res)
		}
	}
	if got["msgtype"] != "markdown" || !strings.Contains(got["markdown"].(map[string]any)["content"].(string), "<@zhangsan>") {
		t.Fatalf("posted = %+v", got)
	}
	if res := channel.Push(context.Background(), domain.NotificationBot{}, Credential{Secret: "https://attacker.example/x"}, msg); res.Outcome != Rejected || res.Code != "credential_invalid" {
		t.Fatalf("foreign address = %+v", res)
	}
	if _, err := channel.Connect(context.Background(), domain.NotificationBot{}, Credential{}, nil); err != ErrChannelNotReady {
		t.Fatalf("webhook connected: %v", err)
	}
}
