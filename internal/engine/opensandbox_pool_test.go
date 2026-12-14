package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestOpenSandboxPoolRequiresNative(t *testing.T) {
	e, s := retryEngine(t)
	e.ConfigureExecution("api-only", "test", 30*time.Second, false)
	e.ConfigureCloudRunnerPool(CloudRunnerPool{Label: "pool", Projects: []string{"platform"}, Required: true})
	r := domain.Runner{ID: "runner-osb-test", OS: "linux", RunnerVersion: domain.RunnerVersionCodeBuddyEnterprise, Labels: []string{"pool"}, NativeSandboxAvailable: true, Status: domain.RunnerStatusOnline}
	if err := s.PutRunner(r); err != nil {
		t.Fatal(err)
	}
	ec := domain.TelemetryContext{ProjectID: "platform", ExecutionPool: domain.ExecutionModeCloud, ExecutionRunnerID: r.ID}
	wf := domain.WorkflowDefinition{ID: "osb", Name: "scripts", ProjectID: "platform", AutoSelectSandbox: true, Nodes: []domain.WorkflowNode{{ID: "script", Type: "script", Name: "script", Script: "true"}}}
	got, _, err := e.selectSOPSandbox(t.Context(), wf, &ec, nil, "", "", true)
	if err != nil || got.Driver == domain.SandboxDriverDocker || !r.SupportsNativeSandbox(got.Driver) {
		t.Fatalf("auto selection chose %s: %v", got.Driver, err)
	}
	if e.candidateSupportsSandbox(autoAssignCandidate{runner: r}, domain.SandboxDriverDocker) {
		t.Fatal("auto-assign offered nested Docker")
	}
	wf.AutoSelectSandbox = false
	wf.SandboxProfileID = repo.DefaultSandboxProfileID
	if _, err := e.PreflightSOPDefinition(t.Context(), wf, nil, ec); err == nil || !strings.Contains(err.Error(), "OpenSandbox") {
		t.Fatalf("preflight did not reject Docker: %v", err)
	}
	if err := s.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if _, err := e.StartWithExecutionContext(wf.ID, "", domain.RepositoryContext{}, ec); err == nil || !strings.Contains(err.Error(), "OpenSandbox") {
		t.Fatalf("dispatch did not reject Docker: %v", err)
	}
	if err := e.requireRunnerSandboxVersion("ordinary", domain.SandboxProfile{Driver: domain.SandboxDriverDocker}); err != nil {
		t.Fatal(err)
	}
}
