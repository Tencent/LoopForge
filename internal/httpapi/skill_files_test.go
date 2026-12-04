package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"

	"gorm.io/gorm"
)

func newSkillFileServer(t *testing.T) *repo.Store {
	t.Helper()
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func skillFileHandler(t *testing.T, s *repo.Store) http.Handler {
	t.Helper()
	return New(s, engine.New(s, runtime.NewManager(filepath.Join(t.TempDir(), "workspaces"))), tracker.NewService(), "", "")
}

func requestMultipart(t *testing.T, h http.Handler, method, path string, build func(w *multipart.Writer)) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	build(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func addFilePart(w *multipart.Writer, field, name string, content []byte) {
	part, err := w.CreateFormFile(field, name)
	if err != nil {
		panic(err)
	}
	if _, err := part.Write(content); err != nil {
		panic(err)
	}
}

// addFilePartWithPath mirrors the browser folder-upload protocol: the
// relative path travels in a parallel "paths" value because Go's multipart
// parser keeps only the basename of each file part.
func addFilePartWithPath(w *multipart.Writer, logicalPath string, content []byte) {
	if err := w.WriteField("paths", logicalPath); err != nil {
		panic(err)
	}
	addFilePart(w, "files", "blob", content)
}

func zipBytes(t *testing.T, entries map[string]string, modes map[string]fs.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		mode := fs.FileMode(0o644)
		if m, ok := modes[name]; ok {
			mode = m
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeSkillResponse(t *testing.T, rec *httptest.ResponseRecorder) domain.SkillDefinition {
	t.Helper()
	var skill domain.SkillDefinition
	if err := json.Unmarshal(rec.Body.Bytes(), &skill); err != nil {
		t.Fatalf("invalid response %s: %v", rec.Body.String(), err)
	}
	return skill
}

func TestSkillFileUploadDownloadDelete(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "up-skill", Name: "Up", ProjectID: "platform", Content: "# up"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/up-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "assets/logo.png", []byte{0x89, 0x50, 0x4e, 0x47})
		addFilePartWithPath(w, "docs/readme.md", []byte("readme"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	skill := decodeSkillResponse(t, rec)
	if len(skill.FileRefs) != 2 {
		t.Fatalf("unexpected manifest: %#v", skill.FileRefs)
	}
	for _, ref := range skill.FileRefs {
		if !strings.Contains(ref.Path, "/") {
			t.Fatalf("directory structure lost: %#v", skill.FileRefs)
		}
	}

	// Download round-trips the exact bytes.
	req := httptest.NewRequest(http.MethodGet, "/api/skills/up-skill/files/assets/logo.png", nil)
	dl := httptest.NewRecorder()
	h.ServeHTTP(dl, req)
	if dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), []byte{0x89, 0x50, 0x4e, 0x47}) {
		t.Fatalf("download status %d body %v", dl.Code, dl.Body.Bytes())
	}

	// Delete removes the file and refreshes the manifest.
	del := httptest.NewRequest(http.MethodDelete, "/api/skills/up-skill/files/docs/readme.md", nil)
	dr := httptest.NewRecorder()
	h.ServeHTTP(dr, del)
	if dr.Code != http.StatusOK {
		t.Fatalf("delete status %d: %s", dr.Code, dr.Body.String())
	}
	if skill := decodeSkillResponse(t, dr); len(skill.FileRefs) != 1 || skill.FileRefs[0].Path != "assets/logo.png" {
		t.Fatalf("unexpected manifest after delete: %#v", skill.FileRefs)
	}
}

func TestSkillZipUploadStripsTopDirAndKeepsMode(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "zip-skill", Name: "Zip", ProjectID: "platform", Content: "# zip"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)
	archive := zipBytes(t,
		map[string]string{
			"my-skill/scripts/check.sh": "#!/bin/sh\n",
			"my-skill/docs/readme.md":   "docs",
			"__MACOSX/junk":             "noise",
		},
		map[string]fs.FileMode{"my-skill/scripts/check.sh": 0o755},
	)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/zip-skill/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "bundle.zip", archive)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	skill := decodeSkillResponse(t, rec)
	byPath := map[string]domain.SkillFileRef{}
	for _, ref := range skill.FileRefs {
		byPath[ref.Path] = ref
	}
	if len(byPath) != 2 {
		t.Fatalf("expected stripped top dir and no __MACOSX noise: %#v", byPath)
	}
	if ref, ok := byPath["scripts/check.sh"]; !ok || ref.Mode != 0o755 {
		t.Fatalf("exec mode not preserved: %#v", ref)
	}
	if content, ok := s.SkillFileContent("zip-skill", "scripts/check.sh"); !ok || string(content) != "#!/bin/sh\n" {
		t.Fatalf("unexpected stored content: %q", content)
	}
}

func TestSkillZipRejectsTraversalAndSymlinks(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "evil-skill", Name: "Evil", ProjectID: "platform", Content: "# evil"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	traversal := zipBytes(t, map[string]string{"ok.txt": "fine", "../escape.txt": "evil"}, nil)
	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/evil-skill/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "evil.zip", traversal)
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "无效路径") {
		t.Fatalf("traversal not rejected: %d %s", rec.Code, rec.Body.String())
	}
	if refs := s.SkillFileRefs("evil-skill"); len(refs) != 0 {
		t.Fatalf("rejected zip must not persist anything: %#v", refs)
	}

	symlinkZip := zipBytes(t, map[string]string{"link": "/etc/passwd"}, map[string]fs.FileMode{"link": fs.ModeSymlink | 0o777})
	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/evil-skill/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "link.zip", symlinkZip)
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "非常规文件") {
		t.Fatalf("symlink not rejected: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSkillFileUploadLimits(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "limit-skill", Name: "Limit", ProjectID: "platform", Content: "# limit"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	const filesPath = "/api/skills/limit-skill/files"
	const maxFileBytes = 10 << 20
	content := bytes.Repeat([]byte("x"), maxFileBytes+1)
	for _, kind := range []string{"file", "zip"} {
		t.Run(kind, func(t *testing.T) {
			fileName := kind + ".txt"
			upload := func(content []byte) *httptest.ResponseRecorder {
				return requestMultipart(t, h, http.MethodPost, filesPath, func(w *multipart.Writer) {
					if kind == "zip" {
						archive := zipBytes(t, map[string]string{fileName: string(content)}, nil)
						addFilePart(w, "files", "bundle.zip", archive)
						return
					}
					addFilePartWithPath(w, fileName, content)
				})
			}
			rec := upload(content[:maxFileBytes])
			if rec.Code != http.StatusOK {
				t.Fatalf("10 MiB upload failed: %d %s", rec.Code, rec.Body.String())
			}
			rec = upload(content)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "10MB") {
				t.Fatalf("per-file limit not enforced: %d %s", rec.Code, rec.Body.String())
			}
			req := httptest.NewRequest(http.MethodGet, filesPath+"/"+fileName, nil)
			dl := httptest.NewRecorder()
			h.ServeHTTP(dl, req)
			if dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), content[:maxFileBytes]) {
				t.Fatalf("download after rejected upload: status %d, %d bytes", dl.Code, dl.Body.Len())
			}
		})
	}

	// 501 tiny files exceed the count cap.
	rec := requestMultipart(t, h, http.MethodPost, filesPath, func(w *multipart.Writer) {
		for i := 0; i < domain.SkillMaxFileCount+1; i++ {
			addFilePart(w, "files", fmt.Sprintf("f%04d.txt", i), []byte("x"))
		}
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "500") {
		t.Fatalf("count limit not enforced: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSkillFileUploadConflictsAndMissingSkill(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "text-skill", Name: "Text", ProjectID: "platform", Content: "# text", Files: map[string]string{"a.txt": "text"}}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/text-skill/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "a.txt", []byte("binary"))
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("text collision not rejected: %d %s", rec.Code, rec.Body.String())
	}

	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/ghost/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "a.txt", []byte("x"))
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown skill not rejected: %d", rec.Code)
	}
}

