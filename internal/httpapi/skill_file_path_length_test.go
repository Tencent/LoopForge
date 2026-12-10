package httpapi

import (
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// The skill_files.path column is varchar(512). A path deeper than that used
// to reach MySQL and return its raw "Data too long for column 'path'" error.
func TestSkillFileUploadRejectsOverlongPaths(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "path-limit", Name: "Path limit", ProjectID: "platform", Content: "# path"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	maxPath := strings.Repeat("a", domain.SkillFilePathMaxLength-4) + ".txt"
	if got := len(maxPath); got != domain.SkillFilePathMaxLength {
		t.Fatalf("fixture path length = %d", got)
	}
	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/path-limit/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, maxPath, []byte("ok"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("512-character path status %d: %s", rec.Code, rec.Body.String())
	}

	overlong := strings.Repeat("b", domain.SkillFilePathMaxLength-3) + ".txt"
	if got := len(overlong); got != domain.SkillFilePathMaxLength+1 {
		t.Fatalf("fixture path length = %d", got)
	}
	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/path-limit/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, overlong, []byte("no"))
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("513-character path status %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, "Data too long") || !strings.Contains(body, "文件路径不能超过 512 个字符") {
		t.Fatalf("unexpected rejection body: %s", body)
	}

	// Zip entries take the same path column, so they must be checked too.
	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/path-limit/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "bundle.zip", zipBytes(t, map[string]string{overlong: "no"}, nil))
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("overlong zip entry status %d: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, "Data too long") || !strings.Contains(body, "文件路径不能超过 512 个字符") {
		t.Fatalf("unexpected zip rejection body: %s", body)
	}
}
