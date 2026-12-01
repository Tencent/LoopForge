package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlatformReleaseIsNewer(t *testing.T) {
	for _, tc := range []struct {
		current string
		latest  string
		want    bool
	}{
		{"v0.4.9", "v0.4.10", true},
		{"v0.4.10", "v0.4.10", false},
		{"v0.4.10-rc.2", "v0.4.10", true},
		{"v0.5.0-rc.1", "v0.4.10", false},
		{"v0.4.10", "v0.5.0-rc.1", false},
		{"main", "v0.4.10", false},
	} {
		if got := platformReleaseIsNewer(tc.current, tc.latest); got != tc.want {
			t.Errorf("current %s with latest %s: got %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestFetchPlatformRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("unexpected release request headers: %v", r.Header)
		}
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"tag_name":"v0.4.5","published_at":"2026-12-02T15:00:00Z","html_url":"https://example.com"}`)
	}))
	defer server.Close()
	want := platformRelease{Version: "v0.4.5", Date: "2026-12-02", URL: platformGitHubReleasePage + "v0.4.5"}
	if got := fetchPlatformRelease(server.Client(), server.URL); got != want {
		t.Fatalf("release = %+v, want %+v", got, want)
	}
	if got := fetchPlatformRelease(server.Client(), server.URL+"/error"); got != (platformRelease{}) {
		t.Fatalf("release from failed lookup = %+v", got)
	}
}
