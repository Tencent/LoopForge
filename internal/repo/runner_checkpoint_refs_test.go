package repo

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerCheckpointRetention(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	testRunnerCheckpointRetention(t, s)
}

func testRunnerCheckpointRetention(t *testing.T, s *Store) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	owner := "retention-runner"
	check(s.PutRunner(domain.Runner{ID: owner, Name: owner, Status: domain.RunnerStatusOnline}))
	now := time.Now().UTC()
	future := now.Add(30 * 24 * time.Hour)
	active := future.Add(time.Hour)
	cutoff := 7 * 24 * time.Hour
	var batch []domain.RunnerCheckpointCandidate
	for _, id := range []string{"done", "waiting", "failed", "workspace", "follow", "dirty", "held", "retry", "recent", "chat", "child", "editing", "pending", "busy"} {
		run := domain.Run{ID: id, Status: "succeeded", Nodes: map[string]*domain.NodeRun{}, ExecutionContext: domain.TelemetryContext{ExecutionMode: domain.ExecutionModeRunner, ExecutionRunnerID: owner}}
		check(s.PutRun(run))
		token, err := s.BeginWorkspaceUse(id, now)
		check(err)
		ref := domain.WorkspaceCheckpointTransfer{LocalKey: domain.NewRunnerCheckpointKey(owner), SHA256: strings.Repeat("a", 64), Size: 19}
		if err := s.PublishRunnerCheckpoint(id, owner, "wrong-lease", ref, now); !errors.Is(err, ErrWorkspaceInUse) {
			t.Fatalf("lost lease: %v", err)
		}
		if err := s.PublishRunnerCheckpoint(id, "other", token, ref, now); err == nil {
			t.Fatal("wrong owner")
		}
		check(s.PublishRunnerCheckpoint(id, owner, token, ref, now))
		check(s.FinishWorkspaceUse(id, token, now, nil, ""))
		batch = append(batch, domain.RunnerCheckpointCandidate{RunID: id, Key: ref.LocalKey})
		values := map[string]any{"workspace_cleaned_at": now, "updated_at": now}
		cp := map[string]any{"follow_up": false, "last_used_at": now}
		switch id {
		case "waiting", "failed":
			values["status"] = id
		case "workspace":
			values["kind"] = domain.RunKindWorkspace
		case "follow":
			cp["follow_up"] = true
		case "dirty":
			values["workspace_cleaned_at"] = nil
		case "held":
			cp["lease_until"] = active
		case "retry":
			cp["save_retry_at"] = now
		case "recent":
			cp["last_used_at"] = future
		case "chat":
			_, err := s.EnsureRunAssistantSession(id, "p", "chat", 1)
			check(err)
		case "child":
			values["quota_parent_run_id"] = "parent"
		case "editing":
			values["workspace_edit_until"] = active
		case "pending":
			values["workspace_cleanup_not_before"] = active
		case "busy":
			values["lease_until"] = active
		}
		check(s.DB.Table("runs").Where("id = ?", id).Updates(values).Error)
		check(s.DB.Model(&WorkspaceCheckpoint{}).Where("run_id = ?", id).Updates(cp).Error)
	}
	expectNone := func(candidates []domain.RunnerCheckpointCandidate, retention time.Duration) {
		t.Helper()
		keys, err := s.RunnerCheckpointGarbage(ctx, owner, candidates, future, retention)
		check(err)
		if len(keys) != 0 {
			t.Fatalf("unexpected deletion %v", keys)
		}
	}
	expectNone(batch, 0)
	expectNone([]domain.RunnerCheckpointCandidate{{RunID: "held", Key: domain.NewRunnerCheckpointKey(owner)}}, cutoff)
	expectNone([]domain.RunnerCheckpointCandidate{batch[0], {RunID: "bogus", Key: domain.NewRunnerCheckpointKey("other")}}, cutoff)
	expectNone(make([]domain.RunnerCheckpointCandidate, domain.RunnerCheckpointBatch+1), cutoff)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if keys, err := s.RunnerCheckpointGarbage(canceled, owner, batch, future, cutoff); len(keys) != 0 || err == nil {
		t.Fatalf("failed query: %v, %v", keys, err)
	}
	keys, err := s.RunnerCheckpointGarbage(ctx, owner, batch, future, cutoff)
	check(err)
	if len(keys) != 1 || keys[0] != batch[0].Key {
		t.Fatalf("wrong expiration: %v", keys)
	}
	if _, err := s.OpenWorkspaceCheckpointArchive("done"); !errors.Is(err, ErrCheckpointExpired) {
		t.Fatalf("expired read: %v", err)
	}
	// A lost response is safe to repeat. All other rows remain readable on their owner.
	again, err := s.RunnerCheckpointGarbage(ctx, owner, batch, future, cutoff)
	check(err)
	if len(again) != 1 || again[0] != keys[0] {
		t.Fatalf("lost reply: %v", again)
	}
	for _, c := range batch[1:] {
		meta, ok := s.WorkspaceCheckpoint(c.RunID)
		if !ok || meta.ArchiveID != c.Key {
			t.Fatal("lost", c.RunID)
		}
	}
}
