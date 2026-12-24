package tracker

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func projectScopeStore() *memIssueStore {
	return &memIssueStore{
		issues: map[string]domain.Issue{},
		repositories: map[string]domain.Repository{
			"repo-on":  {ID: "repo-on", ProjectID: "on", Provider: "gongfeng", GongfengProjectID: "group/on"},
			"repo-off": {ID: "repo-off", ProjectID: "off", Provider: "gongfeng", GongfengProjectID: "group/off"},
		},
		projects: map[string]domain.Project{
			"on":  {ID: "on", AutoSyncEnabled: true},
			"off": {ID: "off"},
		},
	}
}

func TestPullAutoSyncsOnlyEnabledProjects(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := projectScopeStore()
	if err := svc.PullAuto(store); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Issue("gf-repo-on-7"); !ok {
		t.Fatalf("enabled project repository was not pulled: %v", store.issues)
	}
	if _, ok := store.Issue("gf-repo-off-7"); ok {
		t.Fatal("disabled project repository must not be pulled by auto-sync")
	}
	for _, entry := range svc.Logs() {
		if entry.ProjectID == "off" {
			t.Fatalf("auto-sync logged disabled project: %+v", entry)
		}
	}
}

func TestPullAutoNoopWhenNoProjectEnabled(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := projectScopeStore()
	store.projects["on"] = domain.Project{ID: "on"}
	if err := svc.PullAuto(store); err != nil {
		t.Fatal(err)
	}
	if len(store.issues) != 0 {
		t.Fatalf("auto-sync pulled with no enabled project: %v", store.issues)
	}
}

func TestPullProjectSyncsOnlyThatProject(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := projectScopeStore()
	if err := svc.PullProject(store, "off"); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Issue("gf-repo-off-7"); !ok {
		t.Fatalf("target project repository was not pulled: %v", store.issues)
	}
	if _, ok := store.Issue("gf-repo-on-7"); ok {
		t.Fatal("manual project sync must not pull another project")
	}
	if err := svc.PullProject(store, "missing"); err == nil {
		t.Fatal("missing project sync should fail")
	}
}

func TestLogsForProjectScopesEntries(t *testing.T) {
	svc := NewService()
	svc.addLog(domain.SyncLog{ID: "a", ProjectID: "on"})
	svc.addLog(domain.SyncLog{ID: "b", ProjectID: "off"})
	svc.addLog(domain.SyncLog{ID: "legacy"})
	logs := svc.LogsForProject("on")
	if len(logs) != 1 || logs[0].ID != "a" {
		t.Fatalf("project logs = %+v", logs)
	}
	if len(svc.LogsForProject("")) != 3 {
		t.Fatalf("unscoped logs = %+v", svc.Logs())
	}
}

func TestLogsForProjectAndSavedResultSurviveGlobalTruncation(t *testing.T) {
	svc := NewService()
	now := time.Now().UTC()
	round := svc.startSyncRound()
	svc.addLog(domain.SyncLog{ID: "a-gongfeng", ProjectID: "A", Source: "gongfeng", Action: "sync_issues", Status: "failed", Message: "A 工蜂认证失败", StartedAt: now, FinishedAt: now})
	for i := 0; i < 205; i++ {
		svc.addLog(domain.SyncLog{ID: fmt.Sprintf("b-%d", i), ProjectID: "B", Source: "github", Action: "sync_issues", Status: "success", StartedAt: now, FinishedAt: now})
	}
	svc.addLog(domain.SyncLog{ID: "a-tapd", ProjectID: "A", Source: "tapd", Action: "sync_stories", Status: "success", StartedAt: now.Add(time.Second), FinishedAt: now.Add(time.Second)})
	svc.endSyncRound(round)

	logs := svc.LogsForProject("A")
	if len(logs) != 2 || logs[0].ID != "a-tapd" || logs[1].ID != "a-gongfeng" {
		t.Fatalf("project logs were truncated by global logs: %+v", logs)
	}
	at, status, message, ok := svc.ProjectSyncResult("A")
	if !ok || !at.Equal(now.Add(time.Second)) || status != "failed" || message != "A 工蜂认证失败" {
		t.Fatalf("saved project result = %v %q %q %v", at, status, message, ok)
	}

	round = svc.startSyncRound()
	svc.addLog(domain.SyncLog{ID: "a-tapd-2", ProjectID: "A", Source: "tapd", Action: "sync_stories", Status: "success", StartedAt: now.Add(2 * time.Second), FinishedAt: now.Add(2 * time.Second)})
	svc.endSyncRound(round)
	at, status, message, ok = svc.ProjectSyncResult("A")
	if !ok || !at.Equal(now.Add(2*time.Second)) || status != "success" || message != "" {
		t.Fatalf("next round project result = %v %q %q %v", at, status, message, ok)
	}
}

