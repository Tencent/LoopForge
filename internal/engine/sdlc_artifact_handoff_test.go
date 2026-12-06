package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"encoding/json"
	"testing"
	"time"
)

func TestSDLCExplicitParentArtifactHandoff(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	// The second child reads the archived input in its own run namespace, not a mutable workspace output.
	child := domain.WorkflowDefinition{ID: "sdlc-handoff-child", Name: "Consumer", ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "consume", Type: "script", ScriptLanguage: "shell", Script: `set -eu; grep -Fx 'accepted contract' ".agentflow/inputs/${AGENTFLOW_ARTIFACT_INPUT_PREFIX}sop-parent-produce/contract.txt"; printf 'consumed\n' > consumed.txt`, ArtifactOutputs: []domain.ArtifactContract{{Name: "consumed", Path: "consumed.txt", MediaType: "text/plain", Required: true}}, MaxAttempts: 1}}}
	if err := s.PutWorkflow(child); err != nil {
		t.Fatal(err)
	}
	var parent domain.WorkflowDefinition
	raw := `{"id":"sdlc-handoff-parent","name":"Parent","projectId":"platform","sandboxProfileId":"test-native","nodes":[{"id":"produce","name":"Produce","type":"script","script":"printf 'accepted contract\\n' > contract.txt","artifactOutputs":[{"name":"contract","path":"contract.txt","mediaType":"text/plain","required":true}],"maxAttempts":1},{"id":"child","type":"sop","sopWorkflowId":"sdlc-handoff-child","sopArtifactInputs":[{"sourceNodeId":"produce","name":"contract"}],"artifactOutputs":[{"name":"consumed","path":"consumed.txt","mediaType":"text/plain","required":true}],"maxAttempts":1}],"edges":[{"id":"e","source":"produce","target":"child","when":"success"}]}`
	if err := json.Unmarshal([]byte(raw), &parent); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(parent); err != nil {
		t.Fatal(err)
	}
	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	run, err := e.StartWithExecutionContext(parent.ID, "test", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	finished := waitRun(t, s, run.ID, 20*time.Second, func(r domain.Run) bool { return domain.TerminalRunStatus(r.Status) })
	if finished.Status != "succeeded" {
		t.Fatalf("parent status %s, child error %s", finished.Status, finished.Nodes["child"].Error)
	}
	for _, a := range finished.Artifacts {
		if a.NodeID == "child" && a.Name == "contract" {
			t.Fatal("inherited input was re-exported")
		}
		if a.NodeID == "child" && a.Name == "consumed" && a.Content == "consumed\n" {
			return
		}
	}
	t.Fatal("missing child deliverable")
}

func TestSDLCParentHandoffRejectsUnsafeEvidence(t *testing.T) {
	makeRuns := func() (domain.Run, domain.Run) {
		parent := domain.Run{ID: "parent", ExecutionContext: domain.TelemetryContext{ProjectID: "p", ResponsibleUserID: 1}, WorkflowSnapshot: domain.WorkflowDefinition{Nodes: []domain.WorkflowNode{{ID: "source", Type: "script", ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: "report.md", MediaType: "text/markdown", Required: true}}}, {ID: "child", Type: "sop", SOPWorkflowID: "child-wf", SOPArtifactInputs: []domain.SOPArtifactInput{{SourceNodeID: "source", Name: "report"}}}}, Edges: []domain.WorkflowEdge{{Source: "source", Target: "child"}}}, Nodes: map[string]*domain.NodeRun{"source": {Status: "succeeded", Attempt: 2}, "child": {Status: "running", Attempt: 1}}}
		parent.Artifacts = []domain.Artifact{newArtifact(parent.ID, "source", 2, "report", "report.md", "text/markdown", []byte("current evidence"))}
		child := domain.Run{ID: "child-run", WorkflowID: "child-wf", WorkflowSnapshot: domain.WorkflowDefinition{ID: "child-wf", ProjectID: "p"}, ExecutionContext: domain.TelemetryContext{ParentRunID: "parent", ParentNodeID: "child", ProjectID: "p", ResponsibleUserID: 1}}
		return parent, child
	}
	cases := map[string]func(*domain.Run, *domain.Run){
		"missing":                  func(p, c *domain.Run) { p.Artifacts = nil },
		"stale attempt":            func(p, c *domain.Run) { p.Artifacts[0].Attempt = 1 },
		"failed source":            func(p, c *domain.Run) { p.Nodes["source"].Status = "failed" },
		"tampered bytes":           func(p, c *domain.Run) { p.Artifacts[0].Content = "wrong" },
		"ambiguous":                func(p, c *domain.Run) { p.Artifacts = append(p.Artifacts, p.Artifacts[0]) },
		"repository scoped":        func(p, c *domain.Run) { p.Artifacts[0].RepositoryDir = "repo" },
		"wrong project":            func(p, c *domain.Run) { c.ExecutionContext.ProjectID = "other" },
		"foreign child definition": func(p, c *domain.Run) { c.WorkflowSnapshot.ProjectID = "other" },
		"wrong subject":            func(p, c *domain.Run) { c.ExecutionContext.ResponsibleUserID = 2 },
		"wrong parent":             func(p, c *domain.Run) { c.ExecutionContext.ParentRunID = "other" },
		"wrong source path":        func(p, c *domain.Run) { p.Artifacts[0].Path = "unrelated.md" },
		"reserved child node":      func(p, c *domain.Run) { c.WorkflowSnapshot.Nodes = []domain.WorkflowNode{{ID: "sop-parent-source"}} },
		"child not active":         func(p, c *domain.Run) { p.Nodes["child"].Status = "pending" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p, c := makeRuns()
			mutate(&p, &c)
			if err := inheritParentSOPInputs(p, &c); err == nil {
				t.Fatal("unsafe evidence accepted")
			}
		})
	}
	p, c := makeRuns()
	if err := inheritParentSOPInputs(p, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Artifacts) != 1 || c.Artifacts[0].SHA256 != p.Artifacts[0].SHA256 || c.Artifacts[0].RunID != c.ID {
		t.Fatalf("incorrect frozen artifact %+v", c.Artifacts)
	}
	_, files, _ := runnerArtifactInputs(c.WorkflowSnapshot, domain.WorkflowNode{ID: "consume"}, c, true)
	if len(files) != 1 || files[0].SHA256 != p.Artifacts[0].SHA256 {
		t.Fatalf("runner missed inherited input: %+v", files)
	}
	t.Run("shared catalog child definition", func(t *testing.T) {
		pShared, cShared := makeRuns()
		cShared.WorkflowSnapshot.ProjectID = ""
		if err := inheritParentSOPInputs(pShared, &cShared); err != nil {
			t.Fatalf("shared catalog child workflow rejected: %v", err)
		}
		if len(cShared.Artifacts) != 1 || cShared.Artifacts[0].SHA256 != pShared.Artifacts[0].SHA256 {
			t.Fatalf("incorrect frozen artifact for shared catalog child: %+v", cShared.Artifacts)
		}
	})
}
