package runner

import (
	"path/filepath"
	"testing"
	"time"
)

func TestOpenSandboxSessionRestart(t *testing.T) {
	st := daemonState{RunnerID: "runner-osb-1234", ServerURL: "https://cloud.invalid", SessionToken: "local-test-session", ExpiresAt: time.Now().Add(4 * time.Minute)}
	cfg := Config{ServerURL: st.ServerURL, StatePath: filepath.Join(t.TempDir(), "state.json")}
	d := &Daemon{cfg: cfg}
	if err := d.saveState(st); err != nil {
		t.Fatal(err)
	}
	restarted := &Daemon{cfg: cfg}
	got, err := restarted.loadState()
	if err != nil || !got.usable() {
		t.Fatalf("managed restart would replay enrollment: %v", err)
	}
	got.RunnerID = "ordinary"
	if got.usable() {
		t.Fatal("changed ordinary session renewal margin")
	}
	got.RunnerID = st.RunnerID
	for _, expiry := range []time.Time{time.Time{}, time.Now().Add(-time.Minute)} {
		got.ExpiresAt = expiry
		if got.usable() {
			t.Fatal("accepted missing or expired managed session")
		}
	}
	st.ServerURL = ""
	if st.usable() {
		t.Fatal("accepted managed session without server binding")
	}
}
