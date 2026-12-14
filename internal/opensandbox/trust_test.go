package opensandbox

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateEndpointTrustIsScoped(t *testing.T) {
	testConfig(t)
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[],"pagination":{"page":1,"hasNextPage":false,"totalItems":0}}`))
	}))
	defer s.Close()
	t.Setenv("AGENTFLOW_OPENSANDBOX_ENDPOINT", s.URL+"/v1")
	file := filepath.Join(t.TempDir(), "roots.pem")
	t.Setenv("AGENTFLOW_OPENSANDBOX_CA_FILE", file)
	if _, err := FromEnv(); err == nil {
		t.Fatal("missing bundle accepted")
	}
	if err := os.WriteFile(file, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := FromEnv(); err == nil {
		t.Fatal("malformed bundle accepted")
	}
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, nil).list(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_CA_FILE", "")
	other, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(other, nil).list(context.Background()); err == nil {
		t.Fatal("other clients trusted the private CA")
	}
}
