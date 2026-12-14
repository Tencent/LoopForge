package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"agentflow/internal/objectstore/s3test"
)

func TestObjectCLIExplicitAndReversible(t *testing.T) {
	bucket := s3test.Start(t)
	dir := t.TempDir()
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", dir)
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	id := strings.Repeat("a", 32)
	item := objectstore.Attachment{AssistantAttachment: domain.AssistantAttachment{ID: id, Name: "note.txt"}}
	if err := objectstore.SaveAttachment(t.Context(), filepath.Join(dir, "8", "attachments"), 8, item, bytes.Repeat([]byte("x"), 900)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_S3_MODE", "write")
	check := func(n int, extra ...string) {
		t.Helper()
		args := append([]string{"-scope", "attachment", "-id", id, "-owner", "8"}, extra...)
		if err := run(t.Context(), args, io.Discard); err != nil || bucket.Count() != n {
			t.Fatal(args, bucket.Count(), err)
		}
	}
	check(0)
	check(1, "-apply")
	check(1, "-action", "verify")
	check(1, "-action", "restore")
	check(0, "-action", "restore", "-apply")
	if err := run(t.Context(), []string{"-scope", "attachment", "-apply"}, io.Discard); err == nil {
		t.Fatal("missing id")
	}
}