func TestReconcileTAPDStaysWithinProjectScope(t *testing.T) {
	store := &memIssueStore{issues: map[string]domain.Issue{
		"tapd-on": {
			ID: "tapd-on", ProjectID: "on", Source: "tapd",
			ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "stale-on"},
		},
		"tapd-off": {
			ID: "tapd-off", ProjectID: "off", Source: "tapd",
			ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "stale-off"},
		},
	}}
	removed := reconcileTAPDIssues(store, map[string]bool{}, map[string]bool{"on": true})
	if removed["on"] != 1 || removed["off"] != 0 {
		t.Fatalf("removed = %v", removed)
	}
	if _, ok := store.Issue("tapd-off"); !ok {
		t.Fatal("scoped reconcile must not remove another project's TAPD issue")
	}
}

func sharedTAPDProjects() map[string]domain.Project {
	return map[string]domain.Project{
		"on":  {ID: "on", TAPDWorkspaceID: "10000000", TAPDIterationID: "it"},
		"off": {ID: "off", TAPDWorkspaceID: "10000000", TAPDIterationID: "it"},
	}
}

func TestPullProjectIsolatesSharedTAPDPool(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{TAPDMCPURL: gateway.URL})
	store := &memIssueStore{
		issues: map[string]domain.Issue{
			"tapd-100": {
				ID: "tapd-100", ProjectID: "off", Title: "B story", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "100", ExternalType: "story", ExternalURL: tapdWorkItemURL("10000000", "story", "100")},
			},
			"tapd-200": {
				ID: "tapd-200", ProjectID: "off", Title: "B bug", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "200", ExternalType: "bug", ExternalURL: tapdWorkItemURL("10000000", "bug", "200")},
			},
		},
		projects: sharedTAPDProjects(),
	}
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"tapd-100": "B story", "tapd-200": "B bug"} {
		issue, ok := store.Issue(id)
		if !ok || issue.Title != want || issue.ProjectID != "off" {
			t.Fatalf("other project issue %s was changed: %+v", id, issue)
		}
	}
	onIssues := 0
	for _, issue := range store.Issues() {
		if issue.ProjectID == "on" {
			onIssues++
			if issue.Title != "Story" && issue.Title != "Bug" {
				t.Fatalf("unexpected pulled issue: %+v", issue)
			}
		}
	}
	if onIssues != 2 || len(store.Issues()) != 4 {
		t.Fatalf("project isolation failed: on=%d all=%+v", onIssues, store.Issues())
	}
}

func TestPullAllIsolatesProjectsSharingTAPDPool(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{TAPDMCPURL: gateway.URL})
	store := &memIssueStore{issues: map[string]domain.Issue{}, projects: sharedTAPDProjects()}
	if err := svc.PullAll(store); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, issue := range store.Issues() {
		counts[issue.ProjectID]++
	}
	if counts["on"] != 2 || counts["off"] != 2 {
		t.Fatalf("shared TAPD pool counts = %v, issues=%+v", counts, store.Issues())
	}
}

func TestPullProjectDoesNotPruneOtherProjectIssues(t *testing.T) {
	store := &memIssueStore{
		issues: map[string]domain.Issue{
			"b-1": {
				ID: "b-1", ProjectID: "off", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "100", ExternalType: "story", ExternalURL: tapdWorkItemURL("10000000", "story", "100")},
			},
			"b-2": {
				ID: "b-2", ProjectID: "off", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "100", ExternalType: "story", ExternalURL: tapdWorkItemURL("10000000", "story", "100")},
			},
		},
		projects: map[string]domain.Project{"on": {ID: "on"}, "off": {ID: "off"}},
	}
	svc := NewService()
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	if len(store.Issues()) != 2 {
		t.Fatalf("scoped pull pruned another project: %+v", store.Issues())
	}
}

