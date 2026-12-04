package repo

import (
	"agentflow/internal/domain"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkspaceCheckpointFilesRestoreReuseAndProtectPreviousArchive(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	runID := "checkpoint-file-fixture"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	token, err := store.BeginWorkspaceUse(runID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	legacy := bytes.Repeat([]byte("legacy archive"), (5<<20)/len("legacy archive"))
	if err := store.SaveWorkspaceCheckpointStream(runID, token, time.Now().UTC(), bytes.NewReader(legacy)); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "checkpoints")
	if err := store.ConfigureWorkspaceCheckpointDirectory(dir, filepath.Join(root, "workspaces")); err != nil {
		t.Fatal(err)
	}
	assertArchive := func(want []byte) {
		t.Helper()
		got, err := store.WorkspaceCheckpointArchive(runID)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("checkpoint bytes did not round trip: %d, %v", len(got), err)
		}
	}
	assertArchive(legacy)
	write := func(token string, content []byte) error {
		return store.SaveCapturedWorkspaceCheckpoint(t.Context(), runID, token, func(file *os.File) error {
			_, err := file.Write(content)
			return err
		})
	}
	if err := write(token, legacy); err != nil {
		t.Fatal(err)
	}
	first, _ := store.WorkspaceCheckpoint(runID)
	if !isWorkspaceCheckpointFileID(first.ArchiveID) || first.ArchiveChunks != 0 || first.ArchiveBytes != int64(len(legacy)) {
		t.Fatalf("file checkpoint manifest: %+v", first)
	}
	var count int64
	if err := store.DB.Model(&workspaceCheckpointChunk{}).Where("run_id = ?", runID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("legacy chunks after conversion: %d, %v", count, err)
	}
	if err := write(token, legacy); err != nil {
		t.Fatal(err)
	}
	if reused, _ := store.WorkspaceCheckpoint(runID); reused.ArchiveID != first.ArchiveID {
		t.Fatal("an unchanged checkpoint created a second archive")
	}
	wantFailure := errors.New("capture stopped")
	if err := store.SaveCapturedWorkspaceCheckpoint(t.Context(), runID, token, func(file *os.File) error {
		if _, err := file.Write([]byte("partial")); err != nil {
			return err
		}
		return wantFailure
	}); !errors.Is(err, wantFailure) {
		t.Fatalf("interrupted capture returned %v", err)
	}
	if err := write("stale", []byte("not publishable")); !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("stale publisher returned %v", err)
	}
	assertArchive(legacy)
	file := filepath.Join(dir, first.ArchiveID+workspaceCheckpointFileSuffix)
	if err := os.WriteFile(file, bytes.Repeat([]byte{1}, len(legacy)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.WorkspaceCheckpointArchive(runID); err == nil {
		t.Fatal("accepted a same-size corrupt archive")
	}
	if err := write(token, legacy); err != nil {
		t.Fatal(err)
	}
	second, _ := store.WorkspaceCheckpoint(runID)
	if second.ArchiveID == first.ArchiveID {
		t.Fatal("a new save reused the corrupt archive")
	}
	assertArchive(legacy)
	older := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{file, filepath.Join(dir, second.ArchiveID+workspaceCheckpointFileSuffix)} {
		if err := os.Chtimes(name, older, older); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.PruneWorkspaceCheckpointFiles(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("retired archive still present: %v", err)
	}
	assertArchive(legacy)
}
