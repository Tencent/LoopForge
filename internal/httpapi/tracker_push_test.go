package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/tracker"
)

func TestTrackerRoundTrip(t *testing.T) {
	for _, kind := range []string{"cloud", "dc", "gitlab"} {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
			t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "")
			f := cvBNewHTTPFixture(t)
			const project = "tracker-round-trip"
			const secret = "secret-not-for-client"
			if err := f.s.PutUser(domain.User{LoginName: "tracker-observer"}); err != nil {
				t.Fatal(err)
			}
			viewer, _ := f.s.UserByLoginName("tracker-observer")
			if err := f.s.CreateProject(domain.Project{ID: project, Key: "TR", Name: "Tracker", OwnerID: f.user.ID, Members: []domain.ProjectMember{{UserID: viewer.ID, Role: domain.ProjectRoleViewer}}}); err != nil {
				t.Fatal(err)
			}
			provider, key, base, search := "jira", "APP-1", "/rest/api/3/issue/", "/rest/api/3/search/jql"
			if kind == "dc" {
				base, search = "/rest/api/2/issue/", "/rest/api/2/search"
			}
			if kind == "gitlab" {
				provider, key, base, search = "gitlab", "1", "/api/v4/projects/77/issues/", "/api/v4/projects/77/issues"
			}
			var mu sync.Mutex
			var title = "Original"
			var description any = "Before"
			var version = 1
			var puts int
			var reject int
			var archive bool
			var url string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if archive {
					archive = false
					now := time.Now()
					if err := f.s.SetProjectArchived(project, &now, f.user.ID); err != nil {
						t.Error(err)
					}
				}
				email, token, _ := r.BasicAuth()
				if kind == "dc" && r.Header.Get("Authorization") != "Bearer "+secret || kind == "cloud" && (email != "reader" || token != secret) || kind == "gitlab" && r.Header.Get("PRIVATE-TOKEN") != secret {
					t.Error("bad provider auth")
				}
				etag := fmt.Sprintf("\"v%d\"", version)
				if r.Method == "PUT" {
					puts++
					if r.Header.Get("If-Match") != etag || kind == "gitlab" && r.URL.Path != base+key || kind != "gitlab" && r.URL.Path != base+"200" {
						t.Error("wrong conditional target", r.URL.Path)
					}
					var patch map[string]any
					if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
						t.Error(err)
					}
					name := "title"
					if kind != "gitlab" {
						name = "summary"
						if len(patch) != 1 {
							t.Error("unexpected Jira payload")
						}
						patch, _ = patch["fields"].(map[string]any)
					}
					if len(patch) == 0 {
						t.Error("empty patch")
					}
					for k := range patch {
						if k != name && k != "description" {
							t.Error("unexpected update field", k)
						}
					}
					if reject != 0 && reject != 500 {
						http.Error(w, secret, reject)
						return
					}
					if v, ok := patch[name].(string); ok {
						title = v
					}
					if v, ok := patch["description"]; ok {
						description = v
						_, rich := v.(map[string]any)
						if rich != (kind == "cloud") {
							t.Error("wrong description encoding")
						}
					}
					version++
					if reject == 500 {
						http.Error(w, secret, 500)
						return
					}
					if kind != "gitlab" {
						w.WriteHeader(204)
					} else {
						fmt.Fprint(w, "{}")
					}
					return
				}
				if r.Method != "GET" || r.URL.Path != search && r.URL.Path != base+key {
					t.Error("wrong read", r.URL.Path)
				}
				w.Header().Set("ETag", etag)
				stamp := fmt.Sprintf("2026-12-01T00:00:%02dZ", version)
				var row any
				if kind == "gitlab" {
					row = map[string]any{"id": 200, "iid": 1, "project_id": 77, "title": title, "description": description, "updated_at": stamp, "web_url": url + "/group/project/-/issues/1", "state": "opened"}
					if r.URL.Path == search {
						row = []any{row}
					}
				} else {
					row = map[string]any{"id": "200", "key": key, "fields": map[string]any{"summary": title, "description": description, "updated": stamp, "project": map[string]any{"key": "APP"}}}
					if r.URL.Path == search {
						row = map[string]any{"issues": []any{row}, "isLast": true, "total": 1}
					}
				}
				if err := json.NewEncoder(w).Encode(row); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()
			mu.Lock()
			url = srv.URL
			mu.Unlock()
			path := filepath.Join(t.TempDir(), "connections.json")
			t.Setenv("AGENTFLOW_"+strings.ToUpper(provider)+"_CONNECTIONS_FILE", path)
			configure := func(enabled bool) {
				binding := map[string]any{"baseURL": srv.URL, "token": secret, "projectId": 77, "projectKey": "APP", "mode": kind, "email": "reader"}
				if enabled {
					binding["writeBack"] = true
				}
				b, _ := json.Marshal(map[string]any{project: binding})
				if err := os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			configure(false)
			t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			send := func(path string, actor domain.User, in any, want int) []byte {
				t.Helper()
				data, err := json.Marshal(in)
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("POST", path, bytes.NewReader(data))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				f.h.ServeHTTP(w, authedRequest(t, req, actor))
				if strings.Contains(w.Body.String(), secret) {
					t.Fatal("credential disclosed")
				}
				if w.Code != want {
					t.Fatalf("%s status %d want %d, %s", path, w.Code, want, w.Body.String())
				}
				return w.Body.Bytes()
			}
			query := map[string]any{"projectId": project}
			pull := func() {
				t.Helper()
				var page tracker.TrackerPage
				if err := json.Unmarshal(send("/api/issues/"+provider+"/preview", f.user, query, 200), &page); err != nil || len(page.Items) != 1 {
					t.Fatal(err)
				}
				selected := map[string]any{"projectId": project, "selected": []tracker.TrackerSelection{page.Items[0].JiraSelection}}
				var res struct{ Conflicts []string }
				if err := json.Unmarshal(send("/api/issues/"+provider+"/import", f.user, selected, 200), &res); err != nil || len(res.Conflicts) > 0 {
					t.Fatal("import failed", err)
				}
			}
			pull()
			issues := f.s.ProjectIssues(project)
			if len(issues) != 1 {
				t.Fatal("missing imported issue")
			}
			local := issues[0]
			preview := "/api/issues/" + local.ID + "/tracker-preview"
			apply := "/api/issues/" + local.ID + "/tracker-push"
			send(preview, f.user, query, 409)
			configure(true)
			send(preview, viewer, query, 403)
			local.Title = "Update"
			local.Description = "First paragraph\nSecond paragraph"
			send("/api/issues", f.user, local, 200)
			plan := func() map[string]any {
				t.Helper()
				var p tracker.PushPreview
				if err := json.Unmarshal(send(preview, f.user, query, 200), &p); err != nil || p.Key != key || p.Provider != provider || p.Unchanged || len(p.Changes) == 0 || p.Changes[0].After != local.Title || len(p.Revision) != 64 {
					t.Fatalf("bad plan %#v %v", p, err)
				}
				return map[string]any{"projectId": project, "revision": p.Revision, "confirmed": true, "title": "never send client fields"}
			}
			input := plan()
			send(apply, viewer, input, 403)
			send(apply, f.user, query, 400)
			configure(false)
			send(apply, f.user, input, 409)
			configure(true)
			local.Title = "Final"
			send("/api/issues", f.user, local, 200)
			send(apply, f.user, input, 409)
			input = plan()
			mu.Lock()
			version++
			mu.Unlock()
			send(apply, f.user, input, 409)
			input = plan()
			mu.Lock()
			archive = true
			mu.Unlock()
			send(apply, f.user, input, 404)
			if err := f.s.SetProjectArchived(project, nil, f.user.ID); err != nil {
				t.Fatal(err)
			}
			send(apply, f.user, input, 200)
			send(apply, f.user, input, 200)
			mu.Lock()
			if puts != 1 || title != "Final" {
				t.Error("duplicate or spoofed update", puts, title)
			}
			mu.Unlock()
			local, _ = f.s.Issue(local.ID)
			if local.ExternalRef.SourceContentHash != domain.TrackerBodyHash(local.Title, local.Description) || len(local.Operations) < 3 || !strings.Contains(local.Operations[len(local.Operations)-1].Detail, "已回写") {
				t.Fatal("missing audit or watermark")
			}
			local.Title = "Next"
			send("/api/issues", f.user, local, 200)
			input = plan()
			mu.Lock()
			reject = 412
			mu.Unlock()
			send(apply, f.user, input, 409)
			mu.Lock()
			reject = 500
			mu.Unlock()
			send(apply, f.user, input, 502)
			// The remote accepted the payload but lost the response. A second
			// submission re-reads the target and must not repeat that PUT.
			send(apply, f.user, input, 200)
			mu.Lock()
			if puts != 3 {
				t.Error("unexpected PUT count", puts)
			}
			mu.Unlock()
			pull()
			local, _ = f.s.Issue(local.ID)
			if local.ExternalRef.SourceContentHash != domain.TrackerBodyHash(local.Title, local.Description) || local.Title != "Next" {
				t.Fatal("reconciliation did not advance watermark")
			}
			mu.Lock()
			title = "Remote edit"
			version++
			mu.Unlock()
			send(preview, f.user, query, 409)
		})
	}
}
