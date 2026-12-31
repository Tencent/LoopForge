package repo

import (
	"encoding/json"
	"fmt"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/observability"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAnalyticsToolSignalsByCall(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	checkAnalyticsToolSignals(t, s)
}

// Also run against the connection-local MySQL table in TestMySQLObservationColumns.
func checkAnalyticsToolSignals(t *testing.T, s *Store) {
	t.Helper()
	yes, no := true, false
	var rows []runTelemetryRow
	add := func(run string, ev domain.TelemetryEvent) {
		data, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, runTelemetryRow{RunID: run, Seq: int64(len(rows) + 1), Payload: data})
	}
	finish := func(adapter, id string, ok *bool) domain.TelemetryEvent {
		return domain.TelemetryEvent{Category: "tool", Name: "tool.call", Phase: "finish",
			NodeID: "n", SessionID: "s", Context: domain.TelemetryContext{Attempt: 1},
			Source: domain.TelemetrySource{Adapter: adapter}, ToolCallID: id, Tool: &domain.ToolObservation{Success: ok}}
	}
	// 61 executor results and 65 hook notifications, including four repeats.
	for i := range 61 {
		id := fmt.Sprint(i)
		add("paired", finish(observability.AdapterLive, id, &yes))
		hook := finish(observability.AdapterHooks, id, nil)
		add("paired", hook)
		if i < 4 {
			add("paired", hook)
		}
	}
	// Match either ID representation. Prefer executor results in both directions.
	live := finish(observability.AdapterLive, "", &yes)
	live.Tool.CallID = "a"
	add("conflict", finish(observability.AdapterLegacyHooks, "a", &no))
	add("conflict", live)
	add("conflict", finish(observability.AdapterLive, "b", &no))
	add("conflict", finish(observability.AdapterOTEL, "b", &yes))
	add("conflict", finish(observability.AdapterLive, "c", &yes))
	add("conflict", finish(observability.AdapterLive, "c", &no))
	// A call reported only by side channels still counts. Equal priority fails closed.
	add("side", finish(observability.AdapterHooks, "a", &yes))
	add("side", finish(observability.AdapterLegacyOTEL, "a", &no))
	add("side", finish(observability.AdapterOTEL, "b", &yes))
	add("side", finish(observability.AdapterHooks, "c", &yes))
	for _, id := range []string{"", "", " ", " "} {
		ev := finish("", id, nil)
		if id != "" {
			ev.Level = "ERROR"
		}
		add("legacy", ev)
	}
	scoped := finish(observability.AdapterLive, "a", &yes)
	add("scope", scoped)
	for _, change := range []func(*domain.TelemetryEvent){
		func(e *domain.TelemetryEvent) { e.NodeID = "n2" },
		func(e *domain.TelemetryEvent) { e.SessionID = "s2" },
		func(e *domain.TelemetryEvent) { e.Context.Attempt = 2 },
		func(e *domain.TelemetryEvent) { e.ToolCallID = "A" },
	} {
		ev := scoped
		change(&ev)
		add("scope", ev)
	}
	add("other", scoped)
	scoped.Phase = "start"
	add("scope", scoped)
	if err := s.DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	recorder := &queryRecorder{Interface: logger.Default}
	store := newStore(s.DB.Session(&gorm.Session{Logger: recorder}))
	got := map[string]analyticsRunSignals{}
	store.accumulateToolSignals(got, []string{"paired", "conflict", "side", "legacy", "scope"})
	if len(recorder.queries) != 1 || len(got) != 5 {
		t.Fatalf("queries=%d, outcomes=%v", len(recorder.queries), got)
	}
	for id, want := range map[string][2]int{"paired": {61, 0}, "conflict": {1, 2}, "side": {2, 1}, "legacy": {2, 2}, "scope": {5, 0}} {
		result := got[id]
		if result.toolSucceeded != want[0] || result.toolFailed != want[1] {
			t.Errorf("%s: got %d/%d successes/failures, want %v", id, result.toolSucceeded, result.toolFailed, want)
		}
	}
	var count int64
	if err := s.DB.Model(&runTelemetryRow{}).Where("run_id = ?", "paired").Count(&count).Error; err != nil || count != 126 {
		t.Fatalf("raw count=%d, err=%v", count, err)
	}
}
