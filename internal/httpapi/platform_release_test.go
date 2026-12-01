package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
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

func TestPlatformReleaseNoticeAndCache(t *testing.T) {
	previousClient := platformReleaseHTTP
	platformReleaseCache.Lock()
	previousRelease, previousExpiry := platformReleaseCache.release, platformReleaseCache.until
	platformReleaseCache.release, platformReleaseCache.until = platformRelease{}, time.Time{}
	platformReleaseCache.Unlock()
	t.Cleanup(func() {
		platformReleaseHTTP = previousClient
		platformReleaseCache.Lock()
		platformReleaseCache.release, platformReleaseCache.until = previousRelease, previousExpiry
		platformReleaseCache.Unlock()
	})
	calls := 0
	status := http.StatusOK
	platformReleaseHTTP = &http.Client{Transport: githubTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != platformGitHubReleaseAPI {
			t.Errorf("release lookup requested %s", req.URL)
		}
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v0.4.5","published_at":"2026-12-02T15:00:00Z"}`)),
		}, nil
	})}
	server := &Server{}
	route := gin.New()
	route.GET("/api/platform/release", server.platformRelease)
	check := func(want platformRelease, wantCalls int) {
		t.Helper()
		out := httptest.NewRecorder()
		route.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/platform/release", nil))
		var got platformRelease
		if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil || out.Code != http.StatusOK {
			t.Fatalf("release notice response = %d %s, decode error %v", out.Code, out.Body.String(), err)
		}
		if got != want || calls != wantCalls {
			t.Fatalf("release notice = %+v with %d upstream calls, want %+v with %d calls", got, calls, want, wantCalls)
		}
	}
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "1")
	t.Setenv("LOOPFORGE_OFFLINE", "0")
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "")
	check(platformRelease{}, 0)
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "0")
	check(platformRelease{}, 0)
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "1")
	t.Setenv("LOOPFORGE_OFFLINE", "1")
	check(platformRelease{}, 0)
	t.Setenv("LOOPFORGE_OFFLINE", "0")
	want := platformRelease{Version: "v0.4.5", Date: "2026-12-02", URL: platformGitHubReleasePage + "v0.4.5"}
	check(want, 1)
	check(want, 1)
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.6")
	check(platformRelease{}, 1)
	// A failed refresh keeps the last known release and backs off retries.
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")
	platformReleaseCache.Lock()
	platformReleaseCache.until = time.Time{}
	platformReleaseCache.Unlock()
	status = http.StatusServiceUnavailable
	check(want, 2)
	check(want, 2)
}
