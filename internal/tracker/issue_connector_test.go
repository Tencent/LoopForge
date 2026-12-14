package tracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestIssueConnectorCapabilities(t *testing.T) {
	providers := map[string]IssueConnectorSpec{}
	for _, spec := range IssueConnectors() {
		if !spec.Pull || providers[spec.Provider].Provider != "" {
			t.Fatal(spec)
		}
		providers[spec.Provider] = spec
	}
	for provider, want := range map[string]IssueConnectorSpec{
		"github":   {"github", true, true, false, false},
		"gongfeng": {"gongfeng", true, true, true, false},
		"tapd":     {"tapd", true, true, true, false},
		"jira":     {"jira", true, false, false, true},
		"gitlab":   {"gitlab", true, false, false, true},
	} {
		if providers[provider] != want {
			t.Fatal(provider, providers[provider])
		}
	}
	if _, err := FieldConnectorFor("unknown", "project"); err != ErrPushDisabled {
		t.Fatal(err)
	}
}

func TestTrackerPreservesJiraFormatting(t *testing.T) {
	j := JiraConnection{BaseURL: "https://example.invalid", ProjectKey: "APP", projectID: "p"}
	rich := json.RawMessage(`{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"hello","marks":[{"type":"strong"}]}]}]}`)
	var row jiraIssueRow
	row.ID, row.Key = "3", "APP-1"
	row.Fields.Summary = "Hello"
	row.Fields.Updated = "2026-11-01T12:00:00Z"
	row.Fields.Project.Key = "APP"
	row.Fields.Description = rich
	item, err := j.decodeRow(row)
	if err != nil {
		t.Fatal(err)
	}
	s := fieldSnapshot{item: item, raw: rich, validateBody: jiraBodyPolicy(rich)}
	local := item.Issue
	local.Title = "New title"
	if plan, err := planFieldUpdate(s, local, 1); err != nil || len(plan.Changes) != 1 || plan.Changes[0].Field != "title" {
		t.Fatal(err, plan)
	}
	local.Description = "New body"
	if _, err := planFieldUpdate(s, local, 1); err != ErrPushFormat {
		t.Fatal("rich text loss", err)
	}
}

func TestGitLabIssueLimits(t *testing.T) {
	var calls atomic.Int32
	var redirected atomic.Bool
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Store(true) }))
	defer foreign.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("per_page") != "25" {
			http.Redirect(w, r, foreign.URL, 307)
			return
		}
		w.Header().Set("X-Next-Page", "2")
		fmt.Fprint(w, `[{"confidential":true}]`)
	}))
	defer srv.Close()
	g := GitLabConnection{BaseURL: srv.URL, ProjectID: 12, Token: "only-test", project: "local"}
	for _, key := range []string{"1/notes", "../3", "0001", "?query"} {
		if _, err := g.Search(t.Context(), []string{key}, ""); err != ErrTrackerQuery {
			t.Fatal(key, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid ID sent to GitLab")
	}
	page, err := g.Search(t.Context(), nil, "")
	if err != nil || len(page.Items) != 0 || page.Next != "2" {
		t.Fatal("confidential issue or bad cursor", err, page)
	}
	if _, err := g.Search(t.Context(), []string{"#3"}, ""); err == nil || redirected.Load() {
		t.Fatal("followed redirect")
	}
	row := gitlabIssue{ID: 13, IID: 3, Title: "Title", ProjectID: 12, Description: json.RawMessage("null"), Updated: time.Now(), URL: srv.URL + "/group/project/-/issues/3"}
	item, err := g.decode(row)
	if err != nil {
		t.Fatal(err)
	}
	local := item.Issue
	local.Description = "New body\n /close"
	if _, err := planFieldUpdate(fieldSnapshot{item: item, validateBody: validateGitLabBody}, local, 1); err != ErrPushRejected {
		t.Fatal("quick action accepted", err)
	}
	row.ProjectID = 99
	if _, err := g.decode(row); err == nil {
		t.Fatal("foreign project accepted")
	}
	row.ProjectID, row.Confidential = 12, true
	if _, err := g.decode(row); err == nil {
		t.Fatal("confidential issue accepted")
	}
}