func TestSkillCreateStoresBodyAsSkillFile(t *testing.T) {
	s := newSkillFileServer(t)
	h := skillFileHandler(t, s)
	body := "---\nname: file-backed\n---\n\n# 技能正文\n"
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/skills", domain.SkillDefinition{
		ID: "file-backed", Name: "File backed", ProjectID: "platform", Content: body,
	}, http.StatusOK)

	stored, found := s.Skill("file-backed")
	if !found || stored.Content != "" || len(stored.FileRefs) != 1 {
		t.Fatalf("expected file-backed skill, got %+v", stored)
	}
	if ref := stored.FileRefs[0]; ref.Path != "SKILL.md" || ref.Size != int64(len(body)) {
		t.Fatalf("invalid SKILL.md manifest entry: %+v", ref)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills/file-backed/files/SKILL.md", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != body {
		t.Fatalf("SKILL.md download = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSkillPutPreservesServerFileManifest(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "keep-skill", Name: "Keep", ProjectID: "platform", Content: "# keep"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/keep-skill/files", func(w *multipart.Writer) {
		// A folder pick of "img/" with one file: the shared top-level
		// directory is stripped, so the stored path is logo.png.
		addFilePartWithPath(w, "img/logo.png", []byte("png"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status %d: %s", rec.Code, rec.Body.String())
	}
	if stored, _ := s.Skill("keep-skill"); len(stored.FileRefs) != 1 || stored.FileRefs[0].Path != "logo.png" {
		t.Fatalf("unexpected stored path: %#v", stored.FileRefs)
	}

	// A plain PUT must not wipe the manifest even though its JSON response
	// is only {"ok": true}; the stored payload keeps the server manifest.
	body := domain.SkillDefinition{ID: "keep-skill", Name: "Keep v2", ProjectID: "platform", Content: "# keep2"}
	requestJSON[map[string]bool](t, h, http.MethodPut, "/api/skills", body, http.StatusOK)
	if stored, _ := s.Skill("keep-skill"); len(stored.FileRefs) != 1 || stored.FileRefs[0].Path != "logo.png" {
		t.Fatalf("stored manifest lost: %#v", stored.FileRefs)
	}
}

func TestSkillFileUploadReplacesPreviousBatch(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "replace-skill", Name: "Replace", ProjectID: "platform", Content: "# replace"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/replace-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "a/keep.txt", []byte("first"))
		addFilePartWithPath(w, "a/lose.txt", []byte("first"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("first upload status %d: %s", rec.Code, rec.Body.String())
	}

	// Second upload replaces the first batch entirely (shared top-level
	// directory "b/" is stripped, so the stored path is "only.txt").
	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/replace-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "b/only.txt", []byte("second"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("second upload status %d: %s", rec.Code, rec.Body.String())
	}
	refs := s.SkillFileRefs("replace-skill")
	if len(refs) != 1 || refs[0].Path != "only.txt" {
		t.Fatalf("replace did not wipe previous files: %#v", refs)
	}
}

func TestSkillMdUploadReplacesEntireSet(t *testing.T) {
	s := newSkillFileServer(t)
	if err := s.PutSkill(domain.SkillDefinition{ID: "md-skill", Name: "Md", ProjectID: "platform", Content: "# md"}); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)

	rec := requestMultipart(t, h, http.MethodPost, "/api/skills/md-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "SKILL.md", []byte("# old\n"))
		addFilePartWithPath(w, "scripts/run.sh", []byte("#!/bin/sh\n"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("seed upload status %d: %s", rec.Code, rec.Body.String())
	}

	rec = requestMultipart(t, h, http.MethodPost, "/api/skills/md-skill/files", func(w *multipart.Writer) {
		addFilePartWithPath(w, "SKILL.md", []byte("# only\n"))
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("skill.md upload status %d: %s", rec.Code, rec.Body.String())
	}
	skill := decodeSkillResponse(t, rec)
	if len(skill.FileRefs) != 1 || skill.FileRefs[0].Path != "SKILL.md" {
		t.Fatalf("SKILL.md upload must leave only SKILL.md: %#v", skill.FileRefs)
	}
	if content, ok := s.SkillFileContent("md-skill", "SKILL.md"); !ok || string(content) != "# only\n" {
		t.Fatalf("SKILL.md not replaced: %q %v", content, ok)
	}
	if _, ok := s.SkillFileContent("md-skill", "scripts/run.sh"); ok {
		t.Fatal("sibling scripts/run.sh should have been wiped")
	}
}

func TestSkillFileConditionalPut(t *testing.T) {
	s := newSkillFileServer(t)
	skill := domain.SkillDefinition{ID: "cas-skill", Name: "CAS", ProjectID: "platform"}
	original := []byte("original")
	files := []repo.SkillFileInput{
		{Path: "scripts/run.sh", Content: original, Mode: 0755},
		{Path: "sibling.txt", Content: []byte("sibling"), Mode: 0644},
	}
	if err := s.PutSkillSnapshot(skill, files, true); err != nil {
		t.Fatal(err)
	}
	h := skillFileHandler(t, s)
	request := func(method, file string, tags []string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/skills/cas-skill/files/"+file, bytes.NewReader(body))
		for _, tag := range tags {
			req.Header.Add("If-Match", tag)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	file := files[0].Path
	tag := fmt.Sprintf("\"%x\"", sha256.Sum256(original))
	t.Run("GET strong ETag is for the exact uncompressed bytes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/skills/cas-skill/files/"+file, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("ETag") != tag || rec.Header().Get("Content-Encoding") != "" || !bytes.Equal(rec.Body.Bytes(), original) {
			t.Fatalf("unexpected response: status %d, ETag %q, encoding %q", rec.Code, rec.Header().Get("ETag"), rec.Header().Get("Content-Encoding"))
		}
	})
	t.Run("GET ETag", func(t *testing.T) {
		rec := request(http.MethodGet, file, nil, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("ETag") != tag || !bytes.Equal(rec.Body.Bytes(), original) {
			t.Fatalf("GET status %d, ETag %q, body %q", rec.Code, rec.Header().Get("ETag"), rec.Body.Bytes())
		}
	})

	for _, tc := range []struct {
		name string
		path string
		tags []string
		body []byte
		want int
	}{
		{"missing header", file, nil, nil, http.StatusPreconditionRequired},
		{"empty header", file, []string{""}, nil, http.StatusBadRequest},
		{"weak", file, []string{"W/" + tag}, nil, http.StatusBadRequest},
		{"wildcard", file, []string{"*"}, nil, http.StatusBadRequest},
		{"unquoted", file, []string{strings.Trim(tag, "\"")}, nil, http.StatusBadRequest},
		{"uppercase", file, []string{strings.ToUpper(tag)}, nil, http.StatusBadRequest},
		{"list", file, []string{tag + ", " + tag}, nil, http.StatusBadRequest},
		{"duplicate headers", file, []string{tag, tag}, nil, http.StatusBadRequest},
		{"stale", file, []string{`"` + strings.Repeat("0", 64) + `"`}, nil, http.StatusPreconditionFailed},
		{"missing file", "absent.txt", []string{tag}, nil, http.StatusPreconditionFailed},
		{"oversized", file, []string{tag}, make([]byte, domain.SkillFileMaxBytes+1), http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := request(http.MethodPut, tc.path, tc.tags, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("PUT status %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}

	t.Run("replace one file", func(t *testing.T) {
		replacement := []byte{0, 0xff, '\n'}
		rec := request(http.MethodPut, file, []string{tag}, replacement)
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT status %d: %s", rec.Code, rec.Body.String())
		}
		saved := decodeSkillResponse(t, rec)
		if len(saved.FileRefs) != 2 {
			t.Fatalf("manifest = %#v", saved.FileRefs)
		}
		for _, ref := range saved.FileRefs {
			switch ref.Path {
			case file:
				if ref.Mode != files[0].Mode {
					t.Fatalf("replaced file mode = %o", ref.Mode)
				}
			case files[1].Path:
				if ref.Mode != files[1].Mode {
					t.Fatalf("sibling mode = %o", ref.Mode)
				}
			default:
				t.Fatalf("unexpected file %q", ref.Path)
			}
		}
		for name, want := range map[string][]byte{file: replacement, files[1].Path: files[1].Content} {
			rec := request(http.MethodGet, name, nil, nil)
			wantTag := fmt.Sprintf("\"%x\"", sha256.Sum256(want))
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) || rec.Header().Get("ETag") != wantTag {
				t.Fatalf("GET %s status %d, ETag %q, body %q", name, rec.Code, rec.Header().Get("ETag"), rec.Body.Bytes())
			}
		}
		rec = request(http.MethodPut, file, []string{tag}, original)
		if rec.Code != http.StatusPreconditionFailed {
			t.Fatalf("PUT with old ETag status %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("sourced skill", func(t *testing.T) {
		current, _ := s.Skill(skill.ID)
		current.Source = &domain.SkillSource{Provider: "skillhub"}
		if err := s.PutSkill(current); err != nil {
			t.Fatal(err)
		}
		currentFile := request(http.MethodGet, file, nil, nil)
		currentTag := fmt.Sprintf("\"%x\"", sha256.Sum256(currentFile.Body.Bytes()))
		rec := request(http.MethodPut, file, []string{currentTag}, original)
		if rec.Code != http.StatusConflict {
			t.Fatalf("PUT sourced skill status %d: %s", rec.Code, rec.Body.String())
		}
	})
}

// An orphaned private skill must not become writable when its project is gone.
// A known content digest is a concurrency precondition, not authorization.
func TestSkillFileConditionalPutOrphanProjectDenied(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutUser(domain.User{LoginName: "orphan-outsider"}); err != nil {
		t.Fatal(err)
	}
	outsider, _ := f.s.UserByLoginName("orphan-outsider")
	original := []byte("private orphan content")
	const id = "orphan-private-skill"
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: id, Name: "Orphan", ProjectID: "deleted-private-project"}, []repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/skills/"+id+"/files/SKILL.md", bytes.NewReader([]byte("overwrite")))
	req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
	req = authedRequest(t, req, outsider)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("orphan private PUT status %d, want 403: %s", rec.Code, rec.Body.String())
	}
	got, ok := f.s.SkillFileContent(id, "SKILL.md")
	if !ok || !bytes.Equal(got, original) {
		t.Fatalf("orphan private file changed: present=%v content=%q", ok, got)
	}
}

func TestSkillFileConditionalPutACL(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"cas-owner", "cas-viewer", "cas-outsider"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("cas-owner")
	viewer, _ := f.s.UserByLoginName("cas-viewer")
	outsider, _ := f.s.UserByLoginName("cas-outsider")
	if err := f.s.PutProject(domain.Project{ID: "cas-project", Name: "CAS", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: viewer.ID, Role: domain.ProjectRoleViewer}}}); err != nil {
		t.Fatal(err)
	}
	original := []byte("original")
	for _, skill := range []domain.SkillDefinition{
		{ID: "private-cas", Name: "Private", ProjectID: "cas-project"},
		{ID: "shared-cas", Name: "Shared", ProjectID: "cas-project", Shared: true},
	} {
		if err := f.s.PutSkillSnapshot(skill, []repo.SkillFileInput{{Path: "SKILL.md", Content: original}}, true); err != nil {
			t.Fatal(err)
		}
		for _, u := range []domain.User{viewer, outsider, owner} {
			req := httptest.NewRequest(http.MethodPut, "/api/skills/"+skill.ID+"/files/SKILL.md", bytes.NewReader([]byte("translated")))
			req.Header.Set("If-Match", fmt.Sprintf("\"%x\"", sha256.Sum256(original)))
			req = authedRequest(t, req, u)
			rec := httptest.NewRecorder()
			f.h.ServeHTTP(rec, req)
			want := http.StatusForbidden
			if u.ID == owner.ID {
				want = http.StatusOK
			}
			if rec.Code != want {
				t.Fatalf("%s on %s: status %d, want %d: %s", u.LoginName, skill.ID, rec.Code, want, rec.Body.String())
			}
		}
	}
}

// Denied readers must not read the binary blob.
func TestSkillFileDeniedReaderDoesNotLoadBlob(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"blob-owner", "blob-outsider"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("blob-owner")
	outsider, _ := f.s.UserByLoginName("blob-outsider")
	if err := f.s.PutProject(domain.Project{ID: "blob-private", Name: "Private", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: "blob-skill", Name: "Blob", ProjectID: "blob-private"}, []repo.SkillFileInput{{Path: "private.txt", Content: []byte("secret")}}, true); err != nil {
		t.Fatal(err)
	}
	blobReads := 0
	const hook = "test:count_denied_skill_blob_reads"
	if err := f.s.DB.Callback().Query().Before("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == "skill_files" {
			blobReads++
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.s.DB.Callback().Query().Remove(hook) })
	req := authedRequest(t, httptest.NewRequest(http.MethodGet, "/api/skills/blob-skill/files/private.txt", nil), outsider)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET = %d, want 403", rec.Code)
	}
	if blobReads != 0 {
		t.Fatalf("denied reader triggered %d skill file blob reads", blobReads)
	}
}

// A share revocation between the initial lookup and the locked snapshot
// must be checked before the blob query, not merely before sending bytes.
func TestSkillFileShareRevokedBeforeBlobRead(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"revoke-owner", "revoke-outsider"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("revoke-owner")
	outsider, _ := f.s.UserByLoginName("revoke-outsider")
	if err := f.s.PutProject(domain.Project{ID: "revoke-private", Name: "Private", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	const id = "revoke-skill"
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: id, Name: "Shared", ProjectID: "revoke-private", Shared: true}, []repo.SkillFileInput{{Path: "private.txt", Content: []byte("secret")}}, true); err != nil {
		t.Fatal(err)
	}
	current, _ := f.s.Skill(id)
	changed := false
	var updateErr error
	blobReads := 0
	const hook = "test:skill_share_revoked_before_snapshot"
	if err := f.s.DB.Callback().Query().After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == "skill_files" {
			blobReads++
		}
		if tx.Statement.Table != "skills" || changed {
			return
		}
		changed = true
		current.Shared = false
		updateErr = f.s.PutSkill(current)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.s.DB.Callback().Query().Remove(hook) })
	req := authedRequest(t, httptest.NewRequest(http.MethodGet, "/api/skills/"+id+"/files/private.txt", nil), outsider)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if !changed || updateErr != nil {
		t.Fatalf("share revocation interleaving failed: changed=%v err=%v", changed, updateErr)
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET = %d, want 403", rec.Code)
	}
	if blobReads != 0 {
		t.Fatalf("revoked share triggered %d skill file blob reads", blobReads)
	}
}

// A newly shared skill must be readable using the locked definition.
func TestSkillFileShareGrantedBeforeBlobRead(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	for _, login := range []string{"grant-owner", "grant-outsider"} {
		if err := f.s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := f.s.UserByLoginName("grant-owner")
	outsider, _ := f.s.UserByLoginName("grant-outsider")
	if err := f.s.PutProject(domain.Project{ID: "grant-private", Name: "Private", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	const id = "grant-skill"
	if err := f.s.PutSkillSnapshot(domain.SkillDefinition{ID: id, Name: "Shared", ProjectID: "grant-private", Shared: false}, []repo.SkillFileInput{{Path: "private.txt", Content: []byte("secret")}}, true); err != nil {
		t.Fatal(err)
	}
	current, _ := f.s.Skill(id)
	changed := false
	var updateErr error
	blobReads := 0
	const hook = "test:skill_share_granted_before_snapshot"
	if err := f.s.DB.Callback().Query().After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == "skill_files" {
			blobReads++
		}
		if tx.Statement.Table != "skills" || changed {
			return
		}
		changed = true
		current.Shared = true
		updateErr = f.s.PutSkill(current)
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.s.DB.Callback().Query().Remove(hook) })
	req := authedRequest(t, httptest.NewRequest(http.MethodGet, "/api/skills/"+id+"/files/private.txt", nil), outsider)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if !changed || updateErr != nil {
		t.Fatalf("share grant interleaving failed: changed=%v err=%v", changed, updateErr)
	}
	if rec.Code != http.StatusOK || rec.Body.String() != "secret" {
		t.Fatalf("GET = %d, want 200 and exact bytes", rec.Code)
	}
	if blobReads != 1 {
		t.Fatalf("granted share triggered %d skill file blob reads, want 1", blobReads)
	}
}
