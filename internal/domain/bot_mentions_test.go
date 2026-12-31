package domain

import (
	"reflect"
	"strconv"
	"testing"
)

func TestNormalizeBotMentions(t *testing.T) {
	got, err := NormalizeBotMentions(BotMentions{UserIDs: []string{" zhangsan ", "zhangsan", "@ALL", "li.si"}, Mobiles: []string{"138 0000-1111", "13800001111"}})
	if err != nil {
		t.Fatal(err)
	}
	want := &BotMentions{UserIDs: []string{"zhangsan", "li.si"}, Mobiles: []string{"13800001111"}, All: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized = %+v", got)
	}
	if got, err := NormalizeBotMentions(BotMentions{UserIDs: []string{" "}}); err != nil || got != nil {
		t.Fatalf("nobody reminded = %+v %v", got, err)
	}
	many := BotMentions{Mobiles: []string{"13800001111"}}
	for i := 0; i < 20; i++ {
		many.UserIDs = append(many.UserIDs, "u"+strconv.Itoa(i))
	}
	for _, bad := range []BotMentions{
		{UserIDs: []string{"<@x>"}},
		{Mobiles: []string{"abc"}},
		many,
	} {
		if _, err := NormalizeBotMentions(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestDeliveryMentionsComeFromTheNotification(t *testing.T) {
	if got := DeliveryMentions(NotificationDelivery{Mentions: `{"userIds":["zhangsan"],"all":true}`}); !reflect.DeepEqual(got, BotMentions{UserIDs: []string{"zhangsan"}, All: true}) {
		t.Fatalf("chosen = %+v", got)
	}
	for _, raw := range []string{"", "not json"} {
		if got := DeliveryMentions(NotificationDelivery{Mentions: raw}); !got.Empty() {
			t.Errorf("%q reminded %+v", raw, got)
		}
	}
}
