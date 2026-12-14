package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJiraSearchAndResolve(t *testing.T) {
	for _, mode := range []string{"cloud", "dc"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.Method != "GET" || !strings.HasPrefix(q.Get("jql"), "project = \"APP\" ") || q.Get("maxResults") != "25" {
					t.Error("query")
				}
				if mode == "cloud" {
					email, pass, _ := r.BasicAuth()
					if r.URL.Path != "/rest/api/3/search/jql" || email != "reader" || pass != "fake" {
						t.Error("cloud settings")
					}
				} else if r.URL.Path != "/rest/api/2/search" || r.Header.Get("Authorization") != "Bearer fake" {
					t.Error("dc settings")
				}
				switch q.Get("nextPageToken") {
				case "deny":
					w.WriteHeader(403)
					return
				case "retry":
					w.WriteHeader(429)
					return
				case "redirect":
					http.Redirect(w, r, "/never-follow", 302)
					return
				case "bad":
					fmt.Fprint(w, `{"issues":[{"id":"3","key":"APP-1","fields":{"project":{"key":"BAD"},"summary":"private"}}]}`)
					return
				}
				fmt.Fprint(w, `{"total":2,"nextPageToken":"next","issues":[{"id":"200","key":"APP-1","fields":{"project":{"key":"APP"},"summary":"S","updated":"2026-12-01T11:12:13.123+0800","description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"first"}]},{"type":"paragraph","content":[{"type":"text","text":"second"}]}]},"status":{"name":"Open"}}}]}`)
			}))
			defer server.Close()
			data, _ := json.Marshal(map[string]JiraConnection{"p": {Mode: mode, ProjectKey: "APP", Email: "reader", Token: "fake", BaseURL: server.URL}})
			file := filepath.Join(t.TempDir(), "jira.json")
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("AGENTFLOW_JIRA_CONNECTIONS_FILE", file)
			if _, err := JiraForProject("other"); err != ErrJiraUnconfigured {
				t.Fatal(err)
			}
			j, err := JiraForProject("p")
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			page, err := j.Search(ctx, nil, "")
			if err != nil || len(page.Items) != 1 || page.Next != map[string]string{"dc": "1", "cloud": "next"}[mode] {
				t.Fatal(err, page.Next)
			}
			if data, _ := json.Marshal(page); strings.Contains(string(data), "first") || strings.Contains(string(data), "fake") {
				t.Fatal("preview disclosed hidden fields")
			}
			sel := page.Items[0].JiraSelection
			list, err := j.Resolve(ctx, []JiraSelection{sel})
			if err != nil || len(list) != 1 || list[0].Description != "first\nsecond" || !list[0].WithoutSOP() || !list[0].SkipDefaultRepository {
				t.Fatalf("resolve %v %v", list, err)
			}
			if _, err := j.Resolve(ctx, []JiraSelection{sel, sel}); err != ErrJiraQuery {
				t.Fatal(err)
			}
			sel.Revision = "stale"
			if _, err := j.Resolve(ctx, []JiraSelection{sel}); err != ErrJiraChanged {
				t.Fatal(err)
			}
			for _, key := range []string{"OTHER-1", "APP-01", "APP-1 OR 1=1", "APP-1,AAA-2"} {
				if _, err := j.Search(ctx, []string{key}, ""); err != ErrJiraQuery {
					t.Fatal(key, err)
				}
			}
			if mode == "cloud" {
				for cursor, want := range map[string]error{"deny": ErrJiraAuth, "retry": ErrJiraThrottle, "bad": ErrJiraAccess, "redirect": ErrJiraAccess} {
					if _, err := j.Search(ctx, nil, cursor); err != want {
						t.Fatal(cursor, err)
					}
				}
			}
		})
	}
}

func TestJiraBodySafety(t *testing.T) {
	for _, input := range []string{"", "{}", "[]", `{"type":"doc","content":[{"type":"text"}]}`, `{"type":"doc","content":[{"type":"extension"}]}`, `{"type":"doc","content":3}`, strings.Repeat(`{"type":"doc","content":[`, 50) + `{"type":"paragraph"}` + strings.Repeat("]}", 50)} {
		if _, err := jiraDescription(json.RawMessage(input)); err == nil {
			t.Fatal("malformed description accepted")
		}
	}
	for input, want := range map[string]string{"null": "", `"plain"`: "plain", `{"type":"doc","content":[]}`: ""} {
		if got, err := jiraDescription(json.RawMessage(input)); got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	a, err := jiraTimestamp("2026-12-01T11:12:13.123+0800")
	if err != nil {
		t.Fatal(err)
	}
	b, err := jiraTimestamp("2026-12-01T03:12:13.123Z")
	if err != nil || !a.Equal(b) {
		t.Fatal(a, b, err)
	}
}
