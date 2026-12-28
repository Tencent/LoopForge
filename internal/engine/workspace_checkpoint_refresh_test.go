package engine

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentflow/internal/repo"
)

func finishCheckpointTurn(t *testing.T, e *Engine, id string, async bool) repo.WorkspaceCheckpoint {
	t.Helper()
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	if async {
		done, err := e.EndConversationWorkspaceUseAsync(t.Context(), id, token)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("save did not finish")
		}
	} else if err := e.EndConversationWorkspaceUse(t.Context(), id, token); err != nil {
		t.Fatal(err)
	}
	m, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || m.SavedAt == nil || m.SavedAt.Before(m.LastUsedAt) || m.SHA256 == "" || m.ArchiveID == "" || m.LeaseToken != "" || m.Error != "" || m.SaveFailures != 0 || m.SaveRetryAt != nil {
		t.Fatalf("unexpected save state: %+v", m)
	}
	if _, err := e.repo.WorkspaceCheckpointArchive(id); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWorkspaceCheckpointRepeatTurnReusesVerifiedChunks(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	orig := finishCheckpointTurn(t, e, id, false)
	old := time.Now().UTC().Add(-2 * time.Hour)
	retry := old.Add(time.Minute)
	if err := e.repo.DB.Model(&repo.WorkspaceCheckpoint{}).Where("run_id = ?", id).Updates(map[string]any{"saved_at": old, "error": "interrupted", "save_failures": 1, "save_retry_at": retry}).Error; err != nil {
		t.Fatal(err)
	}
	for _, async := range []bool{false, true} {
		m := finishCheckpointTurn(t, e, id, async)
		if m.ArchiveID != orig.ArchiveID || m.SHA256 != orig.SHA256 || !m.SavedAt.After(old) {
			t.Fatalf("unchanged archive replaced or not refreshed: %+v", m)
		}
	}
	if err := os.WriteFile(filepath.Join(e.RunWorkspace(id), "README.md"), []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := finishCheckpointTurn(t, e, id, true)
	if changed.ArchiveID == orig.ArchiveID || changed.SHA256 == orig.SHA256 {
		t.Fatal("changed content was not published")
	}
}

func TestWorkspaceCheckpointRepeatTurnRepairsCorruptArchive(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	orig := finishCheckpointTurn(t, e, id, false)
	if err := e.repo.DB.Table("run_workspace_checkpoint_chunks").Where("run_id = ? AND archive_id = ?", id, orig.ArchiveID).Update("data", []byte("corrupt")).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := e.repo.WorkspaceCheckpointArchive(id); err == nil {
		t.Fatal("expected broken archive")
	}
	fixed := finishCheckpointTurn(t, e, id, false)
	if fixed.ArchiveID == orig.ArchiveID || fixed.SHA256 != orig.SHA256 {
		t.Fatal("reused corrupt chunks")
	}
}

func TestWorkspaceCheckpointRefreshRequiresCurrentManifestAndLease(t *testing.T) {
	t.Parallel()
	e, id := checkpointFixture(t)
	orig := finishCheckpointTurn(t, e, id, false)
	token, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	save, err := e.repo.HandoffWorkspaceUseToSave(id, token, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	current, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || current.LeaseToken != save {
		t.Fatal("missing background lease")
	}
	reject := func(m repo.WorkspaceCheckpoint, now time.Time) {
		t.Helper()
		if err := e.repo.RefreshVerifiedWorkspaceCheckpoint(m, now); !errors.Is(err, repo.ErrWorkspaceInUse) {
			t.Fatalf("stale refresh: %v", err)
		}
	}
	reject(current, current.LeaseUntil.Add(time.Second))
	stale := current
	stale.ArchiveID += "-old"
	reject(stale, time.Now().UTC())
	stale = current
	stale.SHA256 = "other"
	reject(stale, time.Now().UTC())
	foreground, err := e.BeginConversationWorkspaceUse(id)
	if err != nil {
		t.Fatal(err)
	}
	reject(current, time.Now().UTC())
	after, ok := e.repo.WorkspaceCheckpoint(id)
	if !ok || after.LeaseToken != foreground || !after.SavedAt.Equal(*orig.SavedAt) || after.ArchiveID != orig.ArchiveID {
		t.Fatal("old save disturbed new lease")
	}
	if err := e.repo.FinishWorkspaceUse(id, foreground, time.Now().UTC(), nil, ""); err != nil {
		t.Fatal(err)
	}
}
