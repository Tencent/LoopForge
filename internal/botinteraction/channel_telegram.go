package botinteraction

import (
	"agentflow/internal/domain"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	telegramDefaultBase   = "https://api.telegram.org"
	telegramPollTimeoutS  = 25
	telegramMaxResponse   = 2 << 20
	telegramMaxTextRunes  = 4000
	telegramMaxCallback   = 64
	telegramUserAgent     = "LoopForge-Telegram/1.0"
	telegramPollErrorBase = 2 * time.Second
)

// telegramChannel connects to the Telegram Bot API using HTTPS long polling
// (`getUpdates`), requiring no public webhook domain or inbound port.
type telegramChannel struct {
	svc      *Service
	base     string
	http     *http.Client
	pollHTTP *http.Client
}

func newTelegramChannel(svc ...*Service) *telegramChannel {
	var parent *Service
	if len(svc) > 0 {
		parent = svc[0]
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("AGENTFLOW_TELEGRAM_API_BASE")), "/")
	if base == "" {
		base = telegramDefaultBase
	}
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &telegramChannel{
		svc:      parent,
		base:     base,
		http:     &http.Client{Timeout: sendTimeout, CheckRedirect: noRedirect},
		pollHTTP: &http.Client{Timeout: 40 * time.Second, CheckRedirect: noRedirect},
	}
}

func (t *telegramChannel) Kind() string { return ChannelTelegram }

func sanitizeTelegramError(err error, secret string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
	}
	return truncate(msg, 240)
}

func telegramBotIDFromToken(secret string) (int64, bool) {
	prefix, rest, ok := strings.Cut(strings.TrimSpace(secret), ":")
	if !ok || prefix == "" || strings.TrimSpace(rest) == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(prefix, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// TelegramBotIDFromSecret extracts the numeric Telegram bot ID prefix from a
// BotFather token (`123456789:ABC...`).
func TelegramBotIDFromSecret(secret string) string {
	if id, ok := telegramBotIDFromToken(secret); ok {
		return strconv.FormatInt(id, 10)
	}
	return ""
}

type telegramEnvelope struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

type telegramUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type telegramChat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type telegramEntity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
}

type telegramMessage struct {
	MessageID       int64            `json:"message_id"`
	From            *telegramUser    `json:"from"`
	Chat            telegramChat     `json:"chat"`
	Text            string           `json:"text"`
	Caption         string           `json:"caption"`
	Entities        []telegramEntity `json:"entities"`
	ReplyToMessage  *telegramMessage `json:"reply_to_message"`
}

type telegramCallbackQuery struct {
	ID      string           `json:"id"`
	From    telegramUser     `json:"from"`
	Message *telegramMessage `json:"message"`
	Data    string           `json:"data"`
}

type telegramUpdate struct {
	UpdateID      int64                  `json:"update_id"`
	Message       *telegramMessage       `json:"message"`
	CallbackQuery *telegramCallbackQuery `json:"callback_query"`
}

func (t *telegramChannel) apiCall(ctx context.Context, client *http.Client, secret, method string, payload any) (int, telegramEnvelope, error) {
	token := strings.TrimSpace(secret)
	if token == "" {
		return 0, telegramEnvelope{}, errors.New("Telegram Bot Token 不能为空")
	}
	endpoint := t.base + "/bot" + token + "/" + method
	var body io.Reader
	httpMethod := http.MethodGet
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, telegramEnvelope{}, err
		}
		body = bytes.NewReader(raw)
		httpMethod = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, httpMethod, endpoint, body)
	if err != nil {
		return 0, telegramEnvelope{}, errors.New("Telegram 请求构造失败")
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", telegramUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0, telegramEnvelope{}, errors.New(sanitizeTelegramError(err, token))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, telegramMaxResponse))
	if err != nil {
		return resp.StatusCode, telegramEnvelope{}, err
	}
	var env telegramEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return resp.StatusCode, telegramEnvelope{}, fmt.Errorf("Telegram 响应格式异常（HTTP %d）", resp.StatusCode)
	}
	return resp.StatusCode, env, nil
}

