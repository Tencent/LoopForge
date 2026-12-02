package artifactstore

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestS3CompatibleArtifactLifecycle(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_ACCESS_KEY_ID", "artifact-fixture-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "artifact-fixture-secret")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AGENTFLOW_ARTIFACT_S3_BUCKET", "artifact-fixture-bucket")
	t.Setenv("AGENTFLOW_ARTIFACT_S3_PREFIX", "artifacts/run")

	var mu sync.Mutex
	var stored []byte
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/artifact-fixture-bucket/artifacts/run/test-key" ||
			!strings.Contains(req.Header.Get("Authorization"), "Credential=artifact-fixture-key/") {
			t.Error("request did not use the configured path and test account")
			http.Error(w, "unexpected artifact request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch req.Method {
		case http.MethodPut:
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Errorf("read upload: %v", err)
				http.Error(w, "invalid upload", http.StatusBadRequest)
				return
			}
			stored = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if stored == nil {
				http.NotFound(w, req)
				return
			}
			_, _ = w.Write(stored)
		case http.MethodDelete:
			stored = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected verb %s", req.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(endpoint.Close)
	t.Setenv("AGENTFLOW_ARTIFACT_S3_ENDPOINT", endpoint.URL)
	store, err := S3FromEnv(t.Context())
	if err != nil || store == nil {
		t.Fatalf("initialize artifact store: %v", err)
	}
	const content = "artifact fixture body"
	if err := store.Put(t.Context(), "test-key", strings.NewReader(content), int64(len(content))); err != nil {
		t.Fatal(err)
	}
	body, err := store.Open(t.Context(), "test-key", int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || string(got) != content {
		t.Fatalf("download = %q, %v", got, err)
	}
	if body, err := store.Open(t.Context(), "test-key", 1); body != nil || err == nil {
		t.Fatal("a size mismatch must fail before returning the artifact body")
	}
	if err := store.Delete(t.Context(), "test-key"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(t.Context(), "test-key", int64(len(content))); err == nil {
		t.Fatal("the deleted object is still readable")
	}
}

func TestS3ArtifactConfigurationRequiresValidEndpointAndRegion(t *testing.T) {
	t.Setenv("AGENTFLOW_ARTIFACT_S3_BUCKET", "")
	if store, err := S3FromEnv(t.Context()); store != nil || err != nil {
		t.Fatalf("the default configuration should use database storage: %v", err)
	}
	t.Setenv("AGENTFLOW_ARTIFACT_S3_BUCKET", "artifact-fixture-bucket")
	t.Setenv("AGENTFLOW_ARTIFACT_S3_ENDPOINT", "file:///tmp/example")
	if _, err := S3FromEnv(t.Context()); err == nil || !strings.Contains(err.Error(), "AGENTFLOW_ARTIFACT_S3_ENDPOINT") {
		t.Fatalf("invalid endpoint returned %v", err)
	}
	t.Setenv("AGENTFLOW_ARTIFACT_S3_ENDPOINT", "")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "credentials"))
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	if _, err := S3FromEnv(t.Context()); err == nil || !strings.Contains(err.Error(), "AWS_REGION") {
		t.Fatalf("missing region returned %v", err)
	}
}
