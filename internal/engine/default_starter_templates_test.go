package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Decode the actual candidate seed rows, not a separately authored workflow fixture.
func loadStarterTemplates(t *testing.T) map[string]repo.GenericTemplate {
	t.Helper()
	raw, err := os.ReadFile("../../catalog/default-starter-v1/seed-candidate.sql")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^INSERT IGNORE INTO generic_templates .*VALUES \('([^']*)','[^']*','(.*)',UTC_TIMESTAMP\(\)\);$`)
	out := map[string]repo.GenericTemplate{}
	for _, line := range strings.Split(string(raw), "\n") {
		m := pattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var template repo.GenericTemplate
		if err := json.Unmarshal([]byte(strings.NewReplacer(`\\`, `\`, `''`, `'`).Replace(m[2])), &template); err != nil {
			t.Fatal(err)
		}
		if _, exists := out[m[1]]; exists {
			t.Fatal("duplicate template", m[1])
		}
		if m[1] != template.Workflow.ID {
			t.Fatal("seed ID mismatch", m[1])
		}
		out[m[1]] = template
	}
	for _, id := range []string{"generic-starter-artifacts", "generic-starter-approval", "generic-starter-pipeline"} {
		if _, ok := out[id]; !ok {
			t.Fatalf("missing starter %s", id)
		}
	}
	if len(out) != 3 {
		t.Fatalf("unexpected templates: %d", len(out))
	}
	return out
}

func TestDefaultStarterTemplateContracts(t *testing.T) {
	for id, template := range loadStarterTemplates(t) {
		wf := template.Workflow
		if !wf.Generic || wf.Status != "published" || wf.SandboxProfileID != repo.GenericDockerSandboxID || wf.ProjectID != "" || len(template.Agents)+len(template.Rules)+len(template.Skills) != 0 || len(wf.Requirements) != 0 || len(wf.ProjectCredentialIDs) != 0 {
			t.Fatalf("unsafe starter contract %s", id)
		}
		if err := validate(wf); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		for _, n := range wf.Nodes {
			if n.Type != "script" && n.Type != "approval" && n.Type != "sop" {
				t.Fatalf("%s: unexpected node %s", id, n.Type)
			}
			if len(n.CredentialEnv) != 0 || n.AgentID != "" || n.ExecutorID != "" {
				t.Fatalf("%s: credential/provider binding", id)
			}
			if n.Type == "script" && n.ExecutionScope != domain.ExecutionScopeRun {
				t.Fatalf("%s: script scope", id)
			}
		}
	}
}

func TestDefaultStarterTemplatesNativeRuntime(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, template := range loadStarterTemplates(t) { // Only substitute the sandbox for this host; all node and edge payloads remain exact.
		template.Workflow.SandboxProfileID = repo.TestNativeSandboxID
		if err := s.PutGenericTemplate(template); err != nil {
			t.Fatal(err)
		}
	}
	e := New(s, runtime.NewManagerWithLimit(filepath.Join(t.TempDir(), "workspaces"), 2))
	start := func(id string) domain.Run {
		t.Helper()
		r, err := e.StartWithExecutionContext(id, "Starter acceptance", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: 1})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	done := func(id string) domain.Run {
		t.Helper()
		r := waitRun(t, s, id, 25*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
		if r.Status != "succeeded" {
			for name, node := range r.Nodes {
				t.Logf("node %s: status=%s error=%s child=%s", name, node.Status, node.Error, node.ChildRunID)
				if child, ok := s.Run(node.ChildRunID); ok {
					for childName, childNode := range child.Nodes {
						t.Logf("child node %s status=%s error=%s output=%s", childName, childNode.Status, childNode.Error, childNode.Output)
					}
				}
			}
			t.Fatalf("run %s: %s", id, r.Status)
		}
		return r
	}
	has := func(r domain.Run, node, name, content string) {
		t.Helper()
		for _, a := range r.Artifacts {
			if a.NodeID == node && a.Name == name && strings.Contains(a.Content, content) {
				return
			}
		}
		t.Fatalf("missing artifact %s/%s in run %s: %+v", node, name, r.ID, r.Artifacts)
	}
	artifactRun := done(start("generic-starter-artifacts").ID)
	has(artifactRun, "verify", "verification", "artifact verified")
	approval := start("generic-starter-approval")
	waiting := waitRun(t, s, approval.ID, 15*time.Second, func(r domain.Run) bool { return r.Status == "waiting" })
	has(waiting, "prepare", "report", "awaiting approval")
	if waiting.Nodes["finish"].Status != "pending" {
		t.Fatal("finish ran without approval")
	}
	if err := e.Reject(approval.ID, domain.RejectRequest{NodeID: "approve", TargetID: "prepare", Reason: "test rework"}); err != nil {
		t.Fatal(err)
	}
	waitRun(t, s, approval.ID, 15*time.Second, func(r domain.Run) bool { return r.Status == "waiting" && r.Nodes["prepare"].Attempt == 2 })
	if err := e.Approve(approval.ID, "approve", ""); err != nil {
		t.Fatal(err)
	}
	has(done(approval.ID), "finish", "completion", "approved")
	pipeline := done(start("generic-starter-pipeline").ID)
	if pipeline.Nodes["child"].ChildRunID == "" {
		t.Fatal("pipeline did not execute child SOP")
	}
	has(pipeline, "child", "verification", "artifact verified")
	has(pipeline, "finish", "pipeline-result", "pipeline verified")
	// A nested pipeline must use its own control prefix, not the outer run's.
	wrapper := domain.WorkflowDefinition{ID: "starter-nested-wrapper", Name: "Nested wrapper", ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "outer", Type: "sop", SOPWorkflowID: "generic-starter-pipeline", MaxAttempts: 1, ArtifactOutputs: []domain.ArtifactContract{{Name: "pipeline-result", Path: "starter-pipeline/result.txt", Required: true}}}}}
	if err := s.PutWorkflow(wrapper); err != nil {
		t.Fatal(err)
	}
	has(done(start(wrapper.ID).ID), "outer", "pipeline-result", "pipeline verified")

	// A file in the shared checkout is not a substitute for a published artifact.
	broken := loadStarterTemplates(t)["generic-starter-artifacts"]
	broken.Workflow.ID = "starter-missing-artifact-negative"
	broken.Workflow.SandboxProfileID = repo.TestNativeSandboxID
	broken.Workflow.Nodes[0].ArtifactOutputs = nil
	if err := s.PutGenericTemplate(broken); err != nil {
		t.Fatal(err)
	}
	failed := waitRun(t, s, start(broken.Workflow.ID).ID, 15*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
	if failed.Status != "failed" || failed.Nodes["prepare"].Status != "succeeded" || failed.Nodes["verify"].Status != "failed" {
		t.Fatalf("missing artifact must fail verification, run status %s", failed.Status)
	}
	for _, a := range failed.Artifacts {
		if a.Name == "verification" {
			t.Fatal("false verification artifact published")
		}
	}

}
