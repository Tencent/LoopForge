package httpapi

import (
	"encoding/json"
	"testing"
)

func TestPlatformUpdateAccess(t *testing.T) {
	_, client, admin, member := platformSettingsFixture(t)
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")
	t.Setenv("LOOPFORGE_UPDATE_MODE", "compose-custom")
	const path = "/api/platform/updates"
	w := client.call(member, "GET", path, "", "")
	var status platformUpdateStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil || status.Current.Version != "v0.4.3+20261126" || len(status.History) == 0 || status.CanUpgrade || status.Mode != "custom" {
		t.Fatalf("member history: %d %s", w.Code, w.Body.String())
	}
	if w = client.call(member, "POST", path, "http://localhost", `{"target":"v1.0.0"}`); w.Code != 403 {
		t.Fatalf("member started upgrade: %d", w.Code)
	}
	if w = client.call(admin, "POST", path, "https://other.example", `{"target":"v1.0.0"}`); w.Code != 403 {
		t.Fatalf("cross-origin upgrade: %d", w.Code)
	}
	if w = client.call(admin, "POST", path, "http://localhost", `{"target":"latest"}`); w.Code != 400 {
		t.Fatalf("mutable target: %d", w.Code)
	}
}
