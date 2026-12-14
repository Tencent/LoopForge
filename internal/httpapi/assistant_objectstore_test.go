package httpapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"agentflow/internal/objectstore/s3test"
	"github.com/gin-gonic/gin"
)

func TestObjectAttachmentAuthorizationAndMigration(t *testing.T) {
	h, user := workbenchFixture(t)
	bucket := s3test.Start(t)
	data := bytes.Repeat([]byte("note\x00"), 420000)
	dir := workbenchAttachmentDir(user.ID)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AGENTFLOW_S3_MODE", "drain")
	att, err := saveWorkbenchImage(user.ID, "note.txt", "text/plain", data, "workbench")
	check(err)
	name := filepath.Join(dir, att.ID+".bin")
	t.Setenv("AGENTFLOW_S3_MODE", "write")
	transfer := func(action string, apply bool) error {
		_, err := objectstore.TransferAttachment(t.Context(), dir, user.ID, att.ID, action, apply)
		return err
	}
	check(transfer("migrate", false))
	if bucket.Count() != 0 {
		t.Fatal("dry run sent an attachment")
	}
	bucket.Corrupt(true)
	if err := transfer("migrate", true); !errors.Is(err, objectstore.ErrIntegrity) {
		t.Fatal("corruption accepted", err)
	}
	if _, err := os.Stat(name); err != nil || bucket.Count() != 0 {
		t.Fatal("original lost", err)
	}
	bucket.Corrupt(false)
	check(transfer("migrate", true))
	check(transfer("verify", false))
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("local bytes not reclaimed")
	}
	info, err := os.Stat(filepath.Join(dir, att.ID+".json"))
	check(err)
	t.Logf("local body %d bytes -> sidecar %d bytes", len(data), info.Size())
	serve := func(actor domain.User, code int) {
		t.Helper()
		c, w := workbenchContext(actor, http.MethodGet, "/api/assistant/attachments/"+att.ID, bytes.NewBuffer(nil))
		c.Params = gin.Params{{Key: "id", Value: att.ID}}
		c.Request.Header.Set("Range", "bytes=0-15")
		h.downloadAttachment(c)
		if w.Code != code || code == 206 && !bytes.Equal(w.Body.Bytes(), data[:16]) {
			t.Fatal("download", w.Code, w.Body.Len())
		}
	}
	before := bucket.Reads()
	serve(domain.User{ID: user.ID + 10}, 404)
	if bucket.Reads() != before {
		t.Fatal("unauthorized remote read")
	}
	serve(user, 206)
	bucket.Corrupt(true)
	serve(user, 503)
	bucket.Corrupt(false)
	copy, err := copyForkAttachment(user.ID, user.ID+1, att.ID, "workbench")
	check(err)
	if copy.ID == att.ID || bucket.Count() != 2 {
		t.Fatal("fork reused object")
	}
	_, body, err := openWorkbenchAttachment(user.ID+1, copy.ID)
	check(err)
	got, err := io.ReadAll(body)
	check(err)
	body.Close()
	if !bytes.Equal(got, data) {
		t.Fatal("fork mismatch")
	}
	check(transfer("restore", true))
	if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, data) || bucket.Count() != 1 {
		t.Fatal("rollback", err)
	}
	check(transfer("migrate", true))
	h.queueConversationAttachments(domain.AssistantSession{ID: "removed", UserID: user.ID, Messages: []domain.AssistantMessage{{Attachments: []domain.AssistantAttachment{att}}}})
	bucket.Deny(true)
	if h.sweepQueuedAttachments() != 0 {
		t.Fatal("GC lost failed deletion")
	}
	bucket.Deny(false)
	if h.sweepQueuedAttachments() != 1 || bucket.Count() != 1 {
		t.Fatal("retry failed")
	}
	if _, err := os.Stat(filepath.Join(dir, att.ID+".json")); !os.IsNotExist(err) {
		t.Fatal("sidecar retained")
	}
	if deleted, err := objectstore.DeleteAttachment(t.Context(), workbenchAttachmentDir(user.ID+1), user.ID+1, copy.ID); err != nil || !deleted || bucket.Count() != 0 {
		t.Fatal("cleanup", err)
	}
}
