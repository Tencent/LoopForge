package domain

import (
	"reflect"
	"strconv"
	"testing"
)

func TestNormalizeBotMentions(t *testing.T) {
	got, err := NormalizeBotMentions(BotMentions{UserIDs: []string{" zhangsan ", "zhangsan", "@ALL", "li.si"}, Mobiles: []string{"138 0000-1111", "13800001111"}, Events: []string{"failed", "failed", "waiting"}})
	if err != nil {
		t.Fatal(err)
	}
	want := &BotMentions{UserIDs: []string{"zhangsan", "li.si"}, Mobiles: []string{"13800001111"}, All: true, Events: []string{"failed", "waiting"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized = %+v", got)
	}
	if got, err := NormalizeBotMentions(BotMentions{UserIDs: []string{" "}, Events: []string{"failed"}}); err != nil || got != nil {
		t.Fatalf("nobody reminded = %+v %v", got, err)
	}
	many := BotMentions{Mobiles: []string{"13800001111"}}
	for i := 0; i < 20; i++ {
		many.UserIDs = append(many.UserIDs, "u"+strconv.Itoa(i))
	}
	for _, bad := range []BotMentions{
		{UserIDs: []string{"<@x>"}},
		{Mobiles: []string{"abc"}},
		{UserIDs: []string{"a"}, Events: []string{"started"}},
		many,
	} {
		if _, err := NormalizeBotMentions(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestBotMentionsForEvent(t *testing.T) {
	m := &BotMentions{UserIDs: []string{"zhangsan"}, All: true, Events: []string{"failed", "waiting"}}
	if got := m.For("succeeded"); !got.Empty() {
		t.Fatalf("succeeded reminded %+v", got)
	}
	for _, event := range []string{"failed", "waiting", NotificationEventWaitingReminder, "test"} {
		if got := m.For(event); got.Empty() || len(got.Events) != 0 {
			t.Errorf("%s = %+v", event, got)
		}
	}
	if got := (&BotMentions{UserIDs: []string{"a"}}).For("succeeded"); got.Empty() {
		t.Fatal("no event filter must remind on every event")
	}
	var none *BotMentions
	if !none.For("failed").Empty() {
		t.Fatal("nil mentions reminded")
	}
}
