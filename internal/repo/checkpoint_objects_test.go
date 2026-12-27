package repo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"agentflow/internal/objectstore/s3test"
	"gorm.io/gorm"
)

func checkpointObjectFixture(t *testing.T) (*Store, string, string) {
	t.Helper()
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	id := "checkpoint-objects"
	if err = st.PutRun(domain.Run{ID: id, Status: "succeeded", Nodes: map[string]*domain.NodeRun{}}); err != nil {
		t.Fatal(err)
	}
	token, err := st.BeginWorkspaceUse(id, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return st, id, token
}

func TestCheckpointObjectsMixedStorageAndRecovery(t *testing.T) {
	s, id, token := checkpointObjectFixture(t)
	ctx := t.Context()
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "")
	data := bytes.Repeat([]byte("01234567"), (1<<20)+1)
	save := func() error {
		return s.SaveWorkspaceCheckpointStreamContext(ctx, id, token, time.Now().UTC(), bytes.NewReader(data))
	}
	read := func() error {
		input, err := s.OpenWorkspaceCheckpointArchiveContext(ctx, id)
		if err != nil {
			return err
		}
		defer input.Close()
		b, err := io.ReadAll(input)
		if err == nil && !bytes.Equal(b, data) {
			t.Fatal("archive changed")
		}
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(save())
	bucket := s3test.Start(t)
	move := func(restore, apply bool, limit, want int) {
		t.Helper()
		got, err := s.MoveCheckpointParts(ctx, restore, limit, apply)
		if err != nil || got != want {
			t.Fatalf("moved %d, want %d: %v", got, want, err)
		}
	}
	move(false, false, 1, 1)
	if bucket.Count() != 0 || bucket.Reads() != 0 {
		t.Fatal("preview contacted storage")
	}
	move(false, true, 1, 1)
	must(read())
	move(false, true, 10, 1)
	report, err := s.CheckpointStorage(ctx)
	must(err)
	if report.SQLBytes != 8 || report.SQLParts != 1 || report.ObjectParts != 2 || bucket.Count() != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	must(read())
	t.Setenv("AGENTFLOW_S3_PREFIX", "other")
	if !errors.Is(read(), objectstore.ErrUnavailable) {
		t.Fatal("destination mismatch accepted")
	}
	t.Setenv("AGENTFLOW_S3_PREFIX", "unit")
	bucket.Corrupt(true)
	if !errors.Is(read(), objectstore.ErrIntegrity) {
		t.Fatal("read corruption accepted")
	}
	if err := save(); !errors.Is(err, objectstore.ErrIntegrity) {
		t.Fatal("corrupt upload published", err)
	}
	bucket.Corrupt(false)
	must(read())
	bucket.Deny(true)
	if err := save(); !errors.Is(err, objectstore.ErrUnavailable) {
		t.Fatal("unavailable bucket accepted", err)
	}
	bucket.Deny(false)
	must(read())
	if err := s.SaveWorkspaceCheckpointStream(id, "stale", time.Now().UTC(), bytes.NewReader(data)); !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatal("lost lease accepted", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.SaveWorkspaceCheckpointStreamContext(stopped, id, token, time.Now().UTC(), bytes.NewReader(data)); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled save accepted", err)
	}
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	if _, err := s.MoveCheckpointParts(ctx, false, 1, true); err == nil {
		t.Fatal("offload allowed while draining")
	}
	move(true, false, 10, 2)
	bucket.Corrupt(true)
	if _, err := s.MoveCheckpointParts(ctx, true, 10, true); !errors.Is(err, objectstore.ErrIntegrity) {
		t.Fatal("corrupt restore accepted", err)
	}
	bucket.Corrupt(false)
	move(true, true, 1, 1)
	must(read())
	move(true, true, 10, 1)
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "")
	must(read())
	report, err = s.CheckpointStorage(ctx)
	must(err)
	if report.SQLBytes != int64(len(data)) || report.ObjectParts != 0 || report.PendingCleanup != 4 {
		t.Fatalf("restore report: %+v", report)
	}
}

