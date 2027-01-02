package botinteraction

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNotificationCardShowsStructuredReasonAndRequiredAction(t *testing.T) {
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Name: "验收 LOOP"}, Nodes: map[string]*domain.NodeRun{"review": {Error: "generic runner failed", GateResult: &domain.GateResult{Reason: "缺少回滚方案，无法自动批准", ActionRequired: "请负责人补充回滚方案"}}}}
	item := domain.NotificationDelivery{ID: "delivery", NodeID: "review", SourceName: "方案审查", EventType: "waiting"}
	card := notificationCard(run, item, nil, "### 需要人工处理\n需求：未关联需求\nLOOP：验收 LOOP\n节点：方案审查\ngeneric runner failed")
	body := card["sub_title_text"].(string)
	if !strings.Contains(body, "缺少回滚方案") || !strings.Contains(body, "请负责人补充回滚方案") || strings.Contains(body, "generic") {
		t.Fatal(body)
	}
	if card["main_title"].(map[string]string)["desc"] != "节点：方案审查" {
		t.Fatal(card)
	}
	if len(card["horizontal_content_list"].([]map[string]string)) != 3 {
		t.Fatal(card)
	}
}

// Without a node reason the card falls back to the first content line that
// is not a header field; the LOOP line, and the SOP line of messages queued
// before the rename, are header fields.
func TestNotificationCardReasonSkipsLOOPAndLegacySOPLines(t *testing.T) {
	item := domain.NotificationDelivery{NodeID: "missing", EventType: "failed"}
	for _, label := range []string{"LOOP", "SOP"} {
		reason, _ := cardReason(domain.Run{}, item, "### 节点失败\n需求：登录优化\n"+label+"：交付\n节点：实现\n构建失败\n查看详情：https://p.example")
		if reason != "构建失败" {
			t.Fatalf("%s line: reason = %q", label, reason)
		}
	}
}

func TestNotificationCardEnglishIssueAndReason(t *testing.T) {
	content := "### Human approval needed\nRequirement: Verify updates\nLOOP: Deploy\nNode: Verify\nTests failed"
	if got := notificationCardIssue(content); got != "Verify updates" {
		t.Errorf("issue: %s", got)
	}
	if got, _ := cardReason(domain.Run{}, domain.NotificationDelivery{}, content); got != "Tests failed" {
		t.Errorf("reason: %s", got)
	}
}

func TestNotificationCardFailureAndLengthLimits(t *testing.T) {
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Name: "模拟失败"}, Nodes: map[string]*domain.NodeRun{"fail": {Error: "Run: exit status 1"}}}
	item := domain.NotificationDelivery{NodeID: "fail", EventType: "failed"}
	card := notificationCard(run, item, nil, "### 节点失败")
	if !strings.Contains(card["sub_title_text"].(string), "exit status 1") {
		t.Fatal(card)
	}
	run.Nodes["fail"].GateResult = &domain.GateResult{Reason: strings.Repeat("原因", 100), ActionRequired: strings.Repeat("补充", 100)}
	body := notificationCard(run, item, nil, "")["sub_title_text"].(string)
	if len([]rune(body)) > 112 || !strings.Contains(body, "待处理：") {
		t.Fatal(body)
	}
}

func TestLongCardKeepsContextAndEvidenceInCompanionMessage(t *testing.T) {
	reason := strings.Repeat("回滚验证未完成，当前不能自动批准。\n", 35)
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Name: "后端交付 LOOP"}, Nodes: map[string]*domain.NodeRun{"review": {GateResult: &domain.GateResult{Summary: "缺少回滚验证，需要负责人确认", Reason: reason, ActionRequired: "补充回滚演练结果", Findings: []domain.GateFinding{{Title: "回滚测试缺失", Evidence: "未找到 rollback-test.log"}}}}}}
	item := domain.NotificationDelivery{NodeID: "review", SourceName: "上线风险审查", EventType: "waiting"}
	content := "需求：DNS 消息去重与可靠投递优化"
	card := notificationCard(run, item, nil, content)
	if !strings.Contains(card["main_title"].(map[string]string)["title"], "DNS") || !strings.Contains(card["sub_title_text"].(string), "负责人确认") {
		t.Fatal(card)
	}
	detail := notificationCardDetails(run, item, content)
	if !strings.Contains(detail, reason) || !strings.Contains(detail, "rollback-test.log") || !strings.Contains(detail, "上线风险审查") {
		t.Fatal(detail)
	}
}

