package repo

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

func TestArtifactFilesPreserveLegacyUploadsAndReclaimDeletedRuns(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const runID = "file-artifact-run"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveArtifactBlob(t.Context(), runID, "legacy", strings.NewReader("legacy chunks")); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "files")
	if err := store.ConfigureWorkspaceCheckpointDirectory(dir, filepath.Join(root, "workspaces")); err != nil {
		t.Fatal(err)
	}
	assertRead := func(id, want string) {
		t.Helper()
		_, body, err := store.OpenArtifactBlob(t.Context(), runID, id)
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		var got bytes.Buffer
		if _, err := io.Copy(&got, body); err != nil || got.String() != want {
			t.Fatalf("read %s returned %d bytes, want %d: %v", id, got.Len(), len(want), err)
		}
	}
	assertRead("legacy", "legacy chunks")
	if _, err := store.SaveArtifactBlob(t.Context(), runID, "new", interruptedArtifactBody{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("interrupted write returned %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("interrupted write left files: %v, %v", entries, err)
	}
	content := strings.Repeat("a", artifactBlobChunkBytes) + "\x00\xff"
	blob, err := store.SaveArtifactBlob(t.Context(), runID, "new", strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := store.SaveArtifactBlob(t.Context(), runID, "new", interruptedArtifactBody{})
	if err != nil || replayed != blob {
		t.Fatalf("artifact replay read the body or changed its manifest: %v", err)
	}
	if _, err := store.SaveArtifactBlob(t.Context(), runID, "empty", strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	assertRead("empty", "")
	assertRead("new", content)
	var chunks int64
	if err := store.DB.Model(&runArtifactBlobChunk{}).Where("run_id = ? AND blob_id = ?", runID, "new").Count(&chunks).Error; err != nil || chunks != 0 {
		t.Fatalf("artifact payload persisted to MySQL chunks: %d, %v", chunks, err)
	}
	var manifest runArtifactBlobRow
	if err := store.DB.Where("run_id = ? AND id = ?", runID, "new").Take(&manifest).Error; err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, manifest.FileID+runArtifactFileSuffix)
	if err := os.WriteFile(path, bytes.Repeat([]byte{1}, len(content)), 0600); err != nil {
		t.Fatal(err)
	}
	_, body, err := store.OpenArtifactBlob(t.Context(), runID, "new")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, body)
	body.Close()
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("stream accepted same-size corruption: %v", err)
	}
	now := time.Now()
	if err := os.Chtimes(path, now.Add(-2*time.Hour), now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := store.PruneRunStorageFiles(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("sweep removed a referenced artifact: %v", err)
	}
	if err := store.DeleteRun(runID); err != nil {
		t.Fatal(err)
	}
	if err := store.PruneRunStorageFiles(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("sweep left an unreferenced artifact: %v", err)
	}
	if _, err := store.SaveArtifactBlob(t.Context(), runID, "new", strings.NewReader(content)); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("upload published after deletion: %v", err)
	}
}

func TestArtifactBlobInterruptedUploadRestartsCleanly(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const runID = "upload-run"
	id := domain.RunnerOutputBlobID("task", "plan.md")
	content := strings.Repeat("a", artifactBlobChunkBytes) + "\x00\xff"
	interrupted := io.MultiReader(strings.NewReader(content), interruptedArtifactBody{})
	if _, err := store.SaveArtifactBlob(t.Context(), runID, id, interrupted); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("interrupted upload returned %v", err)
	}
	if _, err := store.ArtifactBlob(t.Context(), runID, id); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("incomplete upload left a committed reference: %v", err)
	}
	blob, err := store.SaveArtifactBlob(t.Context(), runID, id, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := store.SaveArtifactBlob(t.Context(), runID, id, strings.NewReader("another body"))
	if err != nil || replayed != blob || blob.Size != int64(len(content)) {
		t.Fatalf("blob=%+v replayed=%+v err=%v", blob, replayed, err)
	}
	_, body, err := store.OpenArtifactBlob(t.Context(), runID, id)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, err := io.ReadAll(body)
	if err != nil || string(got) != content {
		t.Fatalf("read %d bytes, want %d: %v", len(got), len(content), err)
	}
}

type interruptedArtifactBody struct{}

func (interruptedArtifactBody) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}
