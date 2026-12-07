package botinteraction

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeTelegramAPI struct {
	mu          sync.Mutex
	token       string
	botUser     telegramUser
	updates     []telegramUpdate
	sent        []map[string]any
	answered    []map[string]any
	edited      []map[string]any
	nextMsgID   int64
	unauthorized bool
}

func newFakeTelegramServer(t *testing.T, f *fakeTelegramAPI) *httptest.Server {
	t.Helper()
	if f.nextMsgID == 0 {
		f.nextMsgID = 100
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		expectedPrefix := "/bot" + f.token + "/"
		if !strings.HasPrefix(r.URL.Path, expectedPrefix) || f.unauthorized {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		method := strings.TrimPrefix(r.URL.Path, expectedPrefix)
		bodyBytes, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(bodyBytes) > 0 {
			_ = json.Unmarshal(bodyBytes, &body)
		}
		switch method {
		case "getMe":
			res, _ := json.Marshal(f.botUser)
			_, _ = w.Write([]byte(`{"ok":true,"result":` + string(res) + `}`))
		case "getUpdates":
			var offset int64
			if v, ok := body["offset"].(float64); ok {
				offset = int64(v)
			}
			f.mu.Lock()
			var batch []telegramUpdate
			for _, u := range f.updates {
				if u.UpdateID >= offset {
					batch = append(batch, u)
				}
			}
			f.mu.Unlock()
			res, _ := json.Marshal(batch)
			_, _ = w.Write([]byte(`{"ok":true,"result":` + string(res) + `}`))
		case "sendMessage":
			f.mu.Lock()
			f.nextMsgID++
			mid := f.nextMsgID
			f.sent = append(f.sent, body)
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":` + jsonNumber(mid) + `}}`))
		case "answerCallbackQuery":
			f.mu.Lock()
			f.answered = append(f.answered, body)
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		case "editMessageText":
			f.mu.Lock()
			f.edited = append(f.edited, body)
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
		}
	}))
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestTelegramVerifySuccessAndFailure(t *testing.T) {
	fake := &fakeTelegramAPI{
		token: "123456:secret-xyz",
		botUser: telegramUser{
			ID:        123456,
			IsBot:     true,
			FirstName: "LoopForge Bot",
			Username:  "loopforge_test_bot",
		},
	}
	srv := newFakeTelegramServer(t, fake)
	defer srv.Close()

	ch := newTelegramChannel()
	ch.base = srv.URL

	v, err := ch.Verify(context.Background(), domain.NotificationBot{Channel: ChannelTelegram, BotID: "123456"}, Credential{Secret: "123456:secret-xyz"})
	if err != nil {
		t.Fatalf("Verify valid: %v", err)
	}
	if v.TenantKey != "tg:123456" || v.TenantName != "@loopforge_test_bot" {
		t.Fatalf("unexpected verification: %+v", v)
	}

	if _, err := ch.Verify(context.Background(), domain.NotificationBot{Channel: ChannelTelegram, BotID: "999999"}, Credential{Secret: "123456:secret-xyz"}); err == nil {
		t.Fatal("expected Bot ID mismatch error")
	}

	_, err = ch.Verify(context.Background(), domain.NotificationBot{Channel: ChannelTelegram}, Credential{Secret: "bad-secret-value"})
	if err == nil {
		t.Fatal("expected invalid token error")
	}
	if strings.Contains(err.Error(), "bad-secret-value") {
		t.Fatalf("error leaked secret: %v", err)
	}
}