func TestLongDetailsPreserveRunLinkEvenAtMessageLimit(t *testing.T) {
	run := domain.Run{Nodes: map[string]*domain.NodeRun{"fail": {Error: strings.Repeat("完整失败原因。", 4000)}}}
	link := "https://loopforge-test.example.com/#/runs/run-test"
	text := notificationCardDetails(run, domain.NotificationDelivery{NodeID: "fail"}, "需求：模拟验收", link)
	if !strings.HasSuffix(text, "[查看运行详情]("+link+")") || len(text) > 16000 {
		t.Fatalf("missing or oversized link footer: %d", len(text))
	}
	if strings.Contains(notificationCardDetails(run, domain.NotificationDelivery{NodeID: "fail"}, "", "javascript:bad"), "javascript:") {
		t.Fatal("unsafe link")
	}
}

func TestNormalizeRealNestedTemplateCardCallback(t *testing.T) {
	body := json.RawMessage(`{"msgid":"click-real","aibotid":"external","chattype":"single","from":{"userid":"user"},"msgtype":"event","event":{"eventtype":"template_card_event","template_card_event":{"event_key":"retry","task_id":"delivery_abcdef123456"}}}`)
	f := Frame{Cmd: "aibot_event_callback", Body: body}
	f.Headers.RequestID = "original-request"
	item, kind, chat, ok := normalizeIncoming(domain.NotificationBot{ID: "bot", BotID: "external"}, f)
	if !ok || item.Action != "retry" || item.DeliveryID != "delivery" || item.CardTaskID != "delivery_abcdef123456" || kind != "single" || chat != "user" {
		t.Fatalf("%+v %s %s %t", item, kind, chat, ok)
	}
}

func TestPrivateCardCallbackResolvesExactTaskToFrozenRecipient(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// The inbound path reads the current configuration, so the Bot exists.
	bot := domain.NotificationBot{ID: "bot", BotID: "external", ProjectID: "project", OwnerID: 1, Enabled: true, InteractionEnabled: true}
	if err = store.SaveNotificationBot(bot, "s"); err != nil {
		t.Fatal(err)
	}
	delivery := domain.NotificationDelivery{ID: "delivery", BotID: bot.ID, ProjectID: bot.ProjectID, TargetID: "openid-recipient", TargetType: "single"}
	if err = store.DB.Create(&delivery).Error; err != nil {
		t.Fatal(err)
	}
	card := domain.BotInteraction{ID: repo.BotMessageID(bot.ID, "notification:"+delivery.ID), BotID: bot.ID, Action: "notification", CardTaskID: "delivery_randomnonce", Status: "replied"}
	if err = store.DB.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	service := New(store)
	for _, test := range []struct{ id, task string }{{"valid", "delivery_randomnonce"}, {"wrong", "delivery_wrongnonce"}} {
		body, _ := json.Marshal(map[string]any{"msgid": test.id, "aibotid": "external", "chattype": "single", "from": map[string]string{"userid": "internal-userid"}, "msgtype": "event", "event": map[string]any{"eventtype": "template_card_event", "template_card_event": map[string]string{"event_key": "retry", "task_id": test.task}}})
		f := Frame{Cmd: "aibot_event_callback", Body: body}
		f.Headers.RequestID = test.id
		service.receive(context.Background(), bot, f, &socket{})
		record, err := store.BotInteraction(repo.BotMessageID(bot.BotID, test.id))
		if err != nil {
			t.Fatal(err)
		}
		conv, err := store.BotConversation(record.ConversationID)
		if err != nil {
			t.Fatal(err)
		}
		want := "internal-userid"
		if test.id == "valid" {
			want = "openid-recipient"
		}
		if conv.ChatID != want || record.SenderID != "internal-userid" {
			t.Fatalf("%s: %+v %+v", test.id, conv, record)
		}
	}
}

