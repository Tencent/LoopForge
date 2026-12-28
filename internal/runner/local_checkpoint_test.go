package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Exercise the real engine, SQL manifest, Runner handler and filesystem.
// The control connection is in process so the test can inspect every RPC.
func TestRunnerLocalCheckpointRoundTrip(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testRunnerCheckpointRoundTrip(t, s)
}

func testRunnerCheckpointRoundTrip(t *testing.T, s *repo.Store) {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB", "32")
	ctx := t.Context()
	owner := "runner-local"
	check(s.PutRunner(domain.Runner{ID: owner, Name: owner, Status: domain.RunnerStatusOnline}))
	id := "local-snapshot"
	base := t.TempDir()
	root := filepath.Join(base, "runs", id, "workspace")
	note := filepath.Join(root, "note.bin")
	check(os.MkdirAll(root, 0700))
	original := make([]byte, 5<<20)
	rand.Read(original)
	check(os.WriteFile(note, original, 0600))
	check(s.PutRun(domain.Run{ID: id, Status: "succeeded", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{
		ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: owner, RunnerWorkspaceLayout: domain.RunnerWorkspaceLayoutShared,
	}}))
	e := engine.New(s, runtime.NewManager(t.TempDir()))
	daemon := func() *Daemon {
		return &Daemon{cfg: Config{DefaultWorkspaceRoot: base}, state: daemonState{RunnerID: owner}}
	}
	d := daemon()
	legacy, offline := true, false
	var payload int
	e.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, req domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
		if offline {
			return domain.RunnerWorkspaceResponse{}, errors.New("offline")
		}
		if legacy && req.Operation == domain.RunnerWorkspaceOperationCheckpointExport {
			req.CheckpointTransfer = nil
		}
		if !legacy && (len(req.Checkpoint) != 0 || req.CheckpointTransfer != nil && len(req.CheckpointTransfer.Data) > 0) {
			t.Fatal("uploaded archive")
		}
		res := d.readRunnerWorkspace(ctx, req)
		payload += len(res.Payload)
		return res, nil
	}
	save := func() error {
		token, err := e.BeginConversationWorkspaceUse(id)
		if err != nil {
			return err
		}
		return e.EndConversationWorkspaceUse(ctx, id, token)
	}
	manifest := func() repo.WorkspaceCheckpoint {
		v, ok := s.WorkspaceCheckpoint(id)
		if !ok || v.LeaseToken != "" {
			t.Fatalf("bad manifest: %+v", v)
		}
		return v
	}
	check(save())
	old := manifest()
	if old.RunnerLocal() || old.ArchiveChunks != 2 || payload < len(original) {
		t.Fatalf("legacy save: %+v, payload=%d", old, payload)
	}
	legacy = false
	payload = 0
	check(save())
	archived := manifest()
	if !archived.RunnerLocal() || archived.ArchiveBytes < int64(len(original)) || archived.ArchiveChunks != 0 || archived.ArchiveID == old.ArchiveID {
		t.Fatalf("local save: %+v", archived)
	}
	var chunks, inline int64
	check(s.DB.Table("run_workspace_checkpoint_chunks").Where("run_id = ?", id).Count(&chunks).Error)
	check(s.DB.Table("run_workspace_checkpoints").Where("run_id = ? AND archive IS NOT NULL", id).Count(&inline).Error)
	if chunks != 0 || inline != 0 {
		t.Fatalf("SQL still contains bodies: %d chunks %d inline", chunks, inline)
	}
	check(save())
	if manifest().ArchiveID != archived.ArchiveID {
		t.Fatal("identical checkpoint rewritten")
	}
	if err := s.DeregisterRunner(owner, time.Now()); !errors.Is(err, repo.ErrRunnerHasCheckpoints) {
		t.Fatalf("deregister: %v", err)
	}
	t.Setenv("LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB", "1")
	check(save()) // identical bytes still fit
	check(os.WriteFile(note, append(original, 1), 0600))
	if err := save(); err == nil || manifest().ArchiveID != archived.ArchiveID {
		t.Fatal("quota failure lost previous archive")
	}
	data, err := os.ReadFile(note)
	if err != nil || len(data) != len(original)+1 {
		t.Fatal("failed save lost original files")
	}
	t.Setenv("LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB", "32")
	check(save())
	latest := manifest()
	if latest.ArchiveID == archived.ArchiveID {
		t.Fatal("changed checkpoint not published")
	}
	check(s.DB.Table("runs").Where("id = ?", id).Update("workspace_cleaned_at", time.Now().UTC()).Error)
	check(os.RemoveAll(root))
	d = daemon() // no in-memory transfer state survives
	restore := func() error {
		token, err := e.BeginConversationWorkspaceUse(id)
		if err != nil {
			return err
		}
		defer func() { check(s.FinishWorkspaceUse(id, token, time.Now().UTC(), nil, "")) }()
		return e.EnsureConversationWorkspace(ctx, id, token)
	}
	offline = true
	if restore() == nil {
		t.Fatal("offline restore succeeded")
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Fatal("fresh checkout silently created")
	}
	offline = false
	check(restore())
	got, err := os.ReadFile(note)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("wrong restored contents", err)
	}
	if payload > 4096 {
		t.Fatalf("unexpected wire payload %d", payload)
	}
	t.Logf("legacy chunks=%d local bytes=%d SQL chunks=%d inline=%d local RPC response bytes=%d", old.ArchiveChunks, latest.ArchiveBytes, chunks, inline, payload)
	// Age both files. A lost GC reply keeps both; only the superseded file
	// can be removed, even when the Runner was disconnected for months.
	sweep := runtime.CheckpointSweep{}
	defer sweep.Close()
	future := time.Now().Add(90 * 24 * time.Hour)
	batch := sweep.Candidates(base, owner, future)
	if len(batch) != 2 {
		t.Fatalf("expected two generations, got %d", len(batch))
	}
	released, err := s.RunnerCheckpointGarbage(ctx, owner, batch, future, 24*time.Hour)
	check(err)
	if len(released) != 1 || released[0] != archived.ArchiveID {
		t.Fatalf("unsafe deletion: %v", released)
	}
	sweep.Discard(base, owner, batch, released)
	batch = sweep.Candidates(base, owner, future.Add(2*time.Hour))
	if len(batch) != 1 || batch[0].Key != latest.ArchiveID {
		t.Fatalf("wrong surviving file: %v", batch)
	}
	check(s.DeleteRun(id))
	released, err = s.RunnerCheckpointGarbage(ctx, owner, batch, future, 0)
	check(err)
	sweep.Discard(base, owner, batch, released)
	if got := sweep.Candidates(base, owner, future.Add(4*time.Hour)); len(got) != 0 {
		t.Fatal("deleted run leaked archive")
	}
	check(s.DeregisterRunner(owner, time.Now()))
}
