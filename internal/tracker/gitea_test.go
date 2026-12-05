package tracker

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func giteaTestStore(t *testing.T) (*repo.Store, int64) {
	t.Helper()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "alice"}); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByLoginName("alice")
	for _, c := range []struct{ host, platform, token string }{
		{"gitea.example.com", domain.GitPlatformGitea, "gitea-token"},
		{"git.example.net", domain.GitPlatformOther, "other-token"},
	} {
		if err := st.SaveGitHTTPCredential(user.ID, "", domain.GitHTTPCredentialSecret{
			GitHTTPCredential: domain.GitHTTPCredential{Name: c.host, Platform: c.platform, Host: c.host},
			Token:             c.token,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return st, user.ID
}

// Only a host the user saved as Gitea is queried for pull requests.
func TestGiteaMRProjectNeedsAGiteaCredential(t *testing.T) {
	st, userID := giteaTestStore(t)
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	if got := s.GiteaMRProject("https://gitea.example.com/team/app.git", userID); got != "gitea:gitea.example.com/team/app" {
		t.Fatalf("Gitea credential: %q", got)
	}
	for _, c := range []struct {
		url  string
		user int64
	}{
		{"https://git.example.net/team/app.git", userID},
		{"https://unknown.example.com/team/app.git", userID},
		{"https://gitea.example.com/team/app.git", 0},
		{"https://gitea.example.com/team/app.git", userID + 1},
	} {
		if got := s.GiteaMRProject(c.url, c.user); got != "" {
			t.Errorf("GiteaMRProject(%q, %d) = %q", c.url, c.user, got)
		}
	}
}

// Gitea 1.12 cannot filter by branch: the lookup pages through the open pull
// requests, then the closed ones, and keeps those from the work branch of the
// same repository into the target branch. It stops at the first page with a
// match because listing is slow on Gitea.
func TestFindBranchMRsIntoPagesThroughGiteaPullRequests(t *testing.T) {
	st, userID := giteaTestStore(t)
	// The server caps each page at two pull requests.
	open := map[string]string{
		"1": `[
			{"number":11,"state":"open","head":{"ref":"feat","sha":"fork","repo_id":9},"base":{"ref":"main","repo_id":5}},
			{"number":10,"state":"open","head":{"ref":"other","sha":"x","repo_id":5},"base":{"ref":"main","repo_id":5}}
		]`,
		"2": `[{"number":9,"state":"open","head":{"ref":"feat","sha":"y","repo_id":5},"base":{"ref":"release","repo_id":5}}]`,
	}
	closed := map[string]string{
		"1": `[
			{"number":8,"state":"closed","head":{"ref":"other","sha":"z","repo_id":5},"base":{"ref":"main","repo_id":5}},
			{"number":7,"state":"closed","head":{"ref":"x","sha":"z","repo_id":5},"base":{"ref":"main","repo_id":5}}
		]`,
		"2": `[
			{"number":3,"state":"closed","merged":true,"merged_at":"2026-11-01T10:00:00+08:00","head":{"ref":"feat","sha":"old","repo_id":5},"base":{"ref":"main","repo_id":5}},
			{"number":2,"state":"closed","head":{"ref":"feat","sha":"older","repo_id":5},"base":{"ref":"main","repo_id":5}}
		]`,
		"3": `[{"number":1,"state":"closed","head":{"ref":"feat","sha":"oldest","repo_id":5},"base":{"ref":"main","repo_id":5}}]`,
	}
	var requested []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		pages := map[string]map[string]string{"open": open, "closed": closed}[q.Get("state")]
		if r.Header.Get("Authorization") != "token gitea-token" || r.URL.Path != "/repos/team/app/pulls" || pages == nil || q.Get("sort") != "recentupdate" || q.Get("limit") != "50" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		requested = append(requested, q.Get("state")+q.Get("page"))
		body, ok := pages[q.Get("page")]
		if !ok {
			body = `[]`
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.gitHostAPIBase = srv.URL
	find := func() string {
		t.Helper()
		requested = nil
		mrs, err := s.FindBranchMRsInto(domain.BranchMRQuery{RemoteProject: "gitea:gitea.example.com/team/app", SourceBranch: "feat", TargetBranch: "main", ResponsibleUserID: userID})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, mr := range mrs {
			got = append(got, fmt.Sprintf("%d:%s:%s:%s", mr.IID, mr.GongfengState, mr.HeadSHA, mr.URL))
		}
		return strings.Join(got, ",")
	}

	// No open match: the open list ends on its shorter second page, and the
	// closed list stops at the first page with matches.
	if got := find(); got != "3:merged:old:https://gitea.example.com/team/app/pulls/3,2:closed:older:https://gitea.example.com/team/app/pulls/2" {
		t.Fatalf("pull requests = %v", got)
	}
	if strings.Join(requested, ",") != "open1,open2,closed1,closed2" {
		t.Fatalf("pages = %v", requested)
	}

	// An open match ends the lookup.
	open["2"] = `[{"number":12,"state":"open","head":{"ref":"feat","sha":"tip","repo_id":5},"base":{"ref":"main","repo_id":5}}]`
	if got := find(); got != "12:opened:tip:https://gitea.example.com/team/app/pulls/12" {
		t.Fatalf("pull requests = %v", got)
	}
	if strings.Join(requested, ",") != "open1,open2" {
		t.Fatalf("pages = %v", requested)
	}

	if _, err := s.FindBranchMRsInto(domain.BranchMRQuery{RemoteProject: "gitea:gitea.example.com/team/app", SourceBranch: "feat", TargetBranch: "main"}); err == nil || !strings.Contains(err.Error(), "Gitea 访问令牌") {
		t.Fatalf("a run without a responsible user's Gitea token cannot be verified: %v", err)
	}
}

// A Gitea PR registered by a user is refreshed with that user's credential.
func TestSyncRefreshesGiteaDeliveries(t *testing.T) {
	st, userID := giteaTestStore(t)
	const project = "gitea:gitea.example.com/team/app"
	if err := st.EnsureMRDeliveryState(project, 57, "https://gitea.example.com/team/app/pulls/57", "ISSUE-1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMRDeliveryRegisteredBy(project, 57, userID); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token gitea-token" || r.URL.Path != "/repos/team/app/pulls/57" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{"number":57,"state":"closed","merged":true,"merged_at":"2026-12-01T20:30:00+08:00","head":{"ref":"feat","sha":"tip"},"base":{"ref":"master"}}`)
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.gitHostAPIBase = srv.URL
	s.SyncMRDeliveryStatesOnce(st)

	key := domain.MRDeliveryKey{Project: project, IID: 57}
	got := st.MRDeliveryStatesMap([]domain.MRDeliveryKey{key})[key]
	if got.State != "merged" || got.TargetBranch != "master" || got.MergedAt.IsZero() || got.MergedAt.Hour() != 12 {
		t.Fatalf("Gitea delivery = %+v", got)
	}
}

// After a merged pull request's source branch is deleted, Gitea reports
// refs/pull/<number>/head as head.ref and keeps the branch name in head.label.
func TestGiteaLookupMergedPRAfterSourceBranchDeletion(t *testing.T) {
	st, userID := giteaTestStore(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != "closed" || q.Get("page") != "1" {
			fmt.Fprint(w, "[]")
			return
		}
		fmt.Fprint(w, `[{
			"number": 17,
			"state": "closed",
			"merged": true,
			"head": {
				"ref": "refs/pull/17/head",
				"label": "feature/example",
				"sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"repo_id": 5
			},
			"base": {"ref": "main", "label": "main", "repo_id": 5}
		}, {
			"number": 16,
			"state": "closed",
			"head": {"ref": "refs/pull/9/head", "label": "feature/example", "sha": "b", "repo_id": 5},
			"base": {"ref": "main", "label": "main", "repo_id": 5}
		}, {
			"number": 15,
			"state": "closed",
			"head": {"ref": "other", "label": "feature/example", "sha": "c", "repo_id": 5},
			"base": {"ref": "main", "label": "main", "repo_id": 5}
		}]`)
	}))
	defer srv.Close()
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.gitHostAPIBase = srv.URL

	got, err := s.FindBranchMRsInto(domain.BranchMRQuery{
		RemoteProject:     "gitea:gitea.example.com/team/app",
		SourceBranch:      "feature/example",
		TargetBranch:      "main",
		ResponsibleUserID: userID,
	})
	// head.label stands in only for this pull request's own internal ref.
	if err != nil || len(got) != 1 || got[0].IID != 17 || got[0].GongfengState != "merged" {
		t.Fatalf("wanted merged PR #17 after source branch deletion, got %v, err=%v", got, err)
	}
}
