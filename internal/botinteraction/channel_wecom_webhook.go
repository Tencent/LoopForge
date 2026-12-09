package botinteraction

import (
	"agentflow/internal/domain"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// WeCom group webhook (消息推送) limits: Markdown content up to 4096 bytes,
// text content up to 2048 bytes.
const (
	wecomWebhookMarkdownLimit = 4096
	wecomWebhookTextLimit     = 2048
)

var (
	wecomWebhookKeyPattern = regexp.MustCompile(`^[A-Za-z0-9-]{16,128}$`)
	errWeComWebhookURL     = errors.New("请填写企业微信群机器人的 Webhook 地址（https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…）或其中的 key")
)

// WeComWebhookKey extracts the key from a WeCom group webhook address, or
// accepts the bare key. Only the key is stored: requests always go to the
// official host, so the secret can never point the platform elsewhere.
func WeComWebhookKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if strings.Contains(key, "://") {
		u, err := url.Parse(key)
		if err != nil || u.Scheme != "https" || u.Host != "qyapi.weixin.qq.com" || u.Path != "/cgi-bin/webhook/send" {
			return "", errWeComWebhookURL
		}
		key = u.Query().Get("key")
	}
	if !wecomWebhookKeyPattern.MatchString(key) {
		return "", errWeComWebhookURL
	}
	return key, nil
}

// wecomWebhookChannel sends notifications to the group a WeCom group webhook
// belongs to. Unlike the AI Bot, it can remind members, but it receives
// nothing, so it never connects.
type wecomWebhookChannel struct {
	api  string
	http *http.Client
}

func newWeComWebhookChannel() *wecomWebhookChannel {
	return &wecomWebhookChannel{api: "https://qyapi.weixin.qq.com", http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (w *wecomWebhookChannel) Kind() string { return ChannelWeComWebhook }

// Verify checks the address format only: any real request would post a
// message into the group.
func (w *wecomWebhookChannel) Verify(_ context.Context, _ domain.NotificationBot, cred Credential) (Verification, error) {
	_, err := WeComWebhookKey(cred.Secret)
	return Verification{}, err
}

func (w *wecomWebhookChannel) Connect(context.Context, domain.NotificationBot, Credential, InboundSink) (Conn, error) {
	return nil, ErrChannelNotReady
}

// Push posts one message. The webhook has no idempotency key: an unknown
// outcome is never retried automatically.
func (w *wecomWebhookChannel) Push(ctx context.Context, _ domain.NotificationBot, cred Credential, msg OutboundMessage) SendResult {
	key, err := WeComWebhookKey(cred.Secret)
	if err != nil {
		return SendResult{Outcome: Rejected, Code: "credential_invalid", SafeDetail: "Webhook 地址无效，请重新填写"}
	}
	raw, _ := json.Marshal(wecomWebhookBody(msg))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.api+"/cgi-bin/webhook/send?key="+url.QueryEscape(key), bytes.NewReader(raw))
	if err != nil {
		return SendResult{Outcome: NotDelivered, Code: "request", SafeDetail: "企业微信 Webhook 请求无法构造"}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.http.Do(req)
	if err != nil {
		var op *net.OpError
		var dns *net.DNSError
		if (errors.As(err, &op) && op.Op == "dial") || errors.As(err, &dns) {
			return SendResult{Outcome: NotDelivered, Code: "dial_failed", Retryable: true, SafeDetail: "无法连接企业微信"}
		}
		return SendResult{Outcome: Unknown, Code: "transport", SafeDetail: "企业微信 Webhook 未返回结果，送达结果未知"}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	return classifyWeComWebhook(resp.StatusCode, data)
}

// wecomWebhookBody builds the message. Markdown reminds userids through
// <@userid>; phone numbers and @all only work as text mentions, so a
// reminder that needs them is sent as text.
func wecomWebhookBody(msg OutboundMessage) map[string]any {
	m := msg.Mentions
	if len(m.Mobiles) == 0 && !m.All {
		content := msg.Markdown
		if content == "" {
			content = msg.Text
		}
		line := ""
		for _, id := range m.UserIDs {
			line += "<@" + id + ">"
		}
		if line != "" {
			content = truncateUTF8(content, wecomWebhookMarkdownLimit-len(line)-1) + "\n" + line
		} else {
			content = truncateUTF8(content, wecomWebhookMarkdownLimit)
		}
		return map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": content}}
	}
	text := map[string]any{"content": truncateUTF8(msg.Text, wecomWebhookTextLimit)}
	users := append([]string(nil), m.UserIDs...)
	if m.All {
		users = append(users, "@all")
	}
	if len(users) > 0 {
		text["mentioned_list"] = users
	}
	if len(m.Mobiles) > 0 {
		text["mentioned_mobile_list"] = m.Mobiles
	}
	return map[string]any{"msgtype": "text", "text": text}
}

func classifyWeComWebhook(status int, data []byte) SendResult {
	var out struct {
		Code *int   `json:"errcode"`
		Msg  string `json:"errmsg"`
	}
	_ = json.Unmarshal(data, &out)
	switch {
	case status == http.StatusTooManyRequests:
		return SendResult{Outcome: NotDelivered, Code: "429", Retryable: true, SafeDetail: "企业微信限流，稍后重试"}
	case status >= 500:
		return SendResult{Outcome: Unknown, Code: strconv.Itoa(status), SafeDetail: "企业微信返回服务端错误，送达结果未知"}
	case status != http.StatusOK:
		return SendResult{Outcome: Rejected, Code: strconv.Itoa(status), SafeDetail: "企业微信拒绝了这次发送（HTTP " + strconv.Itoa(status) + "）"}
	case out.Code == nil:
		return SendResult{Outcome: Unknown, Code: "unparsed", SafeDetail: "企业微信 Webhook 响应无法识别，送达结果未知"}
	}
	switch code := *out.Code; code {
	case 0:
		return SendResult{Outcome: Delivered}
	case 45009:
		return SendResult{Outcome: NotDelivered, Code: "45009", Retryable: true, SafeDetail: "超过企业微信群机器人发送频率（每分钟 20 条），稍后重试"}
	case 93000:
		return SendResult{Outcome: Rejected, Code: "credential_invalid", SafeDetail: "Webhook 地址无效或机器人已被移出群聊，请重新填写"}
	case -1:
		return SendResult{Outcome: Unknown, Code: "-1", SafeDetail: "企业微信系统繁忙，送达结果未知"}
	default:
		return SendResult{Outcome: Rejected, Code: strconv.Itoa(code), SafeDetail: "企业微信拒绝了这次发送（" + strconv.Itoa(code) + "）"}
	}
}

// truncateUTF8 cuts s to at most n bytes on a rune boundary, marking the cut.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const mark = "…"
	cut := n - len(mark)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:max(cut, 0)] + mark
}
