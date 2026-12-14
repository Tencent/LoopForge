package engine

import (
	"testing"

	"agentflow/internal/domain"
)

func TestExecutionResourcesProjectBoundary(t *testing.T) {
	e, s := retryEngine(t)
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: "cloud", Projects: []string{"platform"}, Required: true})
	if err := s.PutProject(domain.Project{ID: "other-project", Name: "other", Key: "OTH"}); err != nil {
		t.Fatal(err)
	}
	for id, project := range map[string]string{"in": "platform", "out": "other-project"} {
		if err := s.PutRepository(domain.Repository{ID: id, ProjectID: project, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	repo := domain.RepositoryContext{RepositoryID: "in", CloneURL: "https://example.invalid/repo.git"}
	if _, ok, err := e.alignRunner(repo); err == nil || ok {
		t.Fatal("required pool failed open")
	}
	before := e.ExecutionResources("platform", 1)
	if len(before) == 0 || before[0].Kind != "cloud_pool" || before[0].Online || !before[0].Required {
		t.Fatalf("missing offline pool: %+v", before)
	}
	r := domain.Runner{ID: "runner-osb-ext-1", Name: "attached", RunnerVersion: domain.RunnerVersionCodeBuddyEnterprise, OS: "linux", Labels: []string{"cloud"}, NativeSandboxAvailable: true, Status: domain.RunnerStatusOnline}
	if err := s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	if target, ok, err := e.alignRunner(repo); err != nil || !ok || target.ID != r.ID {
		t.Fatalf("in-scope denied: %v", err)
	}
	repo.RepositoryID = "out"
	if _, ok, err := e.alignRunner(repo); err != nil || ok {
		t.Fatal("routed out-of-scope repository")
	}
	repo.RepositoryID = "unknown"
	if _, ok, err := e.alignRunner(repo); err == nil || ok {
		t.Fatal("unknown project routed")
	}
	for _, res := range e.ExecutionResources("other-project", 1) {
		if res.Kind == "opensandbox" || res.Kind == "cloud_pool" {
			t.Fatal("leaked external capacity")
		}
	}
	profiles := e.ExecutionResources("platform", 1)
	if len(profiles) == 0 || profiles[0].Ownership != "external" || profiles[0].Kind != "opensandbox" || !profiles[0].Online || len(profiles[0].Drivers) != 1 || profiles[0].Drivers[0] != "native" {
		t.Fatalf("wrong resources %+v", profiles)
	}
	_, err := e.bindPoolRunner(t.Context(), domain.Run{ExecutionContext: domain.TelemetryContext{ProjectID: "other-project", ExecutionRunnerID: r.ID, ExecutionPinned: true}}, "start")
	if err == nil {
		t.Fatal("revoked frozen runner kept receiving work")
	}
}
