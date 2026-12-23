package tracker

import (
	"errors"
	"testing"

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
	if err := svc.StartPull(store, "on"); !errors.Is(err, ErrSyncInProgress) {
		t.Fatalf("StartPull busy error = %v", err)
	}
}