func TestPruneDuplicateExternalIssuesIsProjectScoped(t *testing.T) {
	ref := func() *domain.ExternalRef {
		return &domain.ExternalRef{Source: "tapd", ExternalID: "100", ExternalType: "story", ExternalURL: tapdWorkItemURL("10000000", "story", "100")}
	}
	store := &memIssueStore{issues: map[string]domain.Issue{
		"off-1": {ID: "off-1", ProjectID: "off", Source: "tapd", ExternalRef: ref()},
		"off-2": {ID: "off-2", ProjectID: "off", Source: "tapd", ExternalRef: ref()},
		"on-1":  {ID: "on-1", ProjectID: "on", Source: "tapd", ExternalRef: ref()},
	}}
	pruneDuplicateExternalIssues(store, map[string]bool{"on": true})
	if len(store.Issues()) != 3 {
		t.Fatalf("scoped prune changed another project: %+v", store.Issues())
	}
	pruneDuplicateExternalIssues(store, nil)
	if len(store.Issues()) != 2 {
		t.Fatalf("project-aware prune merged across projects: %+v", store.Issues())
	}
}

func TestStartPullRejectsBusyRequest(t *testing.T) {
	svc := NewService()
	store := projectScopeStore()
	if !svc.beginSync() {
		t.Fatal("could not reserve sync lock")
	}
	defer svc.endSync()
	prepared := false
	if err := svc.StartPull(store, "on", func() { prepared = true }); !errors.Is(err, ErrSyncInProgress) {
		t.Fatalf("StartPull busy error = %v", err)
	}
	if prepared {
		t.Fatal("busy StartPull refreshed shared configuration")
	}
}

func TestPullProjectDoesNotRewriteOldGongfengIssueFromAnotherProject(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := &memIssueStore{
		issues: map[string]domain.Issue{
			"gf-7": {
				ID: "gf-7", ProjectID: "off", Title: "B old", Source: "gongfeng",
				ExternalRef: &domain.ExternalRef{Source: "gongfeng", ExternalIID: 7, ExternalURL: "https://git.example/group/shared/issues/7"},
			},
		},
		repositories: map[string]domain.Repository{
			"repo-on": {ID: "repo-on", ProjectID: "on", Provider: "gongfeng", GongfengProjectID: "group/shared", WebURL: "https://git.example/group/shared"},
		},
		projects: map[string]domain.Project{"on": {ID: "on"}, "off": {ID: "off"}},
	}
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	other, ok := store.Issue("gf-7")
	if !ok || other.Title != "B old" || other.RepositoryID != "" || other.ProjectID != "off" {
		t.Fatalf("other project's old Gongfeng issue was rewritten: %+v", other)
	}
	onCount := 0
	for _, issue := range store.Issues() {
		if issue.ProjectID == "on" {
			onCount++
		}
	}
	if onCount != 1 || len(store.Issues()) != 2 {
		t.Fatalf("project isolation failed: on=%d all=%+v", onCount, store.Issues())
	}
}

func TestPullProjectKeepsOtherProjectIssueAfterRepositoryRebind(t *testing.T) {
	gateway := cvSTrackerGateway(t)
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := &memIssueStore{
		issues: map[string]domain.Issue{
			"gf-shared-7": {
				ID: "gf-shared-7", ProjectID: "off", RepositoryID: "shared", Title: "B old", Source: "gongfeng",
				ExternalRef: &domain.ExternalRef{Source: "gongfeng", ExternalIID: 7, ExternalURL: "https://git.example/group/old/issues/7"},
			},
		},
		repositories: map[string]domain.Repository{
			"shared": {ID: "shared", ProjectID: "on", Provider: "gongfeng", GongfengProjectID: "group/new", WebURL: "https://git.example/group/new"},
		},
		projects: map[string]domain.Project{"on": {ID: "on"}, "off": {ID: "off"}},
	}
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	other, ok := store.Issue("gf-shared-7")
	if !ok || other.ProjectID != "off" || other.Title != "B old" {
		t.Fatalf("rebound repository overwrote another project's issue: %+v", other)
	}
	pulled, ok := store.Issue("gf-on-shared-7")
	if !ok || pulled.ProjectID != "on" || pulled.RepositoryID != "shared" {
		t.Fatalf("project-scoped Gongfeng issue = %+v, all=%+v", pulled, store.Issues())
	}
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	if len(store.Issues()) != 2 {
		t.Fatalf("repeat pull duplicated project-scoped issue: %+v", store.Issues())
	}
	again, _ := store.Issue("gf-on-shared-7")
	if again.Title != pulled.Title || again.ExternalRef == nil || again.ExternalRef.ExternalIID != 7 {
		t.Fatalf("repeat pull did not match project-scoped issue: %+v", again)
	}
}

