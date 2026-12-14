package objectstore

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"agentflow/internal/objectstore/s3test"
)

// Use a COS-style virtual host and SigV4 credentials, then route all traffic
// to the loopback fixture after inspecting the signed request. The fictitious
// domain never resolves. Provider-side signature validation is a cloud test.
func TestObjectCOSVirtualHostLifecycle(t *testing.T) {
	bucket := s3test.Start(t)
	local, err := url.Parse(os.Getenv("AGENTFLOW_S3_ENDPOINT"))
	if err != nil {
		t.Fatal(err)
	}
	const host = "cos.ap-guangzhou.example.invalid"
	const bucketName = "archive-1000000000"
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "https://"+host)
	t.Setenv("AGENTFLOW_S3_REGION", "ap-guangzhou")
	t.Setenv("AGENTFLOW_S3_BUCKET", bucketName)
	t.Setenv("AGENTFLOW_S3_SESSION_TOKEN", "test-session")
	t.Setenv("AGENTFLOW_S3_STYLE", "dns")
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	s, err := configured(captureTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != bucketName+"."+host || !strings.HasPrefix(req.URL.Path, "/unit/attachments/") ||
			!strings.Contains(req.Header.Get("Authorization"), "/ap-guangzhou/s3/aws4_request") || req.Header.Get("X-Amz-Security-Token") != "test-session" {
			t.Error("wrong destination, region, object path or temporary credential")
			return nil, ErrConfig
		}
		if req.Method == "PUT" && req.Header.Get("Content-MD5") == "" {
			t.Error("missing upload integrity header")
		}
		forwarded := req.Clone(req.Context())
		forwarded.Host = local.Host
		forwarded.URL.Scheme = local.Scheme
		forwarded.URL.Host = local.Host
		forwarded.URL.Path = "/fixtures" + req.URL.Path
		return transport.RoundTrip(forwarded)
	}))
	if err != nil {
		t.Fatal(err)
	}
	identity := Identity("attachments", "2", "file")
	token := s.NewToken()
	data := bytes.Repeat([]byte("binary\x00"), 10240)
	digest := Digest(data)
	if err := s.Upload(t.Context(), identity, token, data, digest); err != nil {
		t.Fatal(err)
	}
	read := func() ([]byte, error) { return s.Bytes(t.Context(), identity, token, int64(len(data)), digest) }
	if b, err := read(); err != nil || !bytes.Equal(data, b) {
		t.Fatal("read failed", err)
	}
	bucket.Corrupt(true)
	if _, err := read(); !errors.Is(err, ErrIntegrity) {
		t.Fatal("invalid digest accepted", err)
	}
	bucket.Corrupt(false)
	if err := s.Delete(t.Context(), identity, token); err != nil || bucket.Count() != 0 {
		t.Fatal("cleanup failed", err)
	}
}