func TestCardActionLayoutAdaptsToOperationCount(t *testing.T) {
	all := []map[string]any{{"key": "approve", "text": "通过", "style": 1}, {"key": "retry", "text": "重试", "style": 4}, {"key": "reject", "text": "退回", "style": 4}}
	for count := 1; count <= 3; count++ {
		buttons, menu := notificationCardActions(all[:count])
		if len(buttons) != count || menu != nil {
			t.Fatalf("%v %v", buttons, menu)
		}
		if count == 3 {
			for _, button := range buttons {
				if button["key"] != "reject" && len([]rune(button["text"].(string))) > 2 {
					t.Fatal(button)
				}
			}
			if buttons[2]["text"] != "返工" || buttons[2]["key"] != "reject" {
				t.Fatal(buttons)
			}
		} else if buttons[0]["text"] != "通过并继续" {
			t.Fatal(buttons)
		}
		if all[0]["text"] != "通过" {
			t.Fatal("mutated actions")
		}
	}
}
func TestCardIdentifiesReworkDestination(t *testing.T) {
	run := domain.Run{WorkflowSnapshot: domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{{ID: "prepare", Name: "方案准备"}, {ID: "review", RejectTo: "prepare"}}}}
	card := notificationCard(run, domain.NotificationDelivery{NodeID: "review"}, []map[string]any{{"key": "reject"}}, "")
	rows := card["horizontal_content_list"].([]map[string]string)
	if rows[len(rows)-1]["keyname"] != "返工到" || rows[len(rows)-1]["value"] != "方案准备" {
		t.Fatal(rows)
	}
}

