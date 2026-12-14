package repo

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm/logger"
)

// Keep the optional MySQL fixture transactional. Recovery candidates can have
// active leases and deliberately cannot be removed with DeleteRun.
func recoveryQueryStore(t testing.TB) *Store {
	t.Helper()
	s := queryTestStore(t)
	tx := s.DB.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	return newStore(tx)
}

func TestRunRecoveryCandidates(t *testing.T) {
	s := recoveryQueryStore(t)
	prefix := fmt.Sprintf("claim-%d-", time.Now().UnixNano())
	now := time.Now().UTC()
	align := domain.RepositoryContext{RepositoryID: "legacy", AlignOnly: true}
	rows := []domain.Run{
		{ID: "done", Status: "succeeded"},
		{ID: "paused", Status: "paused"},
		{ID: "failed", Status: "failed"},
		{ID: "queued", Status: "queued"},
		{ID: "workspace", Status: "running", Kind: domain.RunKindWorkspace},
		{ID: "retired", Status: "waiting", CancelRequested: true, WorkflowSnapshot: domain.WorkflowDefinition{CollaborationMode: "group"}},
		{ID: "active", Status: "running", Repository: align},
		{ID: "single", Status: "waiting", Repository: align},
		{ID: "multi", Status: "waiting", Repositories: []domain.RepositoryContext{{RepositoryID: "ordinary"}, align}},
		{ID: "frozen", Status: "waiting", WorkflowSnapshot: domain.WorkflowDefinition{ID: domain.BaselineAlignWorkflowID}},
		{ID: "workflow", Status: "waiting", WorkflowID: domain.BaselineAlignWorkflowID},
		{ID: "cancel", Status: "waiting", CancelRequested: true},
	}
	for i, run := range rows {
		run.CreatedAt = now.Add(time.Duration(i) * time.Second)
		run.ID = prefix + run.ID
		run.Input = "private input"
		run.WorkflowSnapshot.Nodes = []domain.WorkflowNode{{ID: "a", Type: "agent", NodePrompt: strings.Repeat("private", 1000)}}
		values := runRowValues(run)
		if run.ID == prefix+"active" {
			values["kind"] = nil // legacy rows predate the workspace discriminator
		}
		if err := s.DB.Table("runs").Create(values).Error; err != nil {
			t.Fatal(err)
		}
	}
	recorder := &queryRecorder{Interface: logger.Default}
	s.DB.Logger = recorder
	got, err := s.RunRecoveryCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if len(recorder.queries) != 1 || !strings.Contains(recorder.queries[0], "status IN") {
		t.Fatalf("expected one query filtering status, got %v", recorder.queries)
	}
	byID := make(map[string]domain.Run)
	var order []string
	for _, run := range got {
		if suffix, ok := strings.CutPrefix(run.ID, prefix); ok {
			if run.Input != "" || len(run.WorkflowSnapshot.Nodes) != 0 || len(run.Nodes) != 0 || len(run.Artifacts) != 0 {
				t.Fatalf("discovery leaked run details for %s", run.ID)
			}
			order = append(order, suffix)
			byID[suffix] = run
		}
	}
	if !slices.Equal(order, []string{"cancel", "workflow", "frozen", "multi", "single", "active"}) {
		t.Fatalf("unexpected candidate order or scope: %v", order)
	}
	if !byID["cancel"].CancelRequested || byID["active"].Status != "running" || !byID["active"].Repository.IsZero() ||
		byID["workflow"].WorkflowID != domain.BaselineAlignWorkflowID || byID["frozen"].WorkflowSnapshot.ID != domain.BaselineAlignWorkflowID ||
		!byID["single"].Repository.AlignOnly || len(byID["multi"].Repositories) != 2 || !byID["multi"].Repositories[1].AlignOnly {
		t.Fatal("recovery lost cancellation state or legacy alignment metadata")
	}
}

func BenchmarkRunRecoveryDiscovery(b *testing.B) {
	s := recoveryQueryStore(b)
	prefix := fmt.Sprintf("claim-%d-", time.Now().UnixNano())
	node := domain.NodeRun{NodeID: "step", Output: strings.Repeat("x", 8192)}
	for i := range 500 {
		id := fmt.Sprintf("%s%d", prefix, i)
		status := "succeeded"
		if i < 5 {
			status = "running"
		}
		run := domain.Run{ID: id, Status: status, Input: strings.Repeat("q", 1024)}
		if err := s.DB.Table("runs").Create(runRowValues(run)).Error; err != nil {
			b.Fatal(err)
		}
		node.Status = status
		if err := s.DB.Create(&runNodeRow{RunID: id, NodeID: node.NodeID, Status: status, Payload: mustJSON(node)}).Error; err != nil {
			b.Fatal(err)
		}
	}
	// Count the statements in a separate invocation, outside the measured loop.
	measure := func(b *testing.B, read func() ([]domain.Run, error)) {
		b.Helper()
		recorder := &queryRecorder{Interface: logger.Default}
		prev := s.DB.Logger
		s.DB.Logger = recorder
		_, err := read()
		s.DB.Logger = prev
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			runs, err := read()
			if err != nil || len(runs) < 5 {
				b.Fatalf("scan returned %d runs, err %v", len(runs), err)
			}
		}
		b.ReportMetric(float64(len(recorder.queries)), "SQL/op")
	}
	b.Run("legacy", func(b *testing.B) {
		measure(b, func() ([]domain.Run, error) { return s.Runs(), nil })
	})
	b.Run("candidates", func(b *testing.B) {
		measure(b, s.RunRecoveryCandidates)
	})
}

func TestWorkspaceHandoffsRespectLeaseOwnerAndEditWindow(t *testing.T) {
	s := recoveryQueryStore(t)
	now := time.Now().UTC()
	prefix := fmt.Sprintf("lease-%d-", time.Now().UnixNano())
	var ids []string
	for _, suffix := range []string{"peer", "self", "expired", "edit", "busy", "waiting", "done", "chat"} {
		id := prefix + suffix
		ids = append(ids, id)
		item := domain.Run{ID: id, Status: "running", OwnerInstanceID: "b", LeaseUntil: now.Add(time.Hour)}
		switch suffix {
		case "self":
			item.OwnerInstanceID = "a"
		case "expired":
			item.LeaseUntil = now.Add(-time.Minute)
		case "edit":
			item.WorkspaceEditUntil = now.Add(time.Minute)
		case "waiting":
			item.Status = "waiting"
		case "done":
			item.Status = "succeeded"
		case "chat":
			item.Kind = domain.RunKindWorkspace
		}
		if err := s.DB.Table("runs").Create(runRowValues(item)).Error; err != nil {
			t.Fatal(err)
		}
	}
	until := now.Add(time.Minute)
	if err := s.DB.Create(&WorkspaceCheckpoint{RunID: prefix + "busy", LastUsedAt: now, LeaseUntil: &until}).Error; err != nil {
		t.Fatal(err)
	}
	check := func(peer string, when time.Time, want ...string) {
		t.Helper()
		got, err := s.WorkspaceHandoffs(t.Context(), ids, peer, when)
		if err != nil {
			t.Fatal(err)
		}
		for i := range want {
			want[i] = prefix + want[i]
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("peer=%q got %v, want %v", peer, got, want)
		}
	}
	check("a", now, "peer")
	check("a", now.Add(2*time.Minute), "peer", "busy", "edit")
	check("", now, "peer", "self", "expired", "waiting")
}
