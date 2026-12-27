// Package s3test supplies a loopback-only private S3 fixture for integration tests.
package s3test

import (
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type Bucket struct {
	mu            sync.Mutex
	files         map[string][]byte
	corrupt, deny bool
	reads         int
}

func Start(t testing.TB) *Bucket {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test-credentials")
	if err := os.WriteFile(path, []byte(`{"accessKey":"test-only","secretKey":"fixture-not-a-credential","sessionToken":"test-session"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_S3_CREDENTIALS_FILE", path)
	b := &Bucket{files: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=test-only/") || !strings.HasPrefix(r.URL.Path, "/fixtures/unit/") {
			t.Errorf("unexpected unsigned request or path: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.deny {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "<Error><Code>AccessDenied</Code></Error>")
			return
		}
		path := r.URL.Path
		switch r.Method {
		case "PUT":
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			b.files[path] = data
			w.Header().Set("ETag", fmt.Sprintf("\"%x\"", md5.Sum(data)))
			w.WriteHeader(200)
		case "GET", "HEAD":
			b.reads++
			data, ok := b.files[path]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if b.corrupt && len(data) > 0 {
				data = append([]byte(nil), data...)
				data[0] ^= 1
			}
			w.Header().Set("ETag", fmt.Sprintf("\"%x\"", md5.Sum(data)))
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			if r.Method == "GET" {
				_, _ = w.Write(data)
			}
		case "DELETE":
			delete(b.files, path)
			w.WriteHeader(204)
		default:
			t.Error("unexpected method", r.Method)
			w.WriteHeader(405)
		}
	}))
	t.Cleanup(server.Close)
	for k, v := range map[string]string{"ENDPOINT": server.URL, "BUCKET": "fixtures", "REGION": "us-east-1", "PREFIX": "unit", "STYLE": "path", "MIN_BYTES": "32", "MODE": "write"} {
		t.Setenv("AGENTFLOW_S3_"+k, v)
	}
	return b
}
func (b *Bucket) Count() int     { b.mu.Lock(); defer b.mu.Unlock(); return len(b.files) }
func (b *Bucket) Reads() int     { b.mu.Lock(); defer b.mu.Unlock(); return b.reads }
func (b *Bucket) Corrupt(v bool) { b.mu.Lock(); defer b.mu.Unlock(); b.corrupt = v }
func (b *Bucket) Deny(v bool)    { b.mu.Lock(); defer b.mu.Unlock(); b.deny = v }
