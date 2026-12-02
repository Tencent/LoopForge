package repo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

type memoryArtifactObjects map[string][]byte

func (m memoryArtifactObjects) Put(_ context.Context, key string, body io.ReadSeeker, _ int64) error {
	var err error
	m[key], err = io.ReadAll(body)
	return err
}

type failingArtifactObjects struct {
	memoryArtifactObjects
	putError    error
	deleteError error
}

func (m *failingArtifactObjects) Put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	return errors.Join(m.memoryArtifactObjects.Put(ctx, key, body, size), m.putError)
}

func (m *failingArtifactObjects) Delete(ctx context.Context, key string) error {
	if m.deleteError != nil {
		return m.deleteError
	}
	return m.memoryArtifactObjects.Delete(ctx, key)
}

func TestObjectStorageRetryLeavesOnlyTheCommittedArtifact(t *testing.T) {
	ctx := t.Context()
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	now := time.Now().UTC()
	const runID, blobID = "run-artifact-retry", "retry-blob"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	missingResponse := errors.New("response lost after upload")
	objects := &failingArtifactObjects{memoryArtifactObjects: memoryArtifactObjects{}, putError: missingResponse}
	store.SetArtifactObjectStore(objects)
	content := strings.Repeat("a", artifactObjectThreshold+1)
	if _, err := store.SaveArtifactBlob(ctx, runID, blobID, strings.NewReader(content)); !errors.Is(err, missingResponse) {
		t.Fatalf("interrupted upload: %v", err)
	}
	if _, err := store.ArtifactBlob(ctx, runID, blobID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("an unconfirmed upload published a manifest: %v", err)
	}
	var ticket runArtifactObjectCleanupRow
	if err := store.DB.Take(&ticket).Error; err != nil || len(objects.memoryArtifactObjects[ticket.ObjectKey]) != len(content) {
		t.Fatalf("an interrupted upload requires a cleanup ticket: %v", err)
	}
	objects.putError = nil
	if _, err := store.SaveArtifactBlob(ctx, runID, blobID, strings.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if err := store.DB.Model(&ticket).Update("delete_at", now.Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	objects.deleteError = errors.New("object store temporarily unavailable")
	if err := store.SweepArtifactObjects(ctx); !errors.Is(err, objects.deleteError) {
		t.Fatalf("object cleanup should report the failed attempt: %v", err)
	}
	objects.deleteError = nil
	// A failed attempt is postponed; make it due again for the next sweep.
	if err := store.DB.Model(&ticket).Update("delete_at", now.Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.SweepArtifactObjects(ctx); err != nil {
		t.Fatal(err)
	}
	if _, exists := objects.memoryArtifactObjects[ticket.ObjectKey]; exists || len(objects.memoryArtifactObjects) != 1 {
		t.Fatal("cleanup deleted the wrong upload or left an abandoned object")
	}
	_, body, err := store.OpenArtifactBlob(ctx, runID, blobID)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, err := io.ReadAll(body)
	if err != nil || string(got) != content {
		t.Fatalf("retry artifact is not intact: %d bytes, %v", len(got), err)
	}
}

func (m memoryArtifactObjects) Open(_ context.Context, key string, _ int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(m[key])), nil
}

func (m memoryArtifactObjects) Delete(_ context.Context, key string) error {
	delete(m, key)
	return nil
}

func TestLargeArtifactObjectRetainsManifestAndIsCollectedAfterRunDeletion(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	now := time.Now().UTC()
	const runID = "run-artifact-object"
	if err := store.PutRun(domain.Run{ID: runID, Status: "succeeded", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	legacy, err := store.SaveArtifactBlob(t.Context(), runID, "db-blob", strings.NewReader("legacy artifact"))
	if err != nil {
		t.Fatal(err)
	}
	objects := memoryArtifactObjects{}
	store.SetArtifactObjectStore(objects)
	content := strings.Repeat("folio\n", artifactObjectThreshold/6+1)
	blob, err := store.SaveArtifactBlob(t.Context(), runID, "large-blob", strings.NewReader(content))
	if err != nil || blob.Size != int64(len(content)) || len(objects) != 1 {
		t.Fatalf("object upload = %+v, objects = %d, err = %v", blob, len(objects), err)
	}
	var chunks int64
	if err := store.DB.Model(&runArtifactBlobChunk{}).Where("run_id = ? AND blob_id = ?", runID, blob.ID).Count(&chunks).Error; err != nil || chunks != 0 {
		t.Fatalf("large object DB chunks = %d, err = %v", chunks, err)
	}
	retry, err := store.SaveArtifactBlob(t.Context(), runID, blob.ID, strings.NewReader("retry body"))
	if err != nil || retry != blob || len(objects) != 1 {
		t.Fatalf("retry = %+v, objects = %d, err = %v", retry, len(objects), err)
	}
	for id, expected := range map[string]string{blob.ID: content, legacy.ID: "legacy artifact"} {
		_, body, err := store.OpenArtifactBlob(t.Context(), runID, id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(body)
		_ = body.Close()
		if err != nil || string(got) != expected {
			t.Fatalf("download %s = %d bytes, expected %d, err = %v", id, len(got), len(expected), err)
		}
	}
	if err := store.DeleteRun(runID); err != nil {
		t.Fatal(err)
	}
	if err := store.SweepArtifactObjects(t.Context()); err != nil || len(objects) != 0 {
		t.Fatalf("remaining stored objects = %d, err = %v", len(objects), err)
	}
}

func TestFailedArtifactObjectCleanupIsPostponed(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	store.SetArtifactObjectStore(&failingArtifactObjects{memoryArtifactObjects: memoryArtifactObjects{}, deleteError: io.ErrUnexpectedEOF})
	if err := store.DB.Create(&runArtifactObjectCleanupRow{ObjectKey: "stuck", DeleteAt: time.Now().UTC().Add(-time.Minute)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.SweepArtifactObjects(t.Context()); err == nil {
		t.Fatal("a failed delete was not reported")
	}
	var ticket runArtifactObjectCleanupRow
	if err := store.DB.Where("object_key = ?", "stuck").Take(&ticket).Error; err != nil {
		t.Fatal(err)
	}
	if !ticket.DeleteAt.After(time.Now().UTC()) {
		t.Fatalf("failed ticket stays due at %v and would block later tickets", ticket.DeleteAt)
	}
}