func TestTelegramConnectInboundPrivateAndGroup(t *testing.T) {
	fake := &fakeTelegramAPI{
		token: "123456:secret-xyz",
		botUser: telegramUser{
			ID:        123456,
			IsBot:     true,
			FirstName: "LoopForge",
			Username:  "lf_bot",
		},
	}
	srv := newFakeTelegramServer(t, fake)
	defer srv.Close()

	ch := newTelegramChannel()
	ch.base = srv.URL
	bot := domain.NotificationBot{ID: "cfg-tg", Channel: ChannelTelegram, BotID: "123456"}

	var mu sync.Mutex
	var received []InboundEvent
	evCh := make(chan InboundEvent, 10)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := ch.Connect(ctx, bot, Credential{Secret: "123456:secret-xyz"}, func(_ context.Context, ev InboundEvent) (InboundAck, error) {
		mu.Lock()
		received = append(received, ev)
		mu.Unlock()
		evCh <- ev
		return InboundAck{Accepted: true, InteractionID: "int-1"}, nil
	})
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer conn.Close()

	fake.mu.Lock()
	fake.updates = []telegramUpdate{
		{
			UpdateID: 10,
			Message: &telegramMessage{
				MessageID: 501,
				From:      &telegramUser{ID: 777, FirstName: "Minh", LastName: "Nguyen"},
				Chat:      telegramChat{ID: 777, Type: "private"},
				Text:      "  tạo issue mới  ",
			},
		},
		{
			UpdateID: 11,
			Message: &telegramMessage{
				MessageID: 601,
				From:      &telegramUser{ID: 888, Username: "dev_group"},
				Chat:      telegramChat{ID: -1001, Type: "supergroup", Title: "Dev"},
				Text:      "@LF_BOT kiểm tra build",
			},
		},
		{
			UpdateID: 12,
			Message: &telegramMessage{
				MessageID: 602,
				From:      &telegramUser{ID: 888, Username: "dev_group"},
				Chat:      telegramChat{ID: -1001, Type: "supergroup", Title: "Dev"},
				Text:      "tin nhắn không nhắc bot",
			},
		},
	}
	fake.mu.Unlock()

	var got []InboundEvent
	deadline := time.After(3 * time.Second)
	for len(got) < 3 {
		select {
		case ev := <-evCh:
			got = append(got, ev)
		case <-deadline:
			t.Fatalf("timed out waiting for inbound events, got %d", len(got))
		}
	}

	if got[0].ChatType != "single" || got[0].SenderID != "777" || got[0].SenderName != "Minh Nguyen" || got[0].Text != "tạo issue mới" || got[0].TenantKey != "tg:123456" {
		t.Fatalf("private event = %+v", got[0])
	}
	if got[1].ChatType != "group" || !got[1].Mentioned || got[1].Text != "kiểm tra build" || got[1].ChatID != "-1001" {
		t.Fatalf("group mention event = %+v", got[1])
	}
	if got[2].ChatType != "group" || got[2].Mentioned {
		t.Fatalf("unmentioned group event should have Mentioned=false: %+v", got[2])
	}

	res := conn.Reply(context.Background(), OutboundMessage{
		ChatID:   "777",
		ChatType: "single",
		Text:     "Đã nhận yêu cầu",
		Route:    ReplyRoute{MessageID: "501"},
	})
	if res.Outcome != Delivered || res.PlatformMessageID == "" {
		t.Fatalf("Reply = %+v", res)
	}
	fake.mu.Lock()
	lastSent := fake.sent[len(fake.sent)-1]
	fake.mu.Unlock()
	rp, ok := lastSent["reply_parameters"].(map[string]any)
	if !ok || rp["message_id"] != float64(501) {
		t.Fatalf("reply_parameters missing/invalid: %+v", lastSent)
	}
}

