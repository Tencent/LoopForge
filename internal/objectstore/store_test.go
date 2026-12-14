package objectstore

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"agentflow/internal/objectstore/s3test"
	"bytes"
	"errors"
	"testing"
)

func TestObjectRoundTrip(t *testing.T) {
	bucket := s3test.Start(t)
	s, err := Required()
	if err != nil || !s.Eligible(32) || s.Eligible(31) {
		t.Fatal("configuration", err)
	}
	data := bytes.Repeat([]byte("binary\x00"), 15500)
	digest := Digest(data)
	identity := Identity("test", "1", "../../unsafe")
	token := s.NewToken()
	if err := s.Upload(t.Context(), identity, token, data, digest); err != nil {
		t.Fatal("upload", err, bucket.Count(), bucket.Reads())
	}
	if bucket.Count() != 1 || bucket.Reads() == 0 {
		t.Fatal("missing verification")
	}
	b, err := s.Bytes(t.Context(), identity, token, int64(len(data)), digest)
	if err != nil || !bytes.Equal(data, b) {
		t.Fatal("bytes", err)
	}
	bucket.Corrupt(true)
	if _, err := s.Bytes(t.Context(), identity, token, int64(len(data)), digest); !errors.Is(err, ErrIntegrity) {
		t.Fatal("corruption accepted", err)
	}
	if err := s.Delete(t.Context(), identity, token); err != nil || bucket.Count() != 0 {
		t.Fatal("deletion", err)
	}
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "http://example.invalid")
	if _, err := Required(); !errors.Is(err, ErrConfig) {
		t.Fatal("accepted plaintext remote endpoint")
	}
}

type captureTransport func(*http.Request) (*http.Response, error)

func (f captureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestObjectVirtualHostAndSecretFile(t *testing.T) {
	s3test.Start(t)
	p := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(p, []byte(`{"accessKey":"fixture-file","secretKey":"test-secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_S3_CREDENTIALS_FILE", p)
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "https://cos.ap-example.example.invalid")
	t.Setenv("AGENTFLOW_S3_STYLE", "dns")
	t.Setenv("AGENTFLOW_S3_REGION", "ap-example")
	t.Setenv("AGENTFLOW_S3_BUCKET", "private-1000000000")
	called := false
	store, err := configured(captureTransport(func(req *http.Request) (*http.Response, error) {
		called = true
		if req.URL.Host != "private-1000000000.cos.ap-example.example.invalid" || !strings.HasPrefix(req.URL.Path, "/unit/previews/") || !strings.Contains(req.Header.Get("Authorization"), "Credential=fixture-file/") || !strings.Contains(req.Header.Get("Authorization"), "/ap-example/s3/aws4_request") {
			t.Error("incorrect virtual-host route, secret source or signing scope", req.URL.Host)
		}
		return &http.Response{StatusCode: 204, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(t.Context(), Identity("previews", "", "id"), store.NewToken()); err != nil || !called {
		t.Fatal(err, called)
	}
}
