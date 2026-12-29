package engine

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

func TestQuietLOOPAgentProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var notices []domain.TelemetryEvent
		received := make(chan domain.TelemetryEvent, 16)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		send, stop := watchAgentProgress(ctx, locale.Chinese, "codebuddy", func(ev domain.TelemetryEvent) {
			if ev.Name == "agent.progress.quiet" {
				received <- ev
			}
		})
		defer stop()
		advance := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
			for len(received) > 0 {
				notices = append(notices, <-received)
			}
		}
		send(domain.TelemetryEvent{Name: "runner.dispatch"})
		advance(90 * time.Second)
		send(domain.TelemetryEvent{Name: "runner.claimed"})
		advance(90 * time.Second)
		send(domain.TelemetryEvent{Name: "process.stderr", Message: "private-data"})
		advance(30 * time.Second)
		if len(notices) != 1 {
			t.Fatalf("expected one notice, got %d", len(notices))
		}
		ev := notices[0]
		if !shouldRecordLog(ev) || ev.Provider != "codebuddy" || ev.Attributes["lastStage"] != "workspace" || ev.Attributes["lastEventAgeMs"] != int64(30000) || ev.Attributes["firstOutputMs"] != int64(-1) {
			t.Fatalf("workspace diagnostic: %+v", ev)
		}
		advance(40 * time.Minute)
		if len(notices) != 3 {
			t.Fatalf("expected three notices, got %d", len(notices))
		}
		send(domain.TelemetryEvent{Name: "agent.output", Message: "private-data"})
		advance(time.Minute)
		send(domain.TelemetryEvent{Name: "tool.call", Phase: "start", Message: "private-data"})
		advance(2 * time.Minute)
		if len(notices) != 4 || notices[3].Attributes["lastStage"] != "tool" || notices[3].Attributes["firstOutputMs"] != int64(2610000) {
			t.Fatalf("tool diagnostics: %+v", notices)
		}
		for _, notice := range notices {
			data, err := json.Marshal(notice)
			if err != nil || strings.Contains(string(data), "private-data") {
				t.Fatal("notice included content")
			}
		}
		cancel()
		advance(time.Hour)
		if len(notices) != 4 {
			t.Fatal("notice after cancellation")
		}
	})
}

func TestQuietAgentProgressDoesNotDelayNormalOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var count, notices int
		send, stop := watchAgentProgress(t.Context(), locale.English, "other", func(e domain.TelemetryEvent) {
			mu.Lock()
			defer mu.Unlock()
			if e.Name == "agent.progress.quiet" {
				notices++
				return
			}
			count++
		})
		for i := 0; i < 4; i++ {
			var wg sync.WaitGroup
			for _, name := range []string{"agent.output", "model.request", "tool.call", "process.stdout", "agent.reasoning"} {
				wg.Go(func() { send(domain.TelemetryEvent{Name: name, Message: "work"}) })
			}
			wg.Wait()
			time.Sleep(time.Minute)
		}
		stop()
		time.Sleep(time.Hour)
		if count != 20 || notices != 0 {
			t.Fatalf("received %d events %d notices", count, notices)
		}
	})
}

func TestQuietAgentProgressRecognizesModelAndCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var notices []domain.TelemetryEvent
		received := make(chan domain.TelemetryEvent, 16)
		send, stop := watchAgentProgress(t.Context(), locale.English, "codebuddy", func(e domain.TelemetryEvent) {
			if e.Name == "agent.progress.quiet" {
				received <- e
			}
		})
		defer stop()
		for _, ev := range []domain.TelemetryEvent{{Name: "model.request", Phase: "start"}, {Name: "agent.completed"}} {
			send(ev)
			time.Sleep(2 * time.Minute)
			synctest.Wait()
			for len(received) > 0 {
				notices = append(notices, <-received)
			}
		}
		if len(notices) != 2 || !strings.Contains(notices[0].Message, "model request") || !strings.Contains(notices[1].Message, "process exit") {
			t.Fatalf("unexpected notices: %v", notices)
		}
	})
}