func TestTelegramPushCardAndCallbackAction(t *testing.T) {
	fake := &fakeTelegramAPI{
		token: "123456:secret-xyz",
		botUser: telegramUser{
			ID:        123456,
			IsBot:     true,
			FirstName: "LoopForge",
			Username:  "lf_bot",
		},
	}
	srv := newFakeTelegramServer(t, fake)
	defer srv.Close()

	ch := newTelegramChannel()
	ch.base = srv.URL
	bot := domain.NotificationBot{ID: "cfg-tg", Channel: ChannelTelegram, BotID: "123456"}

	// Real deliveries from NotificationsRepo use 64-char hex SHA-256 IDs.
	sum := sha256.Sum256([]byte("run-1:node-approve:attempt-1"))
	deliveryID := hex.EncodeToString(sum[:])

	card := &PushCard{
		DeliveryID: deliveryID,
		Tag:        "待人工确认",
		Title:      "PAT-1",
		Reason:     "Cần phê duyệt bước triển khai",
		Rows:       [][2]string{{"节点", "Phê duyệt"}, {"LOOP", "Feature"}},
		DetailsURL: "https://loopforge.example.com/runs/r-1",
		Actions: []PushCardAction{
			{Key: "approve", Text: "通过"},
			{Key: "reject", Text: "返工", Danger: true},
		},
	}

	res := ch.Push(context.Background(), bot, Credential{Secret: "123456:secret-xyz"}, OutboundMessage{
		ChatID:   "777",
		ChatType: "single",
		Card:     card,
	})
	if res.Outcome != Delivered || res.PlatformMessageID == "" {
		t.Fatalf("Push card failed: %+v", res)
	}

	fake.mu.Lock()
	sent := fake.sent[0]
	fake.mu.Unlock()
	markup, _ := sent["reply_markup"].(map[string]any)
	kbRows, _ := markup["inline_keyboard"].([]any)
	if len(kbRows) != 2 {
		t.Fatalf("expected 2 inline keyboard rows (actions + url), got %+v", kbRows)
	}
	actionRow, _ := kbRows[0].([]any)
	approveBtn, _ := actionRow[0].(map[string]any)
	cbData, _ := approveBtn["callback_data"].(string)
	if cbData == "" || len(cbData) > telegramMaxCallback {
		t.Fatalf("invalid callback_data %q (len=%d)", cbData, len(cbData))
	}

	cbEvents := make(chan InboundEvent, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn, err := ch.Connect(ctx, bot, Credential{Secret: "123456:secret-xyz"}, func(_ context.Context, ev InboundEvent) (InboundAck, error) {
		cbEvents <- ev
		doneCard := *card
		doneCard.Done("已提交「通过」")
		return InboundAck{Accepted: true, Toast: "已收到", Card: &doneCard}, nil
	})
	if err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer conn.Close()

	fake.mu.Lock()
	fake.updates = []telegramUpdate{{
		UpdateID: 20,
		CallbackQuery: &telegramCallbackQuery{
			ID:   "cbq-1",
			From: telegramUser{ID: 777, FirstName: "Minh"},
			Data: cbData,
			Message: &telegramMessage{
				MessageID: 101,
				Chat:      telegramChat{ID: 777, Type: "private"},
			},
		},
	}}
	fake.mu.Unlock()

	select {
	case ev := <-cbEvents:
		if ev.Action != "approve" || ev.DeliveryID != deliveryID || ev.SenderID != "777" {
			t.Fatalf("callback event mismatch: %+v (want delivery %s)", ev, deliveryID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for callback_query")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		fake.mu.Lock()
		nAns, nEdit := len(fake.answered), len(fake.edited)
		fake.mu.Unlock()
		if nAns > 0 && nEdit > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.answered) == 0 || fake.answered[0]["callback_query_id"] != "cbq-1" {
		t.Fatalf("answerCallbackQuery not called cleanly: %+v", fake.answered)
	}
	if len(fake.edited) == 0 || !strings.Contains(fake.edited[0]["text"].(string), "已提交「通过」") {
		t.Fatalf("editMessageText did not update card state: %+v", fake.edited)
	}
}

func TestTelegramCardLocalizationVietnameseAndEnglish(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lang     locale.Language
		wantTag  string
		wantBtn  string
		wantMore string
	}{
		{name: "vi", lang: locale.Vietnamese, wantTag: "Chờ phê duyệt thủ công", wantBtn: "Phê duyệt", wantMore: "Xem chi tiết"},
		{name: "en", lang: locale.English, wantTag: "Awaiting approval", wantBtn: "Approve", wantMore: "View details"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			card := &PushCard{
				DeliveryID: "0123456789abcdef0123456789abcdef",
				Tag:        tc.wantTag,
				Title:      "PromptAtlas",
				Reason:     "Build passed",
				Rows: [][2]string{
					{tc.lang.Text("需求", "Requirement", "Yêu cầu"), "Demo"},
					{tc.lang.Text("节点", "Step", "Bước"), "Review"},
					{"LOOP", "Feature"},
				},
				DetailsURL: "https://loopforge.example.com/runs/r-1",
				Language:   tc.lang,
				Actions: []PushCardAction{
					{Key: "approve", Text: localizedPushCardActionText("approve", "通过", tc.lang)},
					{Key: "reject", Text: localizedPushCardActionText("reject", "退回上一步", tc.lang), Danger: true},
				},
			}
			text, markup := formatTelegramCard(card)
			if locale.ContainsHan(text) {
				t.Fatalf("formatted telegram card still contains Hanzi (%s): %s", tc.name, text)
			}
			if locale.ContainsHan(card.PlainText()) {
				t.Fatalf("card plain text still contains Hanzi (%s): %s", tc.name, card.PlainText())
			}
			kb, _ := markup["inline_keyboard"].([][]map[string]any)
			if len(kb) < 2 {
				t.Fatalf("expected inline keyboard rows, got %+v", markup)
			}
			if got, _ := kb[0][0]["text"].(string); got != tc.wantBtn {
				t.Fatalf("button[0][0].text = %q, want %q", got, tc.wantBtn)
			}
			if got, _ := kb[len(kb)-1][0]["text"].(string); got != tc.wantMore {
				t.Fatalf("details button = %q, want %q", got, tc.wantMore)
			}
			for _, row := range kb {
				for _, btn := range row {
					if label, _ := btn["text"].(string); locale.ContainsHan(label) {
						t.Fatalf("telegram button label contains Hanzi (%s): %q", tc.name, label)
					}
				}
			}
		})
	}
}
