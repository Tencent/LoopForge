package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const maxBotMentions = 20

var (
	botMentionUserIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,64}$`)
	botMentionMobilePattern = regexp.MustCompile(`^\+?[0-9]{5,20}$`)
)

// DeliveryMentions returns who a webhook delivery reminds: the members its
// notification chose, otherwise the bot's own setting for the event.
func DeliveryMentions(item NotificationDelivery, bot NotificationBot) BotMentions {
	if item.Mentions != "" {
		var chosen BotMentions
		if err := json.Unmarshal([]byte(item.Mentions), &chosen); err == nil {
			return chosen.For(item.EventType)
		}
	}
	return bot.Mentions.For(item.EventType)
}

// NormalizeBotMentions trims, de-duplicates and validates the reminder of a
// WeCom group webhook. A configuration that reminds nobody returns nil.
func NormalizeBotMentions(m BotMentions) (*BotMentions, error) {
	out := BotMentions{All: m.All}
	for _, raw := range m.UserIDs {
		id := strings.TrimSpace(raw)
		if id == "" || slices.Contains(out.UserIDs, id) {
			continue
		}
		if strings.EqualFold(id, "@all") {
			out.All = true
			continue
		}
		if !botMentionUserIDPattern.MatchString(id) {
			return nil, fmt.Errorf("成员 UserID「%s」格式无效", id)
		}
		out.UserIDs = append(out.UserIDs, id)
	}
	for _, raw := range m.Mobiles {
		mobile := strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(raw))
		if mobile == "" || slices.Contains(out.Mobiles, mobile) {
			continue
		}
		if !botMentionMobilePattern.MatchString(mobile) {
			return nil, fmt.Errorf("手机号「%s」格式无效", strings.TrimSpace(raw))
		}
		out.Mobiles = append(out.Mobiles, mobile)
	}
	if len(out.UserIDs)+len(out.Mobiles) > maxBotMentions {
		return nil, fmt.Errorf("最多提醒 %d 名成员", maxBotMentions)
	}
	for _, event := range m.Events {
		switch event {
		case "succeeded", "failed", "waiting":
			if !slices.Contains(out.Events, event) {
				out.Events = append(out.Events, event)
			}
		default:
			return nil, fmt.Errorf("不支持的提醒事件：%s", event)
		}
	}
	if out.Empty() {
		return nil, nil
	}
	return &out, nil
}