func (t *telegramChannel) getMe(ctx context.Context, secret string) (telegramUser, error) {
	status, env, err := t.apiCall(ctx, t.http, secret, "getMe", nil)
	if err != nil {
		return telegramUser{}, errors.New("Telegram 接口暂不可用：" + err.Error())
	}
	if !env.OK {
		code := env.ErrorCode
		if code == 0 {
			code = status
		}
		if status == http.StatusUnauthorized || code == http.StatusUnauthorized {
			return telegramUser{}, errors.New("Telegram Bot Token 无效（401 Unauthorized）")
		}
		return telegramUser{}, fmt.Errorf("Telegram 校验失败（错误码 %d：%s）", code, truncate(env.Description, 120))
	}
	var user telegramUser
	if err := json.Unmarshal(env.Result, &user); err != nil || user.ID <= 0 || !user.IsBot {
		return telegramUser{}, errors.New("Telegram 返回的 Bot 信息无效")
	}
	return user, nil
}

// Verify checks the BotFather token using getMe and confirms any provided BotID matches.
func (t *telegramChannel) Verify(ctx context.Context, bot domain.NotificationBot, cred Credential) (Verification, error) {
	me, err := t.getMe(ctx, cred.Secret)
	if err != nil {
		return Verification{}, err
	}
	idText := strconv.FormatInt(me.ID, 10)
	if trimmed := strings.TrimSpace(bot.BotID); trimmed != "" && trimmed != idText {
		return Verification{}, fmt.Errorf("Bot ID (%s) 与 Token 对应的 Bot ID (%s) 不一致", trimmed, idText)
	}
	name := strings.TrimSpace(me.FirstName)
	if me.Username != "" {
		name = "@" + me.Username
	}
	return Verification{
		TenantKey:  "tg:" + idText,
		TenantName: name,
	}, nil
}

// Connect starts the Telegram long-polling loop (`getUpdates`).
func (t *telegramChannel) Connect(ctx context.Context, bot domain.NotificationBot, cred Credential, sink InboundSink) (Conn, error) {
	me, err := t.getMe(ctx, cred.Secret)
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	conn := &telegramConn{
		channel:  t,
		bot:      bot,
		secret:   cred.Secret,
		me:       me,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go conn.pollLoop(runCtx, sink)
	return conn, nil
}

type telegramConn struct {
	channel   *telegramChannel
	bot       domain.NotificationBot
	secret    string
	me        telegramUser
	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once
}

func (c *telegramConn) Done() <-chan struct{} { return c.done }

func (c *telegramConn) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
	})
	<-c.done
	return nil
}

func (c *telegramConn) Reply(ctx context.Context, msg OutboundMessage) SendResult {
	return c.channel.deliverOutbound(ctx, c.bot, Credential{Secret: c.secret}, msg, msg.Route.MessageID)
}

