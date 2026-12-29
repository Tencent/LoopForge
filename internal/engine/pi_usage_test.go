package engine

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	flowruntime "agentflow/internal/runtime"
)

func TestPiUsageIncludesCacheInRunAndAnalytics(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, flowruntime.NewManager(t.TempDir()))
	now := time.Now().UTC()
	run := domain.Run{ID: "pi-test", CreatedAt: now, UpdatedAt: now, Status: "running",
		ExecutionContext: domain.TelemetryContext{ProjectID: "usage-test"},
		Nodes:            map[string]*domain.NodeRun{"pi": {NodeID: "pi", Status: "running"}}}
	var reported int64
	observer := flowruntime.NewProtocolObserver(domain.ExecutorDefinition{Kind: "pi", Protocol: "jsonl"}, func(event domain.TelemetryEvent) {
		if event.Usage != nil {
			reported = event.Usage.TotalTokens
		}
		event.ID = ""
		e.applyObservation(&run, "pi", event)
	})
	for _, line := range []string{
		`{"type":"session","id":"s1"}`,
		`{"type":"message_end","message":{"role":"assistant","usage":{"input":1200,"output":340,"cacheRead":48000,"cacheWrite":0,"totalTokens":49540}}}`,
		`{"type":"agent_end"}`,
	} {
		observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: line})
	}
	node := run.Nodes["pi"]
	if reported != 49540 || node.Usage.TotalTokens != 49540 || run.Usage.TotalTokens != 49540 || node.Usage.InputTokens != 1200 || node.Usage.CacheReadTokens != 48000 {
		t.Errorf("reported=%d node=%+v run=%+v", reported, node.Usage, run.Usage)
	}
	run.Status, node.Status = "succeeded", "succeeded"
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	if got := st.Analytics(domain.AnalyticsFilter{ProjectID: "usage-test"}).Summary.TotalTokens; got != 49540 {
		t.Errorf("analytics = %d, want 49540", got)
	}
}

func TestPiUsageResumedSession(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	e := New(st, flowruntime.NewManager(t.TempDir()))
	run := domain.Run{ID: "pi-resume", Status: "running", Nodes: map[string]*domain.NodeRun{"pi": {NodeID: "pi", Status: "running"}}}
	invoke := func(message string, wantError bool, want domain.TokenUsage) {
		t.Helper()
		observer := flowruntime.NewProtocolObserver(domain.ExecutorDefinition{Kind: "pi", Protocol: "jsonl"}, func(event domain.TelemetryEvent) {
			e.applyObservation(&run, "pi", event)
			if event.Name == "usage.final" {
				// Repeated snapshots within one invocation must still be deduplicated.
				e.applyObservation(&run, "pi", event)
			}
		})
		for _, line := range []string{`{"type":"session","id":"s1"}`, message, `{"type":"agent_end"}`} {
			observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: line})
		}
		if err := observer.SOPResultError(); (err != nil) != wantError {
			t.Fatalf("Pi result error = %v, want error = %t", err, wantError)
		}
		node := run.Nodes["pi"]
		if node.SessionID != "s1" || node.Usage != want || run.Usage != want {
			t.Fatalf("session=%q node=%+v run=%+v want=%+v", node.SessionID, node.Usage, run.Usage, want)
		}
	}
	invoke(`{"type":"message_end","message":{"role":"assistant","usage":{"input":10,"cacheRead":90,"totalTokens":100}}}`, false,
		domain.TokenUsage{InputTokens: 10, CacheReadTokens: 90, TotalTokens: 100})
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if run, ok = st.Run(run.ID); !ok {
		t.Fatal("Pi run was not stored")
	}
	invoke(`{"type":"message_end","message":{"role":"assistant","usage":{"input":30,"cacheRead":0,"totalTokens":30}}}`, false,
		domain.TokenUsage{InputTokens: 40, CacheReadTokens: 90, TotalTokens: 130})
	invoke(`{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"interrupted","usage":{"input":2,"cacheWrite":3}}}`, true,
		domain.TokenUsage{InputTokens: 42, CacheReadTokens: 90, CacheWriteTokens: 3, TotalTokens: 135})
}

func TestPiUsageMixedProviders(t *testing.T) {
	run := &domain.Run{}
	pi := &domain.NodeRun{Provider: "pi"}
	snap := domain.TokenUsage{InputTokens: 12, OutputTokens: 3, CacheReadTokens: 20, CacheWriteTokens: 4, TotalTokens: 39}
	applyUsage(run, pi, "s", snap)
	applyUsage(run, pi, "s", snap)
	snap.CacheReadTokens += 7
	snap.TotalTokens += 7
	applyUsage(run, pi, "s", snap)
	other := &domain.NodeRun{Provider: "codebuddy"}
	applyMessageUsage(run, other, "other", "", domain.TokenUsage{InputTokens: 10, CacheReadTokens: 8})
	applyFinalUsage(run, other, domain.TelemetryEvent{SessionID: "other", Usage: &domain.TokenUsage{InputTokens: 10, OutputTokens: 2, CacheReadTokens: 8}})
	if pi.Usage.TotalTokens != 46 || other.Usage.TotalTokens != 12 || run.Usage.TotalTokens != 58 {
		t.Fatalf("pi=%+v other=%+v run=%+v", pi.Usage, other.Usage, run.Usage)
	}
}

func TestPiUsageLegacyRunner(t *testing.T) {
	run := &domain.Run{}
	pi := &domain.NodeRun{Provider: "pi"}
	snap := domain.TokenUsage{InputTokens: 12, OutputTokens: 3, CacheReadTokens: 20, CacheWriteTokens: 4, TotalTokens: 15}
	applyUsage(run, pi, "s", snap)
	applyUsage(run, pi, "s", snap)
	snap.TotalTokens = 39
	applyUsage(run, pi, "s", snap)
	if run.Usage.TotalTokens != 39 {
		t.Fatalf("legacy usage = %+v", run.Usage)
	}
}

func TestLegacyPendingUsageSettlesWithoutDuplicatingTokens(t *testing.T) {
	usage := domain.TokenUsage{InputTokens: 10, OutputTokens: 2, TotalTokens: 12}
	run := &domain.Run{Usage: usage}
	node := &domain.NodeRun{Usage: usage, UsagePending: map[string]domain.TokenUsage{"s": {InputTokens: 10, OutputTokens: 2}}}
	applyFinalUsage(run, node, domain.TelemetryEvent{SessionID: "s", Usage: &usage})
	if run.Usage.TotalTokens != 12 || node.Usage.TotalTokens != 12 {
		t.Fatalf("pending tokens counted twice: %+v", run.Usage)
	}
}
