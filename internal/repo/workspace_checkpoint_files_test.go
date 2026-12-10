package repo

import (
	"agentflow/internal/domain"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"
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
	if err := store.PruneRunStorageFiles(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("retired archive still present: %v", err)
	}
	assertArchive(legacy)
}

// A capture can outlive its lease heartbeat. Publishing covers the archive,
// not the capture, so the holder keeps the publish and a takeover refuses it.
func TestWorkspaceCheckpointFilesPublishWithLapsedLease(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	base := t.TempDir()
	root := filepath.Join(base, "workspaces")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfigureWorkspaceCheckpointDirectory(filepath.Join(base, "checkpoints"), root); err != nil {
		t.Fatal(err)
	}
	runID := "checkpoint-file-lapsed"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	token, err := store.BeginWorkspaceUse(runID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	lapse := func() {
		if err := store.DB.Model(&WorkspaceCheckpoint{}).Session(&gorm.Session{SkipHooks: true}).Where("run_id = ?", runID).
			Update("lease_until", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
	}
	write := func(token, content string) error {
		return store.SaveCapturedWorkspaceCheckpoint(t.Context(), runID, token, func(file *os.File) error {
			_, err := file.Write([]byte(content))
			return err
		})
	}
	// The capture outlives the lease heartbeat.
	lapse()
	if err := write(token, "slow capture"); err != nil {
		t.Fatalf("publish after the lease lapsed: %v", err)
	}
	meta, _ := store.WorkspaceCheckpoint(runID)
	if meta.LeaseUntil == nil || !meta.LeaseUntil.After(time.Now().UTC()) {
		t.Fatalf("published lease still lapsed: %v", meta.LeaseUntil)
	}
	// Another holder takes over after the next lapse; the first holder's
	// late publish must not overwrite it.
	lapse()
	taker, err := store.BeginWorkspaceUse(runID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if err := write(token, "late capture"); !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatalf("late publish after takeover: %v", err)
	}
	if err := write(taker, "taken tree"); err != nil {
		t.Fatalf("takeover publish: %v", err)
	}
	got, err := store.WorkspaceCheckpointArchive(runID)
	if err != nil || string(got) != "taken tree" {
		t.Fatalf("restore: %q %v", got, err)
	}
}

// The engine captures into a staging file and then publishes it; the merge of
// the file-backed store with the retryable-save flow must keep pooling and
// reusing unchanged archives through that entry point.
func TestWorkspaceCheckpointFilesPublishStagingFile(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	base := t.TempDir()
	root := filepath.Join(base, "workspaces")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfigureWorkspaceCheckpointDirectory(filepath.Join(base, "checkpoints"), root); err != nil {
		t.Fatal(err)
	}
	runID := "checkpoint-file-staging"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	token, err := store.BeginWorkspaceUse(runID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	write := func(token string, content []byte) error {
		file, err := store.CreateWorkspaceCheckpointTempFile()
		if err != nil {
			return err
		}
		defer func() { file.Close(); os.Remove(file.Name()) }()
		if _, err := file.Write(content); err != nil {
			return err
		}
		return store.PublishWorkspaceCheckpointFile(t.Context(), runID, token, file)
	}
	firstContent := bytes.Repeat([]byte("staged archive"), 128)
	if err := write(token, firstContent); err != nil {
		t.Fatal(err)
	}
	first, _ := store.WorkspaceCheckpoint(runID)
	if !isWorkspaceCheckpointFileID(first.ArchiveID) || first.ArchiveBytes != int64(len(firstContent)) {
		t.Fatalf("staged checkpoint manifest: %+v", first)
	}
	got, err := store.WorkspaceCheckpointArchive(runID)
	if err != nil || !bytes.Equal(got, firstContent) {
		t.Fatalf("staged archive did not round trip: %d, %v", len(got), err)
	}
	if err := write(token, firstContent); err != nil {
		t.Fatal(err)
	}
	if reused, _ := store.WorkspaceCheckpoint(runID); reused.ArchiveID != first.ArchiveID {
		t.Fatal("an unchanged staged checkpoint created a second archive")
	}
	changed := append(append([]byte{}, firstContent...), []byte("late edit")...)
	if err := write(token, changed); err != nil {
		t.Fatal(err)
	}
	second, _ := store.WorkspaceCheckpoint(runID)
	if second.ArchiveID == first.ArchiveID {
		t.Fatal("a changed staged checkpoint reused the old archive")
	}
	if got, err := store.WorkspaceCheckpointArchive(runID); err != nil || !bytes.Equal(got, changed) {
		t.Fatalf("changed staged archive did not round trip: %d, %v", len(got), err)
	}
}