func (c *telegramConn) pollLoop(ctx context.Context, sink InboundSink) {
	defer close(c.done)
	var offset int64
	backoff := telegramPollErrorBase
	for {
		if ctx.Err() != nil {
			return
		}
		payload := map[string]any{
			"timeout":         telegramPollTimeoutS,
			"allowed_updates": []string{"message", "callback_query"},
		}
		if offset > 0 {
			payload["offset"] = offset
		}
		status, env, err := c.channel.apiCall(ctx, c.channel.pollHTTP, c.secret, "getUpdates", payload)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if !sleepContext(ctx, backoff) {
				return
			}
			backoff = min(backoff*2, 15*time.Second)
			continue
		}
		if !env.OK {
			code := env.ErrorCode
			if code == 0 {
				code = status
			}
			// Invalid token or conflicting active poller: exit so the service supervisor handles reconnect cleanly.
			if code == http.StatusUnauthorized || code == http.StatusNotFound || code == http.StatusConflict {
				return
			}
			wait := backoff
			if env.Parameters.RetryAfter > 0 {
				wait = time.Duration(env.Parameters.RetryAfter) * time.Second
			}
			if !sleepContext(ctx, wait) {
				return
			}
			backoff = min(backoff*2, 15*time.Second)
			continue
		}
		backoff = telegramPollErrorBase
		var updates []telegramUpdate
		if err := json.Unmarshal(env.Result, &updates); err != nil {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}
		for _, upd := range updates {
			if ctx.Err() != nil {
				return
			}
			if upd.UpdateID >= offset {
				// Acknowledge previous updates only when processing succeeds; if persistence fails, retry from this update.
				if err := c.handleUpdate(ctx, upd, sink); err != nil {
					if !sleepContext(ctx, backoff) {
						return
					}
					break
				}
				offset = upd.UpdateID + 1
			}
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (c *telegramConn) handleUpdate(ctx context.Context, upd telegramUpdate, sink InboundSink) error {
	if upd.Message != nil {
		ev, ok := c.messageToEvent(upd.UpdateID, upd.Message)
		if !ok {
			return nil
		}
		_, err := sink(ctx, ev)
		return err
	}
	if upd.CallbackQuery != nil {
		return c.handleCallbackQuery(ctx, upd.UpdateID, upd.CallbackQuery, sink)
	}
	return nil
}

func telegramDisplayName(u *telegramUser) string {
	if u == nil {
		return ""
	}
	full := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if full != "" {
		return truncate(full, 120)
	}
	if u.Username != "" {
		return truncate("@"+u.Username, 120)
	}
	return strconv.FormatInt(u.ID, 10)
}

func telegramChatType(chat telegramChat) (string, bool) {
	switch chat.Type {
	case "private":
		return "single", true
	case "group", "supergroup":
		return "group", true
	default:
		return "", false
	}
}

func (c *telegramConn) messageToEvent(updateID int64, msg *telegramMessage) (InboundEvent, bool) {
	if msg == nil || msg.From == nil || msg.From.ID <= 0 || msg.From.IsBot {
		return InboundEvent{}, false
	}
	chatType, ok := telegramChatType(msg.Chat)
	if !ok {
		return InboundEvent{}, false
	}
	appID := strings.TrimSpace(c.bot.BotID)
	if appID == "" {
		appID = strconv.FormatInt(c.me.ID, 10)
	}
	ev := InboundEvent{
		Channel:    ChannelTelegram,
		AppID:      appID,
		TenantKey:  "tg:" + strconv.FormatInt(c.me.ID, 10),
		EventID:    strconv.FormatInt(updateID, 10),
		MessageID:  strconv.FormatInt(msg.Chat.ID, 10) + ":" + strconv.FormatInt(msg.MessageID, 10),
		SenderID:   strconv.FormatInt(msg.From.ID, 10),
		SenderName: telegramDisplayName(msg.From),
		ChatID:     strconv.FormatInt(msg.Chat.ID, 10),
		ChatType:   chatType,
		Route:      ReplyRoute{MessageID: strconv.FormatInt(msg.MessageID, 10)},
	}
	if msg.ReplyToMessage != nil && msg.ReplyToMessage.MessageID > 0 {
		ev.ParentID = strconv.FormatInt(msg.ReplyToMessage.MessageID, 10)
		if msg.ReplyToMessage.From != nil && msg.ReplyToMessage.From.ID == c.me.ID {
			ev.Mentioned = true
		}
	}
	rawText := msg.Text
	if rawText == "" && msg.Caption == "" {
		ev.MsgType = "unsupported"
		return ev, true
	}
	if rawText == "" {
		ev.MsgType = "unsupported"
		return ev, true
	}
	ev.MsgType = "text"
	text := strings.TrimSpace(rawText)
	if mention := "@" + strings.ToLower(c.me.Username); c.me.Username != "" {
		lower := strings.ToLower(text)
		if strings.Contains(lower, mention) {
			ev.Mentioned = true
			text = stripTelegramMention(text, c.me.Username)
		}
	}
	ev.Text = strings.TrimSpace(text)
	return ev, true
}

func stripTelegramMention(text, username string) string {
	if username == "" {
		return text
	}
	mention := "@" + strings.ToLower(username)
	// Strip exact case-insensitive @username tokens without mangling nearby punctuation.
	for {
		lower := strings.ToLower(text)
		idx := strings.Index(lower, mention)
		if idx < 0 {
			break
		}
		end := idx + len(mention)
		if end < len(text) {
			next := text[end]
			isWord := (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || (next >= '0' && next <= '9') || next == '_'
			if isWord {
				break
			}
		}
		text = strings.TrimSpace(text[:idx] + " " + text[end:])
	}
	return text
}

func (c *telegramConn) handleCallbackQuery(ctx context.Context, updateID int64, cq *telegramCallbackQuery, sink InboundSink) error {
	if cq == nil || cq.ID == "" {
		return nil
	}
	action, deliveryID, option, parsed := decodeTelegramCallbackData(cq.Data)
	cbLang := c.bot.BotLanguage()
	if !parsed || cq.From.ID <= 0 || cq.Message == nil {
		c.answerCallback(ctx, cq.ID, cbLang.Text("这张卡片已失效，请到平台查看", "This card has expired. Check the platform.", "Thẻ này đã hết hạn, vui lòng xem trên nền tảng."))
		return nil
	}
	chatType, ok := telegramChatType(cq.Message.Chat)
	if !ok {
		c.answerCallback(ctx, cq.ID, cbLang.Text("不支持在该会话中操作", "Actions are not supported in this chat.", "Không hỗ trợ thao tác trong hội thoại này."))
		return nil
	}
	if strings.HasPrefix(cq.Data, "c:") && c.channel.svc != nil && c.channel.svc.Store != nil {
		option = c.resolveClarifyRef(action, deliveryID, option, cq.Message.MessageID)
	}
	appID := strings.TrimSpace(c.bot.BotID)
	if appID == "" {
		appID = strconv.FormatInt(c.me.ID, 10)
	}
	chatID := strconv.FormatInt(cq.Message.Chat.ID, 10)
	msgID := strconv.FormatInt(cq.Message.MessageID, 10)
	ev := InboundEvent{
		Channel:    ChannelTelegram,
		AppID:      appID,
		TenantKey:  "tg:" + strconv.FormatInt(c.me.ID, 10),
		EventID:    strconv.FormatInt(updateID, 10),
		MessageID:  "cb:" + cq.ID,
		SenderID:   strconv.FormatInt(cq.From.ID, 10),
		SenderName: telegramDisplayName(&cq.From),
		ChatID:     chatID,
		ChatType:   chatType,
		Action:     action,
		DeliveryID: deliveryID,
		Option:     option,
		CardChatID: chatID,
		Route:      ReplyRoute{MessageID: msgID},
	}
	ack, err := sink(ctx, ev)
	if err != nil {
		c.answerCallback(ctx, cq.ID, cbLang.Text("暂时无法处理，请稍后再点一次", "Temporarily unable to process; try again shortly.", "Tạm thời chưa thể xử lý, vui lòng bấm lại sau."))
		return err
	}
	toast := strings.TrimSpace(ack.Toast)
	if toast == "" {
		toast = cbLang.Text("已收到", "Received", "Đã nhận")
	}
	c.answerCallback(ctx, cq.ID, truncateRunes(toast, 180))
	if ack.Card != nil {
		c.editCardDone(ctx, chatID, cq.Message.MessageID, ack.Card)
	}
	return nil
}

func (c *telegramConn) resolveClarifyRef(action, clarifyID, refPrefix string, msgID int64) string {
	store := c.channel.svc.Store
	if action == ClarifyActionYes || action == ClarifyActionNo {
		if sess, err := store.BotClarifySession(clarifyID); err == nil {
			for _, p := range sess.Pending {
				if p.ID == refPrefix || (refPrefix != "" && strings.HasPrefix(p.ID, refPrefix)) {
					return p.ID
				}
			}
		}
		return refPrefix
	}
	if post, ok := store.BotInteractionByPlatformMessage(c.bot.ID, strconv.FormatInt(msgID, 10)); ok && post.ID != "" {
		return post.ID
	}
	return refPrefix
}

func (c *telegramConn) answerCallback(ctx context.Context, callbackID, text string) {
	payload := map[string]any{"callback_query_id": callbackID}
	if text != "" {
		payload["text"] = text
	}
	_, _, _ = c.channel.apiCall(ctx, c.channel.http, c.secret, "answerCallbackQuery", payload)
}

func (c *telegramConn) editCardDone(ctx context.Context, chatID string, messageID int64, card *PushCard) {
	text, _ := formatTelegramCard(card)
	if text == "" {
		return
	}
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       truncateRunes(text, telegramMaxTextRunes),
		"reply_markup": map[string]any{
			"inline_keyboard": [][]any{},
		},
	}
	_, _, _ = c.channel.apiCall(ctx, c.channel.http, c.secret, "editMessageText", payload)
}

// Push sends a proactive notification or action card to a Telegram private chat or group.
func (t *telegramChannel) Push(ctx context.Context, bot domain.NotificationBot, cred Credential, msg OutboundMessage) SendResult {
	return t.deliverOutbound(ctx, bot, cred, msg, "")
}

func (t *telegramChannel) deliverOutbound(ctx context.Context, bot domain.NotificationBot, cred Credential, msg OutboundMessage, replyToMsgID string) SendResult {
	chatID := strings.TrimSpace(msg.ChatID)
	if chatID == "" {
		return SendResult{Outcome: Rejected, Code: "target_missing", SafeDetail: "缺少 Telegram 接收会话"}
	}
	text := msg.Text
	var replyMarkup map[string]any
	if msg.Card != nil {
		cardText, markup := formatTelegramCard(msg.Card)
		if cardText != "" {
			text = cardText
		}
		replyMarkup = markup
	}
	chunks := splitTelegramChunks(text, telegramMaxTextRunes)
	if len(chunks) == 0 {
		return SendResult{Outcome: Rejected, Code: "empty", SafeDetail: "发送内容为空"}
	}
	var lastMsgID string
	for i, chunk := range chunks {
		payload := map[string]any{
			"chat_id": chatID,
			"text":    chunk,
		}
		if i == 0 && replyToMsgID != "" {
			if mid, err := strconv.ParseInt(strings.TrimSpace(replyToMsgID), 10, 64); err == nil && mid > 0 {
				payload["reply_parameters"] = map[string]any{
					"message_id":                mid,
					"allow_sending_without_reply": true,
				}
			}
		}
		if i == len(chunks)-1 && replyMarkup != nil {
			payload["reply_markup"] = replyMarkup
		}
		status, env, err := t.apiCall(ctx, t.http, cred.Secret, "sendMessage", payload)
		if err != nil {
			return classifyTelegramTransport(err, lastMsgID != "")
		}
		if !env.OK {
			res := classifyTelegramAPIError(status, env)
			if i > 0 && res.Outcome == NotDelivered {
				res.Outcome = Unknown
				res.SafeDetail = "分段消息部分送达，剩余片段发送未确认：" + res.SafeDetail
			}
			return res
		}
		var sent struct {
			MessageID int64 `json:"message_id"`
		}
		if err := json.Unmarshal(env.Result, &sent); err == nil && sent.MessageID > 0 {
			lastMsgID = strconv.FormatInt(sent.MessageID, 10)
		}
	}
	if lastMsgID == "" {
		return SendResult{Outcome: Unknown, Code: "unparsed", SafeDetail: "Telegram 发送响应缺少消息 ID，送达结果未知"}
	}
	return SendResult{Outcome: Delivered, PlatformMessageID: lastMsgID}
}

func classifyTelegramTransport(err error, sentAny bool) SendResult {
	detail := truncate(err.Error(), 120)
	if sentAny {
		return SendResult{Outcome: Unknown, Code: "network", SafeDetail: "Telegram 网络请求异常，部分内容送达未知：" + detail}
	}
	return SendResult{Outcome: NotDelivered, Code: "network", Retryable: true, SafeDetail: "Telegram 网络请求失败：" + detail}
}

func classifyTelegramAPIError(status int, env telegramEnvelope) SendResult {
	code := env.ErrorCode
	if code == 0 {
		code = status
	}
	codeStr := strconv.Itoa(code)
	desc := truncate(env.Description, 120)
	switch {
	case code == http.StatusTooManyRequests:
		return SendResult{Outcome: NotDelivered, Code: "429", Retryable: true, SafeDetail: "Telegram 限流，稍后重试（" + desc + "）"}
	case code >= 500:
		return SendResult{Outcome: NotDelivered, Code: codeStr, Retryable: true, SafeDetail: "Telegram 服务暂不可用（" + codeStr + "）"}
	case code == http.StatusUnauthorized:
		return SendResult{Outcome: Rejected, Code: "401", SafeDetail: "Telegram Bot Token 无效，请重新验证凭据"}
	case code == http.StatusForbidden:
		return SendResult{Outcome: Rejected, Code: "403", SafeDetail: "Telegram 拒绝发送：用户未启动对话、已屏蔽 Bot 或 Bot 不在群中（" + desc + "）"}
	default:
		return SendResult{Outcome: Rejected, Code: codeStr, SafeDetail: "Telegram 拒绝发送（" + codeStr + "：" + desc + "）"}
	}
}

var (
	tgDeliveryEncode = map[string]string{
		"approve": "ap",
		"retry":   "rt",
		"reject":  "rj",
		"pass":    "ps",
		"resume":  "rs",
		"decline": "dc",
	}
	tgDraftEncode = map[string]string{
		DraftActionConfirm:      "wc",
		DraftActionConfirmStart: "ws",
		DraftActionCancel:       "wx",
	}
	tgClarifyEncode = map[string]string{
		ClarifyActionNext:      "cn",
		ClarifyActionEnd:       "ce",
		ClarifyActionSave:      "cs",
		ClarifyActionSaveStart: "ca",
		ClarifyActionYes:       "cy",
		ClarifyActionNo:        "co",
	}
	tgActionDecode = map[string]string{
		"ap": "approve",
		"rt": "retry",
		"rj": "reject",
		"ps": "pass",
		"rs": "resume",
		"dc": "decline",
		"wc": DraftActionConfirm,
		"ws": DraftActionConfirmStart,
		"wx": DraftActionCancel,
		"cn": ClarifyActionNext,
		"ce": ClarifyActionEnd,
		"cs": ClarifyActionSave,
		"ca": ClarifyActionSaveStart,
		"cy": ClarifyActionYes,
		"co": ClarifyActionNo,
	}
)

func encodeTelegramCallbackData(c *PushCard, act PushCardAction) string {
	switch {
	case c.ClarifyID != "":
		code, ok := tgClarifyEncode[act.Key]
		if !ok {
			return ""
		}
		prefix := "c:" + code + ":" + c.ClarifyID
		if len(prefix) > telegramMaxCallback {
			return ""
		}
		if act.Ref == "" {
			return prefix
		}
		avail := telegramMaxCallback - len(prefix) - 1
		if avail <= 0 {
			return prefix
		}
		ref := act.Ref
		if len(ref) > avail {
			ref = ref[:avail]
		}
		return prefix + ":" + ref
	case c.DraftID != "":
		code, ok := tgDraftEncode[act.Key]
		if !ok {
			return ""
		}
		data := "w:" + code + ":" + c.DraftID
		if len(data) <= telegramMaxCallback {
			return data
		}
		return ""
	case c.DeliveryID != "":
		code, ok := tgDeliveryEncode[act.Key]
		if !ok {
			return ""
		}
		plain := "d:" + code + ":" + c.DeliveryID
		if len(plain) <= telegramMaxCallback {
			return plain
		}
		// Delivery IDs created by hexSHA256 are 64 hex chars; pack 32 raw bytes in Base64URL (49 bytes total).
		if len(c.DeliveryID) == 64 {
			if raw, err := hex.DecodeString(c.DeliveryID); err == nil && len(raw) == 32 {
				packed := "dh:" + code + ":" + base64.RawURLEncoding.EncodeToString(raw)
				if len(packed) <= telegramMaxCallback {
					return packed
				}
			}
		}
		return ""
	default:
		return ""
	}
}

func decodeTelegramCallbackData(data string) (action, targetID, option string, ok bool) {
	parts := strings.SplitN(data, ":", 4)
	if len(parts) < 3 {
		return "", "", "", false
	}
	kind, code := parts[0], parts[1]
	act, exists := tgActionDecode[code]
	if !exists {
		return "", "", "", false
	}
	switch kind {
	case "d", "w":
		if parts[2] == "" {
			return "", "", "", false
		}
		return act, parts[2], "", true
	case "dh":
		raw, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil || len(raw) != 32 {
			return "", "", "", false
		}
		return act, hex.EncodeToString(raw), "", true
	case "c":
		if parts[2] == "" {
			return "", "", "", false
		}
		opt := ""
		if len(parts) == 4 {
			opt = parts[3]
		}
		return act, parts[2], opt, true
	default:
		return "", "", "", false
	}
}

func formatTelegramCard(c *PushCard) (string, map[string]any) {
	if c == nil {
		return "", nil
	}
	sep := c.Language.Text("：", ": ", ": ")
	lines := []string{c.headerTitle()}
	if c.Body != "" {
		lines = append(lines, c.Body)
	}
	if c.Reason != "" {
		lines = append(lines, c.Language.Text("原因：", "Reason: ", "Nguyên nhân: ")+c.Reason)
	}
	if c.Required != "" {
		lines = append(lines, c.requiredLabel()+sep+c.Required)
	}
	for _, row := range c.Rows {
		lines = append(lines, row[0]+sep+row[1])
	}
	if c.Hint != "" {
		lines = append(lines, c.Hint)
	}
	if c.Status != "" {
		lines = append(lines, c.Language.Text("状态：", "Status: ", "Trạng thái: ")+c.Status)
	}
	if c.DetailsURL != "" {
		label := c.DetailsLabel
		if label == "" {
			label = c.Language.Text("查看详情", "View details", "Xem chi tiết")
		}
		lines = append(lines, label+sep+c.DetailsURL)
	}
	text := strings.Join(lines, "\n")

	rows := [][]map[string]any{}
	cur := []map[string]any{}
	for _, act := range c.Actions {
		if act.Key == "answer" {
			continue
		}
		cb := encodeTelegramCallbackData(c, act)
		if cb == "" {
			continue
		}
		cur = append(cur, map[string]any{"text": act.Text, "callback_data": cb})
		if len(cur) == 2 {
			rows = append(rows, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	if telegramPublicButtonURL(c.DetailsURL) {
		label := c.DetailsLabel
		if label == "" {
			label = c.Language.Text("查看详情", "View details", "Xem chi tiết")
		}
		rows = append(rows, []map[string]any{{"text": label, "url": c.DetailsURL}})
	}
	if len(rows) == 0 {
		return text, nil
	}
	return text, map[string]any{"inline_keyboard": rows}
}

func telegramPublicButtonURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return false
	}
	return true
}

func splitTelegramChunks(text string, maxRunes int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxRunes <= 0 || utf8.RuneCountInString(text) <= maxRunes {
		return []string{text}
	}
	runes := []rune(text)
	var out []string
	for len(runes) > 0 {
		if len(runes) <= maxRunes {
			out = append(out, strings.TrimSpace(string(runes)))
			break
		}
		cut := maxRunes
		for i := maxRunes - 1; i > maxRunes/2; i-- {
			if runes[i] == '\n' {
				cut = i
				break
			}
		}
		part := strings.TrimSpace(string(runes[:cut]))
		if part != "" {
			out = append(out, part)
		}
		runes = runes[cut:]
		for len(runes) > 0 && runes[0] == '\n' {
			runes = runes[1:]
		}
	}
	return out
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxRunes])
}
