package httpapi

import (
	"context"
	"errors"
	"testing"

	"agentflow/internal/runtime"
)

func TestCLIJournalResumesOnlyConfirmedRevision(t *testing.T) {
	root := t.TempDir()
	saved := assistantConversation{HistoryRevision: 3}
	req := assistantRequest{SessionID: "chat", Executor: assistantEngineCodeBuddy}
	open := func() *assistantCLIJournal {
		return newAssistantCLIJournal(root, nil, assistantNativeCheckpoint{}, req, saved, false)
	}
	for _, result := range []error{runtime.ErrConversationNotStarted, errors.New("lost reply")} {
		j := open()
		call := assistantCLIRequest{Execute: func(context.Context, string, runtime.CommandSpec, runtime.RunCredentials, runtime.EventSink) (string, error) {
			if disk := readAssistantEngineState(root); disk.Unstarted || disk.SessionID != j.state.SessionID {
				t.Fatal("uncertain outcome must be durable before dispatch")
			}
			return "", result
		}}
		if err := j.prepareDispatch(&call); err != nil {
			t.Fatal(err)
		}
		if !readAssistantEngineState(root).Unstarted {
			t.Fatal("new attempt should not be marked sent")
		}
		if _, err := call.Execute(context.Background(), root, runtime.CommandSpec{}, runtime.RunCredentials{}, nil); !errors.Is(err, result) {
			t.Fatal(err)
		}
		next := open()
		if next.resume != (result != runtime.ErrConversationNotStarted) || next.state.SessionID != j.state.SessionID {
			t.Fatalf("unexpected recovery after %v: %+v", result, next)
		}
	}
	saved.HistoryRevision++
	if j := open(); j.resume || j.state.SessionID == readAssistantEngineState(root).SessionID {
		t.Fatal("reused journal after transcript edit")
	}
}
