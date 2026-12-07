package notification

import (
	"agentflow/internal/locale"
	"context"
	"strings"
	"testing"
)

func TestVerifyPushTargetVietnameseAndEnglish(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lang     locale.Language
		ctxLang  locale.Language
		wantText string
	}{
		{name: "bot-vi-bg-context", lang: locale.Vietnamese, ctxLang: "", wantText: "Kiểm tra thông báo nền tảng"},
		{name: "bot-en-bg-context", lang: locale.English, ctxLang: "", wantText: "Platform notification test"},
		{name: "ctx-vi-overrides-empty", lang: "", ctxLang: locale.Vietnamese, wantText: "Kiểm tra thông báo nền tảng"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, fake, bot := pushFixture(t, "telegram")
			bot.Language = string(tc.lang)
			bot.Name = "Thông Báo Tiến Độ"
			ctx := context.Background()
			if tc.ctxLang != "" {
				ctx = locale.WithContext(ctx, tc.ctxLang)
			}
			if _, err := svc.VerifyPushTarget(ctx, bot, "member-im"); err != nil {
				t.Fatalf("VerifyPushTarget(%s) failed: %v", tc.name, err)
			}
			if len(fake.sent) == 0 {
				t.Fatal("expected a trial message to be sent")
			}
			sent := fake.sent[len(fake.sent)-1].Text
			if locale.ContainsHan(sent) {
				t.Fatalf("trial message still contains Hanzi (%s): %s", tc.name, sent)
			}
			if !strings.Contains(sent, tc.wantText) || !strings.Contains(sent, bot.Name) {
				t.Fatalf("trial message = %q, want substring %q and bot name %q", sent, tc.wantText, bot.Name)
			}
		})
	}
}