func TestPullProjectLogsGongfengParseFailureAfterSuccess(t *testing.T) {
	var broken atomic.Bool
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		text := `[]`
		if req.Method == "tools/call" && req.Params.Name == "search_project_issues" {
			switch {
			case broken.Load():
				text = `not-json`
			case req.Params.Arguments["state"] == "opened":
				text = `[{"id":101,"iid":7,"title":"Issue","description":"Body","state":"opened","priority":2,"created_at":"2026-01-01"}]`
			}
		}
		result := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, req.ID, cvSJSON(result))
	}))
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{GongfengMCPURL: gateway.URL})
	store := projectScopeStore()
	if err := svc.PullProject(store, "on"); err != nil {
		t.Fatal(err)
	}
	broken.Store(true)
	if err := svc.PullProject(store, "on"); err == nil {
		t.Fatal("pull with unparsable Gongfeng response succeeded")
	}
	logs := svc.LogsForProject("on")
	if len(logs) != 2 {
		t.Fatalf("project logs = %+v", logs)
	}
	if logs[0].Status != "failed" || !strings.Contains(logs[0].Message, "could not parse Gongfeng") {
		t.Fatalf("parse failure log = %+v", logs[0])
	}
	if logs[1].Status != "success" || logs[0].BatchID == "" || logs[1].BatchID == "" || logs[0].BatchID == logs[1].BatchID {
		t.Fatalf("sync rounds not isolated: %+v", logs)
	}
}

func TestPullAllTAPDReconcilesOnlyQueriedProjects(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		text := "{}"
		if req.Method == "tools/call" && req.Params.Name == "proxy_execute_tool" {
			tool := fmt.Sprint(req.Params.Arguments["tool_name"])
			args, _ := req.Params.Arguments["tool_args"].(map[string]any)
			iteration := fmt.Sprint(args["iteration_id"])
			switch tool {
			case "stories_get":
				if iteration == "it-b" {
					text = `{"data":[{"id":"100","name":"Story B","status":"open","priority":"high"}]}`
				} else {
					text = `{"data":[]}`
				}
			case "bugs_get":
				if iteration == "it-b" {
					text = `{"data":[{"id":"200","title":"Bug B","status":"new","priority":"middle"}]}`
				} else {
					text = `{"data":[]}`
				}
			}
		}
		result := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":%s}`, req.ID, cvSJSON(result))
	}))
	defer gateway.Close()
	svc := NewService()
	svc.Configure(domain.SyncConfig{TAPDMCPURL: gateway.URL})
	store := &memIssueStore{
		issues: map[string]domain.Issue{
			"tapd-100": {
				ID: "tapd-100", ProjectID: "A", Title: "A old", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "100", ExternalType: "story", ExternalURL: tapdWorkItemURL("ws", "story", "100")},
			},
			"tapd-333": {
				ID: "tapd-333", ProjectID: "C", Title: "C old", Source: "tapd",
				ExternalRef: &domain.ExternalRef{Source: "tapd", ExternalID: "333", ExternalType: "story", ExternalURL: tapdWorkItemURL("ws", "story", "333")},
			},
		},
		projects: map[string]domain.Project{
			"A": {ID: "A", TAPDWorkspaceID: "ws", TAPDIterationID: "it-a"},
			"B": {ID: "B", TAPDWorkspaceID: "ws", TAPDIterationID: "it-b"},
			"C": {ID: "C"},
		},
	}
	if err := svc.PullAll(store); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, issue := range store.Issues() {
		counts[issue.ProjectID]++
	}
	if counts["A"] != 0 || counts["B"] != 2 || counts["C"] != 1 {
		t.Fatalf("project counts = %v, issues=%+v", counts, store.Issues())
	}
}

func TestPullProjectLogsGongfengClientFailure(t *testing.T) {
	svc := NewService()
	svc.Configure(domain.SyncConfig{})
	store := &memIssueStore{
		projects: map[string]domain.Project{"on": {ID: "on"}},
		repositories: map[string]domain.Repository{
			"repo-on": {ID: "repo-on", ProjectID: "on", Provider: "gongfeng", GongfengProjectID: "group/on"},
		},
	}
	if err := svc.PullProject(store, "on"); err == nil {
		t.Fatal("pull with unconfigured Gongfeng client succeeded")
	}
	logs := svc.LogsForProject("on")
	if len(logs) != 1 || logs[0].Status != "failed" || !strings.Contains(logs[0].Message, "gongfeng client not configured") {
		t.Fatalf("project failure log = %+v", logs)
	}
}
