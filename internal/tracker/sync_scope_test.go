package tracker

import (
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
