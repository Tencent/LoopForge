package repo

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

type memoryArtifactObjects map[string][]byte

func (m memoryArtifactObjects) Put(_ context.Context, key string, body io.ReadSeeker, _ int64) error {
	var err error
	m[key], err = io.ReadAll(body)
	return err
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
