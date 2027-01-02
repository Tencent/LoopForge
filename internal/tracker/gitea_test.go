package tracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// giteaMergeService serves handle as the Gitea API of team/app and records
// each call without the repository prefix. Requests must carry the saved
// Gitea token.
func giteaMergeService(t *testing.T, handle func(w http.ResponseWriter, r *http.Request, body map[string]any) bool) (*Service, int64, *[]string) {
	t.Helper()
	st, userID := giteaTestStore(t)
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token gitea-token" {
			t.Errorf("authorization %q on %s %s", r.Header.Get("Authorization"), r.Method, r.URL)
		}
		var body map[string]any
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("%s %s body: %v", r.Method, r.URL.Path, err)
			}
		}
		calls = append(calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/repos/team/app"))
		if !handle(w, r, body) {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	s.gitHostAPIBase = srv.URL
	return s, userID, &calls
}

func shortenGiteaMergeableWait(t *testing.T, wait time.Duration) {
	t.Helper()
	oldWait, oldPoll := giteaMergeableWait, giteaMergeablePoll
	giteaMergeableWait, giteaMergeablePoll = wait, time.Millisecond
	t.Cleanup(func() { giteaMergeableWait, giteaMergeablePoll = oldWait, oldPoll })
}

func giteaMerge(source, target string, userID int64) domain.BranchMRMerge {
	return domain.BranchMRMerge{
		BranchMRQuery: domain.BranchMRQuery{RemoteProject: "gitea:gitea.example.com/team/app", SourceBranch: source, TargetBranch: target, ResponsibleUserID: userID},
		Title:         "LoopForge: issue #30",
		Description:   "notes",
	}
}

// Without an open pull request, the merge opens one from the work branch as
// the responsible user. It waits until Gitea has moved the pull request to
// the pushed work branch and finished its mergeability check, then merges it
// with a merge commit at that head and keeps the work branch.
func TestMergeBranchMRIntoOpensAndMergesGiteaPullRequest(t *testing.T) {
	shortenGiteaMergeableWait(t, time.Second)
	reads := 0
	s, userID, calls := giteaMergeService(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) bool {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/team/app/pulls":
			if r.URL.Query().Get("state") != "open" {
				return false
			}
			fmt.Fprint(w, `[]`)
		case "GET /repos/team/app/branches/feat/issue-30":
			fmt.Fprint(w, `{"commit":{"id":"work-tip"}}`)
		case "GET /repos/team/app/branches/agentflow/integration":
			fmt.Fprint(w, `{"commit":{"id":"base-tip"}}`)
		case "POST /repos/team/app/pulls":
			if body["head"] != "feat/issue-30" || body["base"] != "agentflow/integration" || body["title"] != "LoopForge: issue #30" || body["body"] != "notes" {
				t.Errorf("create body %v", body)
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"number":12,"state":"open"}`)
		case "GET /repos/team/app/pulls/12":
			// First still checking, then mergeable at an older head, then
			// mergeable at the pushed tip.
			reads++
			head := map[bool]string{true: "work-tip", false: "older"}[reads > 2]
			fmt.Fprintf(w, `{"number":12,"state":"open","mergeable":%t,"head":{"ref":"feat/issue-30","sha":%q}}`, reads > 1, head)
		case "POST /repos/team/app/pulls/12/merge":
			if body["Do"] != "merge" || body["MergeTitleField"] != "LoopForge: issue #30" || body["head_commit_id"] != "work-tip" || body["delete_branch_after_merge"] != false {
				t.Errorf("merge body %v", body)
			}
		default:
			return false
		}
		return true
	})
	ref, err := s.MergeBranchMRInto(giteaMerge("feat/issue-30", "agentflow/integration", userID))
	if err != nil || ref != "#12" {
		t.Fatalf("ref=%q err=%v", ref, err)
	}
	want := "GET /branches/feat/issue-30,GET /pulls,GET /branches/agentflow/integration,POST /pulls,GET /pulls/12,GET /pulls/12,GET /pulls/12,POST /pulls/12/merge"
	if got := strings.Join(*calls, ","); got != want {
		t.Fatalf("calls = %s", got)
	}
}

// The open pull request from the work branch is reused. A merge whose answer
// is a refusal although it landed counts as merged.
func TestMergeBranchMRIntoReusesOpenGiteaPullRequest(t *testing.T) {
	shortenGiteaMergeableWait(t, time.Second)
	merged := false
	s, userID, calls := giteaMergeService(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) bool {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/team/app/branches/feat":
			fmt.Fprint(w, `{"commit":{"id":"tip"}}`)
		case "GET /repos/team/app/pulls":
			fmt.Fprint(w, `[{"number":5,"state":"open","head":{"ref":"feat","sha":"tip","repo_id":5},"base":{"ref":"integ","repo_id":5}}]`)
		case "GET /repos/team/app/pulls/5":
			fmt.Fprintf(w, `{"number":5,"state":"open","merged":%t,"mergeable":true,"head":{"ref":"feat","sha":"tip"}}`, merged)
		case "POST /repos/team/app/pulls/5/merge":
			merged = true
			w.WriteHeader(http.StatusMethodNotAllowed)
		default:
			return false
		}
		return true
	})
	ref, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID))
	if err != nil || ref != "#5" {
		t.Fatalf("ref=%q err=%v", ref, err)
	}
	if got := strings.Join(*calls, ","); got != "GET /branches/feat,GET /pulls,GET /pulls/5,POST /pulls/5/merge,GET /pulls/5" {
		t.Fatalf("calls = %s", got)
	}
}

// Another instance may open the pull request first; its pull request is then
// merged instead.
func TestMergeBranchMRIntoMergesAConcurrentlyOpenedGiteaPullRequest(t *testing.T) {
	shortenGiteaMergeableWait(t, time.Second)
	lists := 0
	s, userID, _ := giteaMergeService(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) bool {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/team/app/pulls":
			lists++
			if lists == 1 {
				fmt.Fprint(w, `[]`)
			} else {
				fmt.Fprint(w, `[{"number":7,"state":"open","head":{"ref":"feat","sha":"tip","repo_id":5},"base":{"ref":"integ","repo_id":5}}]`)
			}
		case "GET /repos/team/app/branches/feat":
			fmt.Fprint(w, `{"commit":{"id":"tip"}}`)
		case "GET /repos/team/app/branches/integ":
			fmt.Fprint(w, `{"commit":{"id":"base"}}`)
		case "POST /repos/team/app/pulls":
			w.WriteHeader(http.StatusConflict)
		case "GET /repos/team/app/pulls/7":
			fmt.Fprint(w, `{"number":7,"state":"open","mergeable":true,"head":{"ref":"feat","sha":"tip"}}`)
		case "POST /repos/team/app/pulls/7/merge":
		default:
			return false
		}
		return true
	})
	if ref, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID)); err != nil || ref != "#7" {
		t.Fatalf("ref=%q err=%v", ref, err)
	}
}

// Nothing is opened when the work branch adds no commit, and nothing is
// called without the responsible user's Gitea credential. A pull request
// Gitea cannot merge, or refuses to merge, fails the merge.
func TestMergeBranchMRIntoGiteaRefusals(t *testing.T) {
	shortenGiteaMergeableWait(t, 20*time.Millisecond)
	workTip, mergeable, refuse := "same", true, false
	s, userID, calls := giteaMergeService(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) bool {
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/team/app/pulls":
			if refuse {
				fmt.Fprint(w, `[{"number":6,"state":"open","head":{"ref":"feat","sha":"tip","repo_id":5},"base":{"ref":"integ","repo_id":5}}]`)
			} else {
				fmt.Fprint(w, `[]`)
			}
		case "GET /repos/team/app/branches/feat":
			fmt.Fprintf(w, `{"commit":{"id":%q}}`, workTip)
		case "GET /repos/team/app/branches/integ":
			fmt.Fprint(w, `{"commit":{"id":"same"}}`)
		case "GET /repos/team/app/pulls/6":
			fmt.Fprintf(w, `{"number":6,"state":"open","mergeable":%t,"head":{"ref":"feat","sha":"tip"}}`, mergeable)
		case "POST /repos/team/app/pulls/6/merge":
			w.WriteHeader(http.StatusMethodNotAllowed)
		default:
			return false
		}
		return true
	})
	if ref, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID)); err != nil || ref != "" {
		t.Fatalf("same commit: ref=%q err=%v", ref, err)
	}
	if got := strings.Join(*calls, ","); got != "GET /branches/feat,GET /pulls,GET /branches/integ" {
		t.Fatalf("same commit opened a pull request: %s", got)
	}
	*calls = nil
	if _, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID+1)); err == nil || !strings.Contains(err.Error(), "Gitea 访问令牌") || len(*calls) != 0 {
		t.Fatalf("without a credential: err=%v calls=%v", err, *calls)
	}
	workTip, refuse = "tip", true
	if _, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID)); err == nil || !strings.Contains(err.Error(), "HTTP 405") {
		t.Fatalf("refused merge: %v", err)
	}
	mergeable = false
	*calls = nil
	if _, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID)); err == nil || !strings.Contains(err.Error(), "仍未确认 PR #6 可以合并") || strings.Contains(strings.Join(*calls, ","), "/merge") {
		t.Fatalf("unmergeable pull request: err=%v calls=%v", err, *calls)
	}
	mergeable, workTip = true, "newer"
	if _, err := s.MergeBranchMRInto(giteaMerge("feat", "integ", userID)); err == nil || !strings.Contains(err.Error(), "最新提交 newer") {
		t.Fatalf("pull request behind the work branch: %v", err)
	}
}
