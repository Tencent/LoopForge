package httpapi

import (
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// checkpointRunningGeneration renews the lease every tick but rewrites the
// stored diagnostic payload only when the evidence changed.
func TestAssistantCheckpointRunningGenerationHeartbeatsUnchangedEvidence(t *testing.T) {
	st := cvAStore(t)
	h := &assistantHandlers{deps: &deps{repo: st}}
	const owner = 31
	if err := st.PutAssistantSession(owner, domain.AssistantSession{ID: "ckpt-session"}); err != nil {
		t.Fatal(err)
	}
	g := domain.AssistantGeneration{ID: "ckpt-turn", SessionID: "ckpt-session", UserID: owner, Status: "running", StartedAt: time.Now().UTC()}
	if err := st.BeginAssistantGeneration(g); err != nil {
		t.Fatal(err)
	}
	payload := func() string {
		t.Helper()
		var raw []byte
		if err := st.DB.Table("assistant_diagnostics").Select("payload").Where("generation_id = ?", g.ID).Row().Scan(&raw); err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	leaseAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := st.DB.Table("assistant_generations").Select("updated_at").Where("generation_id = ?", g.ID).Row().Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	d := newAssistantDiagnosticsCollector(g)
	d.platform("cli.preparing", "first evidence", domain.User{})
	if err := h.checkpointRunningGeneration(g, d); err != nil {
		t.Fatal(err)
	}
	first := payload()
	firstLease := leaseAt()

	time.Sleep(5 * time.Millisecond)
	if err := h.checkpointRunningGeneration(g, d); err != nil {
		t.Fatal(err)
	}
	if got := payload(); got != first {
		t.Fatal("unchanged evidence rewrote the diagnostic payload")
	}
	if !leaseAt().After(firstLease) {
		t.Fatal("heartbeat did not renew the generation lease")
	}

	d.platform("cli.started", "second evidence", domain.User{})
	if err := h.checkpointRunningGeneration(g, d); err != nil {
		t.Fatal(err)
	}
	stored, ok := st.AssistantDiagnostics(owner, g.SessionID, g.ID)
	if !ok || payload() == first || len(stored.Timeline) < 2 || stored.Timeline[len(stored.Timeline)-1].Message != "second evidence" {
		t.Fatalf("changed evidence not written: %+v", stored.Timeline)
	}

	// Without a collector the checkpoint still writes (a default report).
	if err := h.checkpointRunningGeneration(g, nil); err != nil {
		t.Fatal(err)
	}
	g.Status = "completed"
	if err := h.checkpointRunningGeneration(g, d); err != nil {
		t.Fatal(err)
	}
	if err := h.checkpointRunningGeneration(g, d); err == nil {
		t.Fatal("checkpoint accepted a finished generation")
	}
}

// Generic agent CLIs read their endpoint from AgentCLICredentials; a key
// embedded in its path, userinfo or query must not reach the report.
func TestAssistantDiagnosticAgentCLIEndpointKeepsOnlySchemeAndHost(t *testing.T) {
	g := domain.AssistantGeneration{ID: "agent-cli-endpoint", SessionID: "s", Status: "running", StartedAt: time.Now().UTC()}
	d := newAssistantDiagnosticsCollector(g)
	user := domain.User{AgentCLICredentials: map[string]domain.AgentCLICredential{
		runtime.AgentCLIKimi:     {BaseURL: "https://u:pw@kimi-gateway.example/v1/path-secret-value?key=q#f", Protocol: "openai"},
		runtime.AgentCLIDeepSeek: {BaseURL: "not a url"},
	}}
	a := d.begin(runtime.AgentCLIKimi, "model", false, user)
	a.configure("/nonexistent/kimi", assistantCLIRequest{Model: runtime.AgentCLIKimi + ":model"})
	b := d.begin(runtime.AgentCLIDeepSeek, "model", false, user)
	b.configure("/nonexistent/dsh", assistantCLIRequest{Model: runtime.AgentCLIDeepSeek + ":model"})
	report := d.snapshot(g)
	if len(report.Attempts) != 2 {
		t.Fatalf("attempts = %+v", report.Attempts)
	}
	if got := report.Attempts[0]; got.Endpoint != "https://kimi-gateway.example" || got.Protocol != "openai" {
		t.Fatalf("agent CLI endpoint kept path or credentials: %+v", got)
	}
	// A value without a host is not a URL and is reported as configured.
	if got := report.Attempts[1].Endpoint; got != "not a url" {
		t.Fatalf("hostless endpoint = %q", got)
	}
}

func TestAssistantTickRunningGenerationThrottlesIdleHeartbeats(t *testing.T) {
	st := cvAStore(t)
	h := &assistantHandlers{deps: &deps{repo: st}}
	const owner = 32
	if err := st.PutAssistantSession(owner, domain.AssistantSession{ID: "idle-session"}); err != nil {
		t.Fatal(err)
	}
	g := domain.AssistantGeneration{ID: "idle-turn", SessionID: "idle-session", UserID: owner, Status: "running", StartedAt: time.Now().UTC()}
	if err := st.BeginAssistantGeneration(g); err != nil {
		t.Fatal(err)
	}
	leaseAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := st.DB.Table("assistant_generations").Select("updated_at").Where("generation_id = ?", g.ID).Row().Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	oldInterval := assistantGenerationHeartbeatInterval
	assistantGenerationHeartbeatInterval = 30 * time.Millisecond
	t.Cleanup(func() { assistantGenerationHeartbeatInterval = oldInterval })

	rec := newAssistantGenerationRecorder(g)
	defer rec.close()
	var lastVersion uint64
	var lastCheckpoint time.Time

	snap, ver := rec.snapshotWithVersion()
	if err := h.tickRunningGeneration(snap, ver, &lastVersion, &lastCheckpoint, rec.diagnostics); err != nil {
		t.Fatal(err)
	}
	firstLease := leaseAt()

	// Immediate idle tick skips the DB write.
	time.Sleep(5 * time.Millisecond)
	snap, ver = rec.snapshotWithVersion()
	if err := h.tickRunningGeneration(snap, ver, &lastVersion, &lastCheckpoint, rec.diagnostics); err != nil {
		t.Fatal(err)
	}
	if !leaseAt().Equal(firstLease) {
		t.Fatal("idle tick rewrote generation before heartbeat interval elapsed")
	}

	// Stream change writes immediately.
	time.Sleep(5 * time.Millisecond)
	rec.sink("thought", map[string]string{"kind": "status", "text": "waiting"})
	snap, ver = rec.snapshotWithVersion()
	if err := h.tickRunningGeneration(snap, ver, &lastVersion, &lastCheckpoint, rec.diagnostics); err != nil {
		t.Fatal(err)
	}
	afterEventLease := leaseAt()
	if !afterEventLease.After(firstLease) {
		t.Fatal("stream event did not flush generation checkpoint")
	}

	// Diagnostic change writes immediately.
	time.Sleep(5 * time.Millisecond)
	rec.diagnostics.platform("cli.waiting", "waiting on LOOP", domain.User{})
	snap, ver = rec.snapshotWithVersion()
	if err := h.tickRunningGeneration(snap, ver, &lastVersion, &lastCheckpoint, rec.diagnostics); err != nil {
		t.Fatal(err)
	}
	afterDiagLease := leaseAt()
	if !afterDiagLease.After(afterEventLease) {
		t.Fatal("diagnostic evidence change did not flush checkpoint")
	}

	// After the heartbeat interval, even an idle tick renews the lease.
	time.Sleep(35 * time.Millisecond)
	snap, ver = rec.snapshotWithVersion()
	if err := h.tickRunningGeneration(snap, ver, &lastVersion, &lastCheckpoint, rec.diagnostics); err != nil {
		t.Fatal(err)
	}
	if !leaseAt().After(afterDiagLease) {
		t.Fatal("idle tick did not renew lease after heartbeat interval")
	}
}
