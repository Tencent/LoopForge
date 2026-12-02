package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestRepositorySandboxPreferenceForAutomaticSelection(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const project = "sandbox-preferences"
	if err := st.PutProject(domain.Project{ID: project, Name: project}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		if err := st.PutSandbox(domain.SandboxProfile{ID: id, Name: id, ProjectID: project, Driver: domain.SandboxDriverNative}); err != nil {
			t.Fatal(err)
		}
		if err := st.PutRepository(domain.Repository{ID: id, Name: id, ProjectID: project, PreferredSandboxID: id}); err != nil {
			t.Fatal(err)
		}
	}
	engine := New(st, nil)
	engine.SelectSOPSandbox = func(context.Context, SOPSandboxSelection) string {
		t.Fatal("a repository preference must not dispatch the model selector")
		return ""
	}
	selectProfile := func(repositories ...domain.RepositoryContext) (domain.SandboxProfile, string, error) {
		return engine.selectSOPSandboxForTargets(context.Background(), domain.WorkflowDefinition{AutoSelectSandbox: true}, domain.TelemetryContext{ProjectID: project}, repositories, "", "", func(domain.SandboxProfile) bool { return true }, nil, false)
	}
	first := domain.RepositoryContext{RepositoryID: "first"}
	profile, source, err := selectProfile(first)
	if err != nil || profile.ID != "first" || !strings.Contains(source, "仓库首选沙箱") {
		t.Fatalf("selected %q (%s), err=%v", profile.ID, source, err)
	}
	if _, _, err := selectProfile(first, domain.RepositoryContext{RepositoryID: "second"}); err == nil || !strings.Contains(err.Error(), "首选沙箱不同") {
		t.Fatalf("expected a shared-sandbox conflict, got %v", err)
	}
}