func TestQueueNotificationCardCompactModeSkipsCompanionDetailsAndShowsURLEntry(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	includeDetails := false
	bot := domain.NotificationBot{ID: "bot-compact", BotID: "wecom-compact", ProjectID: "p", OwnerID: 1, Enabled: true, InteractionEnabled: true, IncludeNotificationDetails: &includeDetails}
	if err := store.SaveNotificationBot(bot, "secret"); err != nil {
		t.Fatal(err)
	}
	longReason := strings.Repeat("完整的运行输出与门禁检查详情。", 20)
	run := domain.Run{
		ID:               "run-compact",
		Status:           "waiting",
		ExecutionContext: domain.TelemetryContext{ProjectID: "p"},
		WorkflowSnapshot: domain.WorkflowDefinition{Name: "研发交付 LOOP", Nodes: []domain.WorkflowNode{{ID: "prepare", Name: "方案准备"}, {ID: "review", Name: "人工验收", RejectTo: "prepare"}}},
		Nodes: map[string]*domain.NodeRun{
			"review": {
				NodeID:  "review",
				Status:  "waiting_approval",
				Attempt: 1,
				GateResult: &domain.GateResult{
					Summary:        "门禁摘要",
					Reason:         longReason,
					ActionRequired: "请核对全部证据并确认",
					Findings:       []domain.GateFinding{{Title: "敏感详细产物", Evidence: "FULL_RUN_EVIDENCE_TEXT"}},
				},
			},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	delivery := domain.NotificationDelivery{ID: "del-compact", ProjectID: "p", BotID: bot.ID, RunID: run.ID, NodeID: "review", Attempt: 1, SourceName: "人工验收", EventType: "waiting", TargetID: "wr_group", TargetType: "group"}
	svc := New(store)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // stop waiting immediately after enqueuing interactions
	const runURL = "https://loopforge.example/#/runs/run-compact"
	_ = svc.QueueNotificationCard(ctx, bot, delivery, "需求：企微精简通知", runURL)

	// No companion notification_details message is enqueued when IncludeNotificationDetails is false.
	if _, err := store.BotInteraction(notificationInteractionID(bot.ID, "notification_details", delivery)); err == nil {
		t.Fatal("compact mode must not enqueue companion notification_details message")
	}
	record, err := store.BotInteraction(notificationInteractionID(bot.ID, "notification", delivery))
	if err != nil {
		t.Fatalf("notification card not enqueued: %v", err)
	}
	var card map[string]any
	if err := json.Unmarshal([]byte(record.Quote), &card); err != nil {
		t.Fatalf("invalid card JSON: %v", err)
	}
	sub, _ := card["sub_title_text"].(string)
	if strings.Contains(sub, "门禁摘要") || strings.Contains(sub, "FULL_RUN_EVIDENCE_TEXT") || strings.Contains(sub, "原因：") {
		t.Fatalf("compact card leaked node details: %q", sub)
	}
	if !strings.Contains(sub, "进入 LOOP 查看详情") {
		t.Fatalf("compact card missing concise summary: %q", sub)
	}
	// Quick action buttons stay intact.
	buttons, _ := card["button_list"].([]any)
	if len(buttons) != 3 {
		t.Fatalf("expected 3 quick action buttons (approve, retry, reject), got %v", buttons)
	}
	// LOOP URL is exposed in both horizontal_content_list (type=1) and jump_list.
	rows, _ := card["horizontal_content_list"].([]any)
	foundRowURL := false
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		if row["keyname"] == "详情" && row["url"] == runURL && row["type"] == float64(1) {
			foundRowURL = true
		}
	}
	if !foundRowURL {
		t.Fatalf("missing clickable LOOP URL row in horizontal_content_list: %v", rows)
	}
	jumps, _ := card["jump_list"].([]any)
	if len(jumps) != 1 || jumps[0].(map[string]any)["url"] != runURL {
		t.Fatalf("missing LOOP URL in jump_list: %v", jumps)
	}

	// Unsafe URLs must never be added to card links.
	unsafeCard := buildNotificationCard(run, delivery, nil, "需求：测试", false, validDetailsURL("javascript:alert(1)"))
	if _, ok := unsafeCard["jump_list"]; ok {
		t.Fatalf("unsafe URL leaked into jump_list: %v", unsafeCard)
	}
	if strings.Contains(unsafeCard["sub_title_text"].(string), "进入 LOOP") {
		t.Fatalf("card without valid URL should not claim LOOP link: %v", unsafeCard["sub_title_text"])
	}
}

func TestQueueNotificationCardDetailedModeKeepsCompanionDetailsAndAddsURLRow(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Nil IncludeNotificationDetails defaults to true (detailed mode).
	bot := domain.NotificationBot{ID: "bot-detailed", BotID: "wecom-detailed", ProjectID: "p", OwnerID: 1, Enabled: true, InteractionEnabled: true}
	if err := store.SaveNotificationBot(bot, "secret"); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID:               "run-detailed",
		Status:           "waiting",
		ExecutionContext: domain.TelemetryContext{ProjectID: "p"},
		WorkflowSnapshot: domain.WorkflowDefinition{Name: "研发交付 LOOP", Nodes: []domain.WorkflowNode{{ID: "review", Name: "人工验收"}}},
		Nodes: map[string]*domain.NodeRun{
			"review": {
				NodeID:  "review",
				Status:  "waiting_approval",
				Attempt: 1,
				GateResult: &domain.GateResult{
					Summary:  "缺少回滚验证",
					Reason:   strings.Repeat("详细原因。", 40),
					Findings: []domain.GateFinding{{Title: "回滚缺失", Evidence: "missing rollback.log"}},
				},
			},
		},
	}
	if err := store.PutRun(run); err != nil {
		t.Fatal(err)
	}
	delivery := domain.NotificationDelivery{ID: "del-detailed", ProjectID: "p", BotID: bot.ID, RunID: run.ID, NodeID: "review", Attempt: 1, SourceName: "人工验收", EventType: "waiting", TargetID: "wr_group", TargetType: "group"}
	svc := New(store)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	const runURL = "https://loopforge.example/#/runs/run-detailed"
	_ = svc.QueueNotificationCard(ctx, bot, delivery, "需求：默认详细模式", runURL)

	detailRecord, err := store.BotInteraction(notificationInteractionID(bot.ID, "notification_details", delivery))
	if err != nil || !strings.Contains(detailRecord.Content, "missing rollback.log") {
		t.Fatalf("detailed mode should keep companion details, got err=%v record=%+v", err, detailRecord)
	}
	cardRecord, err := store.BotInteraction(notificationInteractionID(bot.ID, "notification", delivery))
	if err != nil {
		t.Fatalf("notification card missing: %v", err)
	}
	if !strings.Contains(cardRecord.Quote, `"url":"`+runURL+`"`) || !strings.Contains(cardRecord.Quote, "缺少回滚验证") {
		t.Fatalf("detailed card missing reason or URL: %s", cardRecord.Quote)
	}
}
