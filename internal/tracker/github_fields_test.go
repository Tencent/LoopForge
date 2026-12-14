package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGitHubWriterBinding(t *testing.T) {
	const env = "AGENTFLOW_GITHUB_ISSUE_CONNECTIONS_FILE"
	t.Setenv(env, "")
	if _, err := FieldConnectorFor("github", "p"); !errors.Is(err, ErrTrackerUnconfigured) {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "config.json")
	t.Setenv(env, file)
	for _, tc := range []struct {
		enabled bool
		slug    string
		want    error
	}{
		{false, "org/repo", ErrPushDisabled}, {true, "org/..", ErrTrackerConfig}, {true, "org/../other", ErrTrackerConfig}, {true, "org/repo", nil},
	} {
		raw, _ := json.Marshal(map[string]githubFields{"p": {Token: "test-only", WriteBack: tc.enabled, Repositories: map[string]string{"r": tc.slug}}})
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
		_, err := FieldConnectorFor("github", "p")
		if !errors.Is(err, tc.want) {
			t.Fatalf("got %v, want %v", err, tc.want)
		}
	}
	if _, err := FieldConnectorFor("github", "different"); !errors.Is(err, ErrTrackerUnconfigured) {
		t.Fatal(err)
	}
}

func TestGitHubPreviewAndVerifiedPatch(t *testing.T) {
	ctx := context.Background()
	original := githubIssue{ID: 42, Number: 7, Title: "Initial", Body: "Local brief", URL: "https://github.com/org/repo/issues/7", State: "open", UpdatedAt: time.Now().UTC().Truncate(time.Second)}
	local := original.issue(domain.Repository{ID: "r-1", ProjectID: "p"})
	local.Title = "Changed"
	var writes atomic.Int32
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/org/repo/issues/7" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected route")
			w.WriteHeader(403)
			return
		}
		v := original
		if r.Method == http.MethodPatch {
			var patch map[string]string
			if json.NewDecoder(r.Body).Decode(&patch) != nil || len(patch) != 1 || patch["title"] != "Changed" {
				t.Error("unexpected fields")
			}
			writes.Add(1)
		}
		if writes.Load() > 0 {
			v.Title = "Changed"
			v.UpdatedAt = v.UpdatedAt.Add(time.Second)
		}
		switch mode.Load() {
		case 1:
			v.Body = "remote edit"
		case 2:
			v.PullRequest = json.RawMessage("{}")
		case 3:
			v.ID++
		case 4:
			http.Redirect(w, r, "/moved", 302)
			return
		case 5:
			w.WriteHeader(429)
			return
		case 6:
			if r.Method == http.MethodPatch {
				w.WriteHeader(502)
				return
			}
		}
		_ = json.NewEncoder(w).Encode(v)
	}))
	defer srv.Close()
	c := githubFields{base: srv.URL, project: "p", Repositories: map[string]string{"r-1": "org/repo"}, Token: "fixture", WriteBack: true}
	preview, err := PreviewFields(ctx, c, local, 3)
	if err != nil || len(preview.Changes) != 1 || preview.Key != "org/repo#7" || writes.Load() != 0 {
		t.Fatal(preview, err)
	}
	reserveCount := 0
	reserve := func() error { reserveCount++; return nil }
	if _, err := ApplyFields(ctx, c, local, 4, preview.Revision, reserve); err != ErrPushConflict {
		t.Fatal(err)
	}
	for i, want := range []error{ErrPushConflict, ErrTrackerChanged, ErrTrackerChanged, ErrTrackerAccess, ErrTrackerThrottle} {
		mode.Store(int32(i + 1))
		if _, err := ApplyFields(ctx, c, local, 3, preview.Revision, reserve); err != want {
			t.Errorf("mode %d got %v", i+1, err)
		}
	}
	mode.Store(0)
	for _, v := range []domain.Issue{{}, {Source: "github", ProjectID: "another", ExternalRef: local.ExternalRef}, {ID: "gh-z-7", Source: "github", ProjectID: "p", ExternalRef: local.ExternalRef}} {
		if _, err := PreviewFields(ctx, c, v, 3); err == nil {
			t.Fatal("invalid binding")
		}
	}
	if writes.Load() != 0 || reserveCount != 0 {
		t.Fatal("unconfirmed patch")
	}
	for i := 0; i < 2; i++ {
		remote, err := ApplyFields(ctx, c, local, 3, preview.Revision, reserve)
		if err != nil || remote.Title != local.Title || remote.Description != original.Body {
			t.Fatal(err)
		}
	}
	if writes.Load() != 1 || reserveCount != 1 {
		t.Fatal("duplicate patch")
	}
	writes.Store(0)
	mode.Store(6)
	if _, err := ApplyFields(ctx, c, local, 3, preview.Revision, reserve); err != ErrPushUnverified {
		t.Fatal(err)
	}
	local.Description = strings.Repeat("x", 65537)
	writes.Store(0)
	mode.Store(0)
	if _, err := PreviewFields(ctx, c, local, 3); err != ErrPushRejected {
		t.Fatal(err)
	}
}
