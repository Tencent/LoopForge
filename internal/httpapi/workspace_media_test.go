package httpapi

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestWorkspaceMediaPreviewIsOptInAndBounded(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	run := domain.Run{ID: "media-run", Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform"}}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	dir := f.e.RunWorkspace(run.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	picture := pngData.Bytes()
	large := make([]byte, workspaceFileLimit+1)
	copy(large, picture)
	for name, data := range map[string][]byte{"pic.PNG": picture, "wrong.png": []byte("not an image"), "binary.bin": picture, "large.png": large} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const file = "/api/runs/media-run/workspace/file?path="
	for _, path := range []string{"pic.PNG", "pic.PNG&media=1&ref=HEAD", "wrong.png&media=1", "binary.bin&media=1", "large.png&media=1"} {
		if rec := cvBRequest(t, f, http.MethodGet, file+path, nil, true); rec.Code != 400 {
			t.Errorf("%s: got %d, want 400", path, rec.Code)
		}
	}
	rec := cvBRequest(t, f, http.MethodGet, file+"pic.PNG&media=1", nil, true)
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("preview: %d, headers=%v, body=%s", rec.Code, rec.Header(), rec.Body.Bytes()[:min(160, rec.Body.Len())])
	}
	if rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), picture) {
		t.Fatal("image was not returned byte for byte")
	}
	req := httptest.NewRequest(http.MethodGet, file+"pic.PNG&media=1", nil)
	req.Header.Set("Range", "bytes=2-6")
	req.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	f.h.ServeHTTP(rec, authedRequest(t, req, f.user))
	if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Range") != fmt.Sprintf("bytes 2-6/%d", len(picture)) || rec.Header().Get("Content-Encoding") != "" || !bytes.Equal(rec.Body.Bytes(), picture[2:7]) {
		t.Fatalf("range: %d %v %x", rec.Code, rec.Header(), rec.Body.Bytes())
	}
}
