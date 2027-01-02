package httpapi

import (
	"agentflow/internal/domain"
	"bytes"
	"mime/multipart"
	"net/http"
	"testing"
)

func TestSkillFolderUploadKeepsNestedArchives(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "template-skill", Name: "Template", ProjectID: "platform"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)
	archive := zipBytes(t, map[string]string{"template/README.md": "project template"}, nil)
	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/template-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "my-skill/SKILL.md", []byte("# Template\nExtract resources/template.zip"))
		addFilePartWithPath(w, "my-skill/resources/template.zip", archive)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	if content, ok := s.SkillFileContent("template-skill", "resources/template.zip"); !ok || !bytes.Equal(content, archive) {
		t.Fatalf("folder upload unpacked its archive resource: %#v", s.SkillFileRefs("template-skill"))
	}
}
