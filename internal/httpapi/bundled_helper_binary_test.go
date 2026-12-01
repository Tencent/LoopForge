package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"
)

// Native deployments may run outside the checkout and without Go on PATH.
// A helper next to the running server is the artifact built with that server.
func TestBundledHelperDownloadsOutsideSourceCheckout(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_RUNNER_BINARY", "")
	t.Setenv("AGENTFLOW_GATE_MCP_BINARY", "")
	t.Setenv("AGENTFLOW_SOURCE_ROOT", "")
	t.Chdir(t.TempDir())
	g := gin.New()
	g.GET("/runner", serveRunnerBinary)
	g.GET("/gate", serveGateMCPBinary)
	for _, tc := range []struct{ route, name string }{{"/runner", "agentflow-runner"}, {"/gate", "agentflow-gate-mcp"}} {
		t.Run(tc.name, func(t *testing.T) {
			payload := []byte(tc.name + "-bundle-fixture")
			path := filepath.Join(filepath.Dir(exe), tc.name+"-linux-amd64")
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Remove(path) })
			if _, err := f.Write(payload); err != nil {
				f.Close()
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			for _, suffix := range []string{"", "&metadata=1"} {
				rec := httptest.NewRecorder()
				g.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.route+"?os=linux&arch=amd64"+suffix, nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
				if suffix == "" {
					if rec.Body.String() != string(payload) {
						t.Fatal("wrong bundled bytes")
					}
				} else {
					var meta struct {
						SHA256 string `json:"sha256"`
					}
					if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
						t.Fatal(err)
					}
					sum := sha256.Sum256(payload)
					if meta.SHA256 != hex.EncodeToString(sum[:]) {
						t.Fatal("wrong bundled checksum")
					}
				}
			}
			// Explicit overrides must never silently fall back to another binary.
			t.Setenv("AGENTFLOW_SOURCE_ROOT", t.TempDir())
			rec := httptest.NewRecorder()
			g.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.route+"?os=linux&arch=amd64", nil))
			if rec.Code != http.StatusNotFound {
				t.Fatal("explicit missing source must fail")
			}
			t.Setenv("AGENTFLOW_SOURCE_ROOT", "")
		})
	}
}

func TestBundledNativeRunnerDoesNotServeWrongArchitecture(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_RUNNER_BINARY", "")
	t.Setenv("AGENTFLOW_SOURCE_ROOT", "")
	t.Chdir(t.TempDir())
	name := filepath.Join(filepath.Dir(exe), "agentflow-runner")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(name) })
	if _, err = f.WriteString("native-only"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	rec := serveRunnerBinaryViaGin(t, "/deploy/agentflow-runner?os="+runtime.GOOS+"&arch="+runtime.GOARCH)
	if rec.Code != 200 || rec.Body.String() != "native-only" {
		t.Fatalf("native fallback: %d", rec.Code)
	}
	arch := "arm64"
	if runtime.GOARCH == arch {
		arch = "amd64"
	}
	rec = serveRunnerBinaryViaGin(t, "/deploy/agentflow-runner?os="+runtime.GOOS+"&arch="+arch)
	if rec.Code != 404 {
		t.Fatalf("wrong architecture served: %d", rec.Code)
	}
}
