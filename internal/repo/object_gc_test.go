package repo

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"agentflow/internal/objectstore/s3test"
)

func TestObjectArchiveLifecycle(t *testing.T) {
	bucket := s3test.Start(t)
	s := queryTestStore(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	data := bytes.Repeat([]byte("archive\x00"), (4<<20)/8+1)
	sha := objectstore.Digest(data)
	run := domain.Run{ID: "archive-1", Status: "succeeded", WorkflowID: "test", CreatedAt: time.Now().UTC()}
	check(s.PutRun(run))
	// Old data remains usable and local. Reading or retrying it with the
	// provider enabled must not silently publish it.
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	_, err := s.SaveArtifactBlob(ctx, run.ID, "old", bytes.NewReader(data))
	check(err)
	check(s.PutPreviewBlob(sha, data))
	t.Setenv("AGENTFLOW_S3_MODE", "write")
	read := func(id string) {
		t.Helper()
		b, src, err := s.OpenArtifactBlob(ctx, run.ID, id)
		check(err)
		got, err := io.ReadAll(src)
		check(err)
		check(src.Close())
		if b.SHA256 != sha || !bytes.Equal(got, data) {
			t.Fatal("artifact mismatch")
		}
	}
	read("old")
	_, err = s.SaveArtifactBlob(ctx, run.ID, "old", bytes.NewReader(data))
	check(err)
	check(s.PutPreviewBlob(sha, data))
	if bucket.Count() != 0 {
		t.Fatal("implicitly uploaded old data")
	}
	for _, apply := range []bool{false, true} {
		_, err = s.TransferArtifact(ctx, run.ID, "old", "migrate", apply)
		check(err)
		_, err = s.TransferPreview(ctx, sha, "migrate", apply)
		check(err)
		if !apply && bucket.Count() != 0 {
			t.Fatal("dry run mutated bucket")
		}
	}
	read("old")
	var chunks int64
	check(s.DB.Model(&runArtifactBlobChunk{}).Where("run_id = ?", run.ID).Count(&chunks).Error)
	if chunks != 0 {
		t.Fatal("SQL chunks not reclaimed")
	}
	var row previewBlobRow
	check(s.DB.Where("sha256 = ?", sha).Take(&row).Error)
	if len(row.Content) != 0 || row.ObjectToken == "" {
		t.Fatal("preview not offloaded")
	}
	_, err = s.TransferArtifact(ctx, run.ID, "old", "verify", false)
	check(err)
	_, err = s.TransferPreview(ctx, sha, "verify", false)
	check(err)
	bucket.Corrupt(true)
	if _, _, ok := s.PreviewBlob(sha); ok {
		t.Fatal("served corrupt object")
	}
	if _, err = s.TransferArtifact(ctx, run.ID, "old", "restore", true); !errors.Is(err, objectstore.ErrIntegrity) {
		t.Fatal("accepted corruption", err)
	}
	bucket.Corrupt(false)
	_, err = s.TransferArtifact(ctx, run.ID, "old", "restore", true)
	check(err)
	_, err = s.TransferPreview(ctx, sha, "restore", true)
	check(err)
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	read("old")
	if got, _, ok := s.PreviewBlob(sha); !ok || !bytes.Equal(got, data) {
		t.Fatal("restore mismatch")
	}
	if n, err := CollectObjects(ctx, s.DB, true); err != nil || n != 2 || bucket.Count() != 0 {
		t.Fatalf("restore GC %d %v", n, err)
	}
	check(s.DeletePreviewBlob(sha))
	t.Setenv("AGENTFLOW_S3_MODE", "write")
	_, err = s.SaveArtifactBlob(ctx, run.ID, "new", bytes.NewReader(data))
	check(err)
	check(s.PutPreviewBlob(sha, data))
	if bucket.Count() != 2 {
		t.Fatalf("new objects %d", bucket.Count())
	}
	read("new")
	if got, _, ok := s.PreviewBlob(sha); !ok || !bytes.Equal(got, data) {
		t.Fatal("remote preview mismatch")
	}
	check(s.DeletePreviewBlob(sha))
	check(s.DeleteRun(run.ID))
	if n, err := CollectObjects(ctx, s.DB, false); err != nil || n != 2 || bucket.Count() != 2 {
		t.Fatalf("dry GC %d %v", n, err)
	}
	bucket.Deny(true)
	if _, err := CollectObjects(ctx, s.DB, true); err == nil {
		t.Fatal("ignored delete error")
	}
	bucket.Deny(false)
	if n, err := CollectObjects(ctx, s.DB, true); err != nil || n != 2 || bucket.Count() != 0 {
		t.Fatalf("delete GC %d %v", n, err)
	}
	t.Logf("legacy and remote preview + run artifact verified, restored and removed, %d logical bytes per object", len(data))
}
