package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"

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
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "release-admin")
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "0")
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "1")
	t.Setenv("LOOPFORGE_OFFLINE", "0")
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")

	started := make(chan chan int, 2)
	cache := &platformReleaseCache{client: &http.Client{Timeout: 3 * time.Second, Transport: githubTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != platformGitHubReleaseAPI {
			t.Errorf("release lookup requested %s", req.URL)
		}
		status := make(chan int, 1)
		started <- status
		select {
		case code := <-status:
			return &http.Response{
				StatusCode: code,
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v0.4.5","published_at":"2026-12-02T15:00:00Z"}`)),
			}, nil
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	})}}
	previous := platformReleases
	platformReleases = cache
	t.Cleanup(func() { platformReleases = previous })
	server := &Server{deps: &deps{}}
	route := gin.New()
	route.GET("/api/platform/release", server.platformRelease)
	type reply struct {
		platformRelease
		Checking bool `json:"checking"`
	}
	check := func(login string, want reply) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/platform/release", nil)
		if login != "" {
			ctx := context.WithValue(req.Context(), requestUserContextKey{}, &auth.User{LoginName: login})
			req = req.WithContext(ctx)
		}
		out := httptest.NewRecorder()
		route.ServeHTTP(out, req)
		var got reply
		if err := json.Unmarshal(out.Body.Bytes(), &got); err != nil || out.Code != http.StatusOK || got != want {
			t.Fatalf("release notice for %q = %d %s, decode error %v, want %+v", login, out.Code, out.Body.String(), err, want)
		}
	}
	beginResponse := func() chan int {
		t.Helper()
		select {
		case result := <-started:
			return result
		case <-time.After(time.Second):
			t.Fatal("background release check did not start")
			return nil
		}
	}
	waitForCache := func() {
		t.Helper()
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			cache.Lock()
			refreshing := cache.refreshing
			cache.Unlock()
			if !refreshing {
				return
			}
		}
		t.Fatal("background release check did not finish")
	}

	check("", reply{})
	check("member", reply{})
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "")
	check("release-admin", reply{})
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "0")
	check("release-admin", reply{})
	t.Setenv("LOOPFORGE_RELEASE_CHECK", "1")
	t.Setenv("LOOPFORGE_OFFLINE", "1")
	check("release-admin", reply{})
	t.Setenv("LOOPFORGE_OFFLINE", "0")

	check("release-admin", reply{Checking: true})
	status := beginResponse()
	// The upstream response is held back while more requests use the API.
	check("release-admin", reply{Checking: true})
	check("member", reply{})
	status <- http.StatusOK
	waitForCache()
	want := reply{platformRelease: platformRelease{Version: "v0.4.5", Date: "2026-12-02", URL: platformGitHubReleasePage + "v0.4.5"}}
	check("release-admin", want)
	check("member", reply{})
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.6")
	check("release-admin", reply{})

	// The previous release stays available during and after a failed refresh.
	t.Setenv("LOOPFORGE_RELEASE_VERSION", "v0.4.3")
	cache.Lock()
	cache.until = time.Time{}
	cache.Unlock()
	check("release-admin", want)
	beginResponse() <- http.StatusServiceUnavailable
	waitForCache()
	check("release-admin", want)
	cache.Lock()
	until := cache.until
	cache.Unlock()
	if delay := time.Until(until); delay < 14*time.Minute || delay > 15*time.Minute {
		t.Fatalf("failed refresh retry interval = %v", delay)
	}
	select {
	case <-started:
		t.Fatal("release cache started a duplicate lookup")
	default:
	}
}
