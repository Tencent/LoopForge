package runner

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// The daemon proves its held session when re-registering, and persists
// whatever id the server returns (a legacy-style new id included).
func TestDaemonReregisterSendsSessionProofAndPersistsNewID(t *testing.T) {
	var proofs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proofs = append(proofs, r.Header.Get("X-Runner-Session"))
		_, _ = io.WriteString(w, `{"runnerId":"runner-new","sessionToken":"token-new","expiresAt":"2035-01-01T00:00:00Z"}`)
	}))
	defer server.Close()
	statePath := filepath.Join(t.TempDir(), "state.json")
	d, err := New(Config{ServerURL: server.URL, BootstrapToken: "boot", StatePath: statePath, Name: "proof"})
	if err != nil {
		t.Fatal(err)
	}
	d.state = daemonState{RunnerID: "runner-old", SessionToken: "token-old"}
	if err := d.reregister(context.Background()); err != nil {
		t.Fatal(err)
	}
	// A fresh machine (no id) sends no proof.
	d.state = daemonState{}
	if err := d.reregister(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(proofs) != 2 || proofs[0] != "token-old" || proofs[1] != "" {
		t.Fatalf("proofs = %q", proofs)
	}
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved daemonState
	if json.Unmarshal(raw, &saved) != nil || saved.RunnerID != "runner-new" || saved.SessionToken != "token-new" {
		t.Fatalf("saved state = %s", raw)
	}
}
