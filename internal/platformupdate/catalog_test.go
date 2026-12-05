package platformupdate

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStableChannelAndUpgradeEligibility(t *testing.T) {
	const tag = "v0.10.0+20261201"
	c := NewCatalog()
	calls := 0
	var offline bool
	feed := `{"tag_name":"` + tag + `"}`
	manifest := `[{"tag":"` + tag + `","date":"2026-12-01","notes":"更新","notesEn":"Changes","upgradeFrom":"v0.4.3"}]`
	c.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if offline {
			return nil, errors.New("offline")
		}
		data := feed
		if r.URL.String() != releaseAPI {
			if r.URL.String() != taggedSource+tag+"/internal/platformupdate/releases.json" {
				t.Fatalf("untrusted catalog URL %s", r.URL)
			}
			data = manifest
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	history := c.Cached().History
	if len(history) < 13 {
		t.Fatal("missing offline platform history")
	}
	// Keep the simulated releases newer than the starting catalog even as
	// future releases are added to the bundled history.
	c.snapshot.History = []Release{{Tag: "v0.4.3", Date: "2026-11-26"}}
	s := c.Check(false)
	target, ok := s.Update("v0.4.3")
	if !ok || !target.CanUpgradeFrom("v0.4.3") || target.CanUpgradeFrom("v0.4.2") || target.CanUpgradeFrom("dev") || calls != 2 || s.CheckedAt == "" {
		t.Fatalf("first check %+v, calls %d", s, calls)
	}
	for _, installed := range []string{tag, "v0.10.0+20261202", "v1.0.0", "dev"} {
		if _, ok := s.Update(installed); ok {
			t.Errorf("offered downgrade or duplicate to %s", installed)
		}
	}
	if c.Check(true).Latest != tag || calls != 2 {
		t.Fatal("rapid checks must share the same result")
	}
	offline = true
	c.attempt = time.Time{}
	failed := c.Check(true)
	if !failed.CheckFailed || failed.History[0] != target || failed.CheckedAt != s.CheckedAt {
		t.Fatalf("lost cached history: %+v", failed)
	}
	if _, ok := failed.Update("v0.4.3"); ok {
		t.Fatal("offered stale update after offline check")
	}
	offline = false
	for _, invalid := range []string{`{"tag_name":"v9.9.9","draft":true}`, `{"tag_name":"v9.9.9","prerelease":true}`, `{"tag_name":"local-v7.0.0"}`, `{"tag_name":"v9.0.0-rc.1"}`} {
		feed = invalid
		c.attempt = time.Time{}
		if !c.Check(true).CheckFailed {
			t.Errorf("accepted non-stable release %s", feed)
		}
	}
	feed = `{"tag_name":"v0.11.0+20261202","published_at":"2026-12-02T08:00:00Z"}`
	const next = "v0.11.0+20261202"
	c.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		data := feed
		if r.URL.String() != releaseAPI {
			data = manifest
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	c.attempt = time.Time{}
	unconfirmed := c.Check(true)
	target, ok = unconfirmed.Update(tag)
	if !ok || target.Tag != next || !unconfirmed.NotesUnavailable || target.CanUpgradeFrom(tag) {
		t.Fatal("a confirmed release with missing notes must offer only a manual upgrade")
	}
	manifest = `[{"tag":"` + next + `","date":"2026-12-02","notes":"更新","notesEn":"Changes","upgradeFrom":"v0.4.3"}]`
	c.attempt = time.Time{}
	confirmed := c.Check(true)
	target, ok = confirmed.Update(tag)
	if !ok || confirmed.NotesUnavailable || !target.CanUpgradeFrom(tag) {
		t.Fatal("a later check must recover the tagged release notes and compatibility")
	}
}

func TestConfirmedReleaseWithoutPublishedDateStillNotifies(t *testing.T) {
	const next = "v0.11.0+20261202"
	c := NewCatalog()
	c.snapshot.History = []Release{{Tag: "v0.4.3", Date: "2026-11-26"}}
	c.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != releaseAPI {
			return nil, errors.New("raw.githubusercontent.com unreachable")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + next + `"}`))}, nil
	})
	s := c.Check(true)
	target, ok := s.Update("v0.4.3")
	if s.CheckFailed || s.Latest != next || !s.NotesUnavailable || !ok || target.Tag != next {
		t.Fatalf("lost a GitHub-confirmed release: %+v", s)
	}
	if target.Date != "2026-12-02" || target.CanUpgradeFrom("v0.4.3") {
		t.Fatalf("fallback row must date the release from its tag and offer only a manual upgrade: %+v", target)
	}
}

func TestBuildVersionAndDates(t *testing.T) {
	history := NewCatalog().Cached().History
	for _, tc := range []struct{ tag, date, display string }{
		{"v0.4.3", "2026-11-26", "v0.4.3+20261126"},
		{"v1.2.3-rc.1+20261201", "2026-12-01", "v1.2.3-rc.1+20261201"},
		{"bad-tag", "2026-11-30", "dev+20261130"},
	} {
		t.Setenv("LOOPFORGE_RELEASE_VERSION", tc.tag)
		t.Setenv("LOOPFORGE_BUILD_DATE", "2026-11-30")
		b := Current("abc1234", history)
		if b.Date != tc.date || b.Version != tc.display {
			t.Errorf("build %+v for %s", b, tc.tag)
		}
	}
	for _, bad := range []string{"v1.2", "v1.02.3", "v1.2.3+20260229", "v1.2.3+build", "v1.2.3;id", "local-v1.2.3"} {
		if ValidTag(bad) {
			t.Errorf("accepted tag %q", bad)
		}
	}
	if ImageTag("v1.2.3+20261201") != "1.2.3_20261201" {
		t.Fatal("wrong OCI tag")
	}
}
