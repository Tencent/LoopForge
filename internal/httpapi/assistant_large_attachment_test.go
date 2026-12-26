package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestLargeWorkbenchAttachmentSurvivesUploadForkAndRunnerSync(t *testing.T) {
	h, user := workbenchFixture(t)
	t.Setenv("AGENTFLOW_ASSISTANT_SESSION_DIR", t.TempDir())
	content := make([]byte, 11<<20)
	copy(content, "first bytes")
	copy(content[len(content)-16:], "last bytes")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("projectId", "workbench"); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("file", "archive.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	c, rec := workbenchContext(user, http.MethodPost, "/api/assistant/attachments", &body)
	c.Request.Header.Set("Content-Type", form.FormDataContentType())
	h.uploadAttachment(c)
	var upload domain.AssistantAttachment
	if err := json.Unmarshal(rec.Body.Bytes(), &upload); rec.Code != http.StatusCreated || err != nil || upload.Size != int64(len(content)) {
		t.Fatalf("large upload failed: %d %v", rec.Code, err)
	}
	recipient := user.ID + 1
	copied, err := copyForkAttachment(user.ID, recipient, upload.ID, "workbench")
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := writeConversationAttachments(source, assistantRequest{
		attachmentIDs:    map[string]bool{copied.ID: true},
		attachmentOwners: map[string]int64{copied.ID: recipient},
	}); err != nil {
		t.Fatal(err)
	}

	destination := t.TempDir()
	target := filepath.Join(destination, conversationAttachmentPath(copied.ID, copied.Name))
	pool := &runtime.ConversationProcessPool{}
	send := func(req runtime.ConversationProcessRequest) error {
		wire, err := json.Marshal(req)
		if err != nil {
			return err
		}
		if len(wire) > 20<<20 {
			t.Fatalf("sync request exceeds the control channel limit: %d", len(wire))
		}
		var decoded runtime.ConversationProcessRequest
		if err := json.Unmarshal(wire, &decoded); err != nil {
			return err
		}
		_, err = pool.Handle(t.Context(), destination, "", nil, decoded, nil)
		return err
	}
	legacyCalls := 0
	if err := syncConversationInputFiles(source, runtime.ConversationProcessResult{}, func(req runtime.ConversationProcessRequest) error {
		legacyCalls++
		return send(req)
	}); err == nil || legacyCalls != 0 {
		t.Fatal("old runner was sent an unsupported transfer")
	}
	capabilities, err := pool.Handle(t.Context(), destination, "", nil, runtime.ConversationProcessRequest{Operation: "prepare"}, nil)
	if err != nil || !capabilities.AssetChunks {
		t.Fatalf("runner did not advertise chunk support: %v", err)
	}
	interrupted := errors.New("interrupted transfer")
	if err := syncConversationInputFiles(source, capabilities, func(req runtime.ConversationProcessRequest) error {
		if len(req.Files) > 0 && req.Files[0].Final {
			return interrupted
		}
		return send(req)
	}); !errors.Is(err, interrupted) {
		t.Fatalf("missing transfer error: %v", err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("partial file visible at attachment path: %v", err)
	}
	if err := send(runtime.ConversationProcessRequest{
		Operation: "start", Command: &runtime.ConversationCommand{Argv: []string{"true"}},
	}); err == nil || !strings.Contains(err.Error(), "同步尚未完成") {
		t.Fatalf("execution was not blocked by an incomplete attachment: %v", err)
	}
	// The next sync discards the failed transfer and writes a complete copy.
	if err := syncConversationInputFiles(source, capabilities, send); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("runner file bytes differ: %v", err)
	}
}