func TestCheckpointObjectsQueueOnlyUnreferencedGenerations(t *testing.T) {
	s, id, token := checkpointObjectFixture(t)
	bucket := s3test.Start(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	publish := func() {
		must(s.SaveWorkspaceCheckpointStreamContext(ctx, id, token, time.Now().UTC(), bytes.NewReader(bytes.Repeat([]byte("x"), 8192))))
	}
	publish()
	var live workspaceCheckpointChunk
	must(s.DB.Where("run_id=?", id).Take(&live).Error)
	// A misplaced deletion record must not be able to delete a live object.
	must(s.DB.Create(&pendingObjectRow{RunID: id, Token: live.ObjectToken, Identity: live.objectID(), Due: time.Now().UTC().Add(-time.Minute)}).Error)
	if _, err := s.CollectCheckpointObjects(ctx, 10, true); !errors.Is(err, errObjectReferenced) || bucket.Count() != 1 {
		t.Fatal("live generation was not protected", err)
	}
	must(s.DB.Where("token=?", live.ObjectToken).Delete(&pendingObjectRow{}).Error)
	publish()
	if bucket.Count() != 2 {
		t.Fatal("previous generation discarded without grace")
	}
	if n, err := s.CollectCheckpointObjects(ctx, 10, true); err != nil || n != 0 {
		t.Fatal("premature collection", n, err)
	}
	var old pendingObjectRow
	must(s.DB.Where("run_id=?", id).Take(&old).Error)
	if time.Until(old.Due) < checkpointObjectGrace-time.Minute {
		t.Fatal("grace interval too short")
	}
	must(s.SaveWorkspaceCheckpoint(id, token, time.Now().UTC(), []byte("inline")))
	publish()
	must(s.FinishWorkspaceUse(id, token, time.Now().UTC(), nil, ""))
	must(s.DeleteRun(id))
	if bucket.Count() != 3 {
		t.Fatal("unexpected upload count")
	}
	expire := func() {
		must(s.DB.Model(&pendingObjectRow{}).Where("run_id=?", id).Update("due", time.Now().UTC().Add(-time.Minute)).Error)
	}
	expire()
	collect := func(limit int, apply bool, expected, remain int) {
		t.Helper()
		if n, err := s.CollectCheckpointObjects(ctx, limit, apply); err != nil || n != expected || bucket.Count() != remain {
			t.Fatalf("collected=%d want=%d remaining=%d expected=%d error=%v", n, expected, bucket.Count(), remain, err)
		}
	}
	t.Setenv("AGENTFLOW_S3_PREFIX", "other")
	collect(10, true, 0, 3)
	t.Setenv("AGENTFLOW_S3_PREFIX", "unit")
	collect(10, false, 3, 3)
	bucket.Deny(true)
	if _, err := s.CollectCheckpointObjects(ctx, 1, true); err == nil {
		t.Fatal("permission error lost")
	}
	bucket.Deny(false)
	expire()
	collect(1, true, 1, 2)
	collect(10, true, 2, 0)
	collect(10, true, 0, 0)
}

func TestCheckpointObjectsInterruptedUploadPreservesPublishedArchive(t *testing.T) {
	s, id, token := checkpointObjectFixture(t)
	bucket := s3test.Start(t)
	old := []byte("old inline")
	if err := s.SaveWorkspaceCheckpoint(id, token, time.Now().UTC(), old); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWorkspaceCheckpointStream(id, token, time.Now().UTC(), &checkpointFailingReader{remaining: workspaceCheckpointChunkBytes + 10}); err == nil {
		t.Fatal("interrupted capture published")
	}
	if got, err := s.WorkspaceCheckpointArchive(id); err != nil || !bytes.Equal(old, got) {
		t.Fatal("old archive lost", err)
	}
	if n, err := s.CollectCheckpointObjects(t.Context(), 1, true); err != nil || n != 0 || bucket.Count() != 1 {
		t.Fatal("unexpected provisional cleanup", n, err)
	}
	if err := s.DB.Model(&pendingObjectRow{}).Where("run_id=?", id).Update("due", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if n, err := s.CollectCheckpointObjects(t.Context(), 1, true); err != nil || n != 1 || bucket.Count() != 0 {
		t.Fatal("failed provisional cleanup", n, err)
	}
}

func TestCheckpointObjectCommitReply(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s3test.Start(t)
	t.Setenv("AGENTFLOW_S3_MIN_BYTES", "1")
	checkpointPublishCommitError(t, s)
}

// Interleave a new lease holder between two reads of the first stream. The
// first 4 MiB part is already verified at this point and must stay unclaimed.
func TestCheckpointObjectsReplacedWriterCannotPublish(t *testing.T) {
	s, id, first := checkpointObjectFixture(t)
	bucket := s3test.Start(t)
	ctx, stop := context.WithTimeout(t.Context(), 15*time.Second)
	defer stop()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	done := make(chan error, 1)
	go func() {
		err := s.SaveWorkspaceCheckpointStreamContext(ctx, id, first, time.Now().UTC(), reader)
		reader.CloseWithError(err)
		done <- err
	}()
	if _, err := writer.Write(make([]byte, workspaceCheckpointChunkBytes)); err != nil {
		t.Fatal(err)
	}
	// A write to the next chunk completes only after the previous chunk was
	// appended. Leave the remainder of this read blocked until the lease changes.
	if _, err := writer.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	if bucket.Count() != 1 {
		t.Fatal("first chunk was not staged")
	}
	if err := s.FinishWorkspaceUse(id, first, time.Now().UTC(), nil, ""); err != nil {
		t.Fatal(err)
	}
	second, err := s.BeginWorkspaceUse(id, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	winner := bytes.Repeat([]byte("winner"), 100)
	if err = s.SaveWorkspaceCheckpointStreamContext(ctx, id, second, time.Now().UTC(), bytes.NewReader(winner)); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	select {
	case err := <-done:
		if !errors.Is(err, ErrWorkspaceInUse) {
			t.Fatal("old writer did not lose lease", err)
		}
	case <-ctx.Done():
		t.Fatal("late writer did not stop")
	}
	got, err := s.WorkspaceCheckpointArchive(id)
	if err != nil || !bytes.Equal(got, winner) {
		t.Fatal("late writer replaced a committed manifest", err)
	}
	report, err := s.CheckpointStorage(ctx)
	if err != nil || report.PendingCleanup != 1 || report.ObjectParts != 1 {
		t.Fatalf("unexpected cleanup state: %+v %v", report, err)
	}
}

// A foreground browser operation may take over from an asynchronous save.
// Interrupt it before publication, including in the SQL-only deployment.
func TestCheckpointSaveCanceledDuringPublication(t *testing.T) {
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "")
	st, id, token := checkpointObjectFixture(t)
	previous := []byte("previous")
	if err := st.SaveWorkspaceCheckpointStream(id, token, time.Now().UTC(), bytes.NewReader(previous)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	interrupted := false
	if err := st.DB.Callback().Update().Before("gorm:update").Register("test:cancel-publish", func(tx *gorm.DB) {
		if !interrupted && tx.Statement.Table == (WorkspaceCheckpoint{}).TableName() {
			interrupted = true
			cancel()
		}
	}); err != nil {
		t.Fatal(err)
	}
	err := st.SaveWorkspaceCheckpointStreamContext(ctx, id, token, time.Now().UTC(), bytes.NewReader([]byte("replacement")))
	if !interrupted || err == nil {
		t.Fatalf("cancellation ignored: %v", err)
	}
	if _, ok := st.RunState(id); !ok {
		t.Fatal("run disappeared after aborting publication")
	}
	reader, err := st.OpenWorkspaceCheckpointArchive(id)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(data, previous) {
		t.Fatalf("previous archive unavailable: %v", err)
	}
}
