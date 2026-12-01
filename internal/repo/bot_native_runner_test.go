package repo

import (
	"testing"
	"time"
)

func TestBotNativeRunnerMapping(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	in := BotNativeSession{ConfigID: "cfg", UserID: 1, InteractionID: "remote-turn", Engine: "codex", RequestedSessionID: "requested", StorageScope: "runner-bot-transient", RunnerID: "runner-a", RunnerSessionKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	id, err := s.StartBotNativeSession(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.FinishBotNativeSession(id, "native-thread", "completed"); err != nil {
		t.Fatal(err)
	}
	due, err := s.DueBotNativeCleanups(time.Now().Add(time.Hour), 10)
	if err != nil || len(due) != 1 || due[0].RunnerID != "runner-a" || due[0].RunnerSessionKey != in.RunnerSessionKey {
		t.Fatalf("due=%+v err=%v", due, err)
	}
}
