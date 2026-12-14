package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// Reproducible in-process sample, no external model or database. Run with
// -bench BenchmarkIssueTraffic -benchtime=8x -count=3 -cpu=2. Each subtest
// starts with the same project history and uses a pre-authenticated member.
func BenchmarkIssueTraffic(b *testing.B) {
	for _, item := range []struct{ name, method, url, body string }{
		{"Create", "POST", "/api/issues", `{"projectId":"sample","title":"New request","skipDefaultRepository":true,"sopMode":"none"}`},
		{"Page", "GET", "/api/issues?projectId=sample&limit=20", ""},
		{"IdlePoll", "GET", "/api/issues/i0/squad?since=0", ""},
	} {
		b.Run(item.name, func(b *testing.B) {
			b.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
			st, err := repo.OpenTest()
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(st.Close)
			if err := st.PutUser(domain.User{LoginName: "projectbench"}); err != nil {
				b.Fatal(err)
			}
			member, ok := st.UserByLoginName("projectbench")
			if !ok {
				b.Fatal("member missing")
			}
			p := domain.Project{ID: "sample", Name: "Queries", OwnerID: member.ID}
			if err := st.PutProject(p); err != nil {
				b.Fatal(err)
			}
			for i := 0; i < 200; i++ {
				kb := 8
				if i == 0 {
					kb = 256
				}
				if err := st.PutIssue(domain.Issue{ID: fmt.Sprintf("i%d", i), ProjectID: p.ID, Number: i + 1, Title: "Prior request", Description: strings.Repeat("x", kb<<10), SOPMode: domain.IssueSOPNone}); err != nil {
					b.Fatal(err)
				}
			}
			d := &deps{repo: st}
			ih := issuesHandlers{deps: d, tasks: &tasksHandlers{deps: d}}
			sh := squadHandlers{deps: d}
			ctx := context.WithValue(b.Context(), requestUserContextKey{}, domainUserToAuth(member))
			b.ReportAllocs()
			for b.Loop() {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequestWithContext(ctx, item.method, item.url, strings.NewReader(item.body))
				c.Request.Header.Set("Content-Type", "application/json")
				if item.name == "IdlePoll" {
					c.Params = gin.Params{{Key: "id", Value: "i0"}}
					sh.squad(c)
				} else {
					ih.issues(c)
				}
				if w.Code != 200 {
					b.Fatalf("unexpected response %d %.200s", w.Code, w.Body.String())
				}
			}
		})
	}
}

func TestIssuePageAndPollRecheckMembership(t *testing.T) {
	cl := newSquadClient(t)
	read := func(login string, offset int) issueListPage {
		t.Helper()
		r := httptest.NewRequest("GET", fmt.Sprintf("http://localhost/api/issues?projectId=squad-p&limit=2&offset=%d", offset), nil)
		r.AddCookie(cl.sessions[login])
		w := httptest.NewRecorder()
		cl.api.ServeHTTP(w, r)
		var page issueListPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Items == nil {
			t.Fatalf("%s response %d %.200s", login, w.Code, w.Body.String())
		}
		return page
	}
	if page := read("reader", 0); page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("reader page %+v", page)
	}
	if page := read("stranger", 0); page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("leaked project counts %+v", page)
	}
	if page := read("writer", 15); page.Total != 1 || page.Offset != 1 || len(page.Items) != 0 {
		t.Fatalf("out of range page %+v", page)
	}
	if got := cl.call("writer", "?since=0", nil, 200); !strings.Contains(got, `"canWrite":true`) {
		t.Fatal(got)
	}
	p, _ := cl.store.Project("squad-p")
	p.Members = []domain.ProjectMember{{UserID: cl.members["writer"], Role: "viewer"}}
	if err := cl.store.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if got := cl.call("writer", "?since=0", nil, 200); !strings.Contains(got, `"canWrite":false`) {
		t.Fatal(got)
	}
	cl.call("reader", "?since=0", nil, 403)
	if page := read("reader", 0); page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("revoked member sees project %+v", page)
	}
}

