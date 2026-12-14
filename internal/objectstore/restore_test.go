package objectstore

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"agentflow/internal/objectstore/s3test"
)

// Simulate a restart between the metadata switch and deletion. An expired
// remote credential could have left the restore in this state for days.
func TestObjectRestoreRetryProtectsLastGoodCopy(t *testing.T) {
	bucket := s3test.Start(t)
	ctx := t.Context()
	dir := t.TempDir()
	id := strings.Repeat("a", 32)
	data := bytes.Repeat([]byte("archive"), 100)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	check(err)
	defer root.Close()
	for _, legacy := range []bool{false, true} {
		a := Attachment{}
		a.ID = id
		check(SaveAttachment(ctx, dir, 1, a, data))
		a, err = ReadMetadata(root, id)
		check(err)
		a.RetiredToken, a.Token = a.Token, ""
		if legacy {
			a.Digest = ""
		}
		check(saveMetadata(root, a))
		restore := func() error { _, err := TransferAttachment(ctx, dir, 1, id, "restore", true); return err }
		if err := restore(); err == nil || bucket.Count() != 1 {
			t.Fatalf("deleted the only copy with missing local file: %v", err)
		}
		check(putFile(root, id+".bin", bytes.Repeat([]byte("x"), len(data))))
		if err := restore(); !errors.Is(err, ErrIntegrity) || bucket.Count() != 1 {
			t.Fatalf("deleted the only good copy with corrupt local file: %v", err)
		}
		check(putFile(root, id+".bin", data))
		check(restore())
		a, err = ReadMetadata(root, id)
		check(err)
		if a.Token != "" || a.RetiredToken != "" || a.Digest != "" || bucket.Count() != 0 {
			t.Fatal("did not finish verified restore")
		}
		check(root.Remove(id + ".bin"))
		check(root.Remove(id + ".json"))
	}
}