func TestSyncTasksDoesNotCancelWhenRunLookupFails(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	task := domain.Task{ID: "task", IssueID: "issue", RunID: "run", Status: "running", AgentID: "agent", WorkflowID: "workflow"}
	if err := st.PutTask(task); err != nil {
		t.Fatal(err)
	}
	if err := st.PutRun(domain.Run{ID: task.RunID, Status: "failed", Nodes: map[string]*domain.NodeRun{"a": {NodeID: "a", Status: "pending_input"}}}); err != nil {
		t.Fatal(err)
	}
	sync := func(want string) {
		t.Helper()
		h := tasksHandlers{deps: &deps{repo: st}}
		h.syncTasks()
		got, ok := st.Task(task.ID)
		if !ok || got.Status != want || got.AgentID != task.AgentID || got.WorkflowID != task.WorkflowID || got.RunID != task.RunID {
			t.Fatalf("task %+v, want %s with original metadata", got, want)
		}
	}
	// Force a failed status lookup in this isolated in-memory test store.
	if err := st.DB.Exec("ALTER TABLE runs RENAME TO offline_runs").Error; err != nil {
		t.Fatal(err)
	}
	sync("running")
	if err := st.DB.Exec("ALTER TABLE offline_runs RENAME TO runs").Error; err != nil {
		t.Fatal(err)
	}
	sync("running") // still awaiting user input
	if err := st.DB.Exec("UPDATE run_nodes SET status='failed' WHERE run_id=?", task.RunID).Error; err != nil {
		t.Fatal(err)
	}
	sync("failed")
}

// A bounded mixed burst on the real authenticated router. The fixture has
// one SQLite connection, so this exercises request contention and lock order.
func TestIssueConcurrentCreationPageAndSquadPoll(t *testing.T) {
	cl := newSquadClient(t)
	const rounds = 8
	start := make(chan struct{})
	var workers sync.WaitGroup
	for _, flow := range []struct{ login, path, method string }{
		{"owner", "/api/issues", "POST"},
		{"writer", "/api/issues", "POST"},
		{"reader", "/api/issues?projectId=squad-p&limit=3", "GET"},
		{"reader", "/api/issues/squad-i/squad?since=0", "GET"},
	} {
		workers.Go(func() {
			<-start
			for i := range rounds {
				body := ""
				if flow.method == "POST" {
					body = fmt.Sprintf(`{"projectId":"squad-p","title":"%s-%d","skipDefaultRepository":true,"sopMode":"none"}`, flow.login, i)
				}
				req := httptest.NewRequestWithContext(t.Context(), flow.method, "http://localhost"+flow.path, strings.NewReader(body))
				req.Header.Set("Origin", "http://localhost")
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(cl.sessions[flow.login])
				w := httptest.NewRecorder()
				cl.api.ServeHTTP(w, req)
				if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
					t.Errorf("%s %s %d %.200s", flow.login, flow.path, w.Code, w.Body.String())
					return
				}
				if strings.Contains(flow.path, "/squad?") && !strings.Contains(w.Body.String(), `"unchanged":true`) {
					t.Errorf("poll returned unexpected data %.200s", w.Body.String())
					return
				}
				if strings.Contains(flow.path, "limit=") {
					var page issueListPage
					if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Items) != min(3, page.Total) || page.Total < 1 || page.HasMore != (page.Total > 3) {
						t.Errorf("inconsistent page %.200s", w.Body.String())
						return
					}
				}
			}
		})
	}
	close(start)
	workers.Wait()
	seen := map[int]bool{}
	for _, issue := range cl.store.ProjectIssues("squad-p") {
		if seen[issue.Number] {
			t.Fatalf("duplicate number %d", issue.Number)
		}
		seen[issue.Number] = true
	}
	if len(seen) != rounds*2+1 {
		t.Fatalf("unexpected number of requirements %d", len(seen))
	}
}
