package engine

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Real engine regression using the catalog pipeline graph. The first SOP is a
// controlled failure fixture, not a model-backed behavioral evaluation.
func TestSDLCRequiredSOPFailureStopsPipeline(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	raw, err := os.ReadFile("../../catalog/universal-engineering-v1/pipelines/lf-pipeline-bug.json")
	if err != nil {
		t.Fatal(err)
	}
	var pipeline domain.WorkflowDefinition
	if err := json.Unmarshal(raw, &pipeline); err != nil {
		t.Fatal(err)
	}
	pipeline.ProjectID = "platform"
	pipeline.SandboxProfileID = repo.TestNativeSandboxID

	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, n := range pipeline.Nodes {
		if n.Type != "sop" {
			continue
		}
		script := "set -eu\n"
		for _, a := range n.ArtifactOutputs {
			script += "printf '%s\\n' 'fixture' > " + shellSingleQuote(a.Path) + "\n"
		}
		if n.ID == "stage-1" {
			script = "echo 'required child failed' >&2; exit 23"
		}
		child := domain.WorkflowDefinition{
			ID: n.SOPWorkflowID, Name: n.Name, ProjectID: "platform", SandboxProfileID: repo.TestNativeSandboxID,
			Nodes: []domain.WorkflowNode{{ID: "fixture", Type: "script", ScriptLanguage: "shell", Script: script, ArtifactOutputs: n.ArtifactOutputs, MaxAttempts: 1, ExecutionScope: domain.ExecutionScopeRun}},
		}
		if err := s.PutWorkflow(child); err != nil {
			t.Fatal(err)
		}
	}
	for i := range pipeline.Nodes {
		n := &pipeline.Nodes[i]
		if n.Type != "agent" {
			continue
		}
		n.Type = "script"
		n.AgentID = ""
		n.ScriptLanguage = "shell"
		n.ExecutionScope = domain.ExecutionScopeRun
		n.Script = "set -eu\n"
		for _, a := range n.ArtifactOutputs {
			n.Script += "printf '%s\\n' 'fixture' > " + shellSingleQuote(a.Path) + "\n"
		}
	}
	if err := s.PutWorkflow(pipeline); err != nil {
		t.Fatal(err)
	}

	e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
	r, err := e.StartWithExecutionContext(pipeline.ID, "required SOP failure fixture", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	finished := waitRun(t, s, r.ID, 15*time.Second, func(r domain.Run) bool {
		return domain.TerminalRunStatus(r.Status) || r.Status == "waiting"
	})
	if finished.Status != "failed" || finished.Nodes["stage-1"].Status != "failed" {
		t.Fatalf("required SOP failure must fail pipeline: parent=%s stage-1=%+v", finished.Status, finished.Nodes["stage-1"])
	}
	child, ok := s.Run(finished.Nodes["stage-1"].ChildRunID)
	if !ok || child.Status != "failed" || child.Nodes["fixture"].Status != "failed" {
		t.Fatalf("missing failed child execution: %+v", child)
	}
	for _, id := range []string{"stage-2", "accept"} {
		node := finished.Nodes[id]
		if node.Status != "pending" || node.Attempt != 0 || node.ChildRunID != "" {
			t.Fatalf("required failure must not permit downstream execution or approval: %s=%+v", id, node)
		}
	}
}

func TestSDLCExplicitSOPOutputMismatchStopsApproval(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	for _, tc := range []struct {
		name, path, media string
	}{
		{"wrong-path", "unexpected.md", "text/markdown"},
		{"wrong-media", "report.md", "text/plain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			child := domain.WorkflowDefinition{ID: "child", Name: "child", SandboxProfileID: repo.TestNativeSandboxID,
				Nodes: []domain.WorkflowNode{{
					ID: "produce", Type: "script", ScriptLanguage: "shell",
					Script:          "printf 'child result\\n' > " + shellSingleQuote(tc.path),
					ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: tc.path, MediaType: tc.media, Required: true}},
					MaxAttempts:     1, ExecutionScope: domain.ExecutionScopeRun,
				}},
			}
			parent := domain.WorkflowDefinition{ID: "parent", Name: "parent", SandboxProfileID: repo.TestNativeSandboxID,
				Nodes: []domain.WorkflowNode{
					{ID: "stage", Type: "sop", SOPWorkflowID: child.ID, MaxAttempts: 1,
						ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: "report.md", MediaType: "text/markdown", Required: true}}},
					{ID: "accept", Type: "approval", MaxAttempts: 1},
				},
				Edges: []domain.WorkflowEdge{{ID: "e", Source: "stage", Target: "accept", When: "success"}},
			}
			for _, w := range []domain.WorkflowDefinition{child, parent} {
				if err := s.PutWorkflow(w); err != nil {
					t.Fatal(err)
				}
			}
			e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
			r, err := e.Start(parent.ID, "explicit SOP contract mismatch")
			if err != nil {
				t.Fatal(err)
			}
			finished := waitRun(t, s, r.ID, 15*time.Second, func(r domain.Run) bool {
				return domain.TerminalRunStatus(r.Status) || r.Status == "waiting"
			})
			stage := finished.Nodes["stage"]
			finishedChild, ok := s.Run(stage.ChildRunID)
			if !ok || finishedChild.Status != "succeeded" {
				t.Fatalf("test requires a successful child producing an incompatible artifact: %+v", finishedChild)
			}
			if finished.Status != "failed" || stage.Status != "failed" ||
				finished.Nodes["accept"].Status != "pending" || finished.Nodes["accept"].Attempt != 0 {
				t.Fatalf("incompatible required child output must block approval: parent=%s stage=%s accept=%s", finished.Status, stage.Status, finished.Nodes["accept"].Status)
			}
			for _, artifact := range finished.Artifacts {
				if artifact.NodeID == "stage" && artifact.Name == "report" {
					t.Fatal("incompatible child artifact was published")
				}
			}
		})
	}
}

// Explicit outputs are versioned attempt-scoped artifacts, not merely names.
// Exercise the import boundary with a valid successful child, then corrupt one
// fact at a time. The legacy no-contract import has its own regression tests.
func TestSDLCChildOutputRequiresCurrentIntactArtifact(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(*domain.Run, *domain.WorkflowNode)
		wantErr   bool
		wantCount int
	}{
		{"valid", func(*domain.Run, *domain.WorkflowNode) {}, false, 1},
		{"stale-attempt", func(r *domain.Run, _ *domain.WorkflowNode) { r.Artifacts[0].Attempt = 1 }, true, 0},
		{"failed-producer", func(r *domain.Run, _ *domain.WorkflowNode) { r.Nodes["produce"].Status = "failed" }, true, 0},
		{"foreign-run", func(r *domain.Run, _ *domain.WorkflowNode) { r.Artifacts[0].RunID = "foreign" }, true, 0},
		{"wrong-body-hash", func(r *domain.Run, _ *domain.WorkflowNode) { r.Artifacts[0].Content = "tampered" }, true, 0},
		{"wrong-size", func(r *domain.Run, _ *domain.WorkflowNode) { r.Artifacts[0].Size++ }, true, 0},
		{"required-missing", func(r *domain.Run, _ *domain.WorkflowNode) { r.Artifacts = nil }, true, 0},
		{"optional-missing", func(r *domain.Run, n *domain.WorkflowNode) {
			r.Artifacts = nil
			n.ArtifactOutputs[0].Required = false
		}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := domain.Run{
				ID: "child", Status: "succeeded",
				Nodes: map[string]*domain.NodeRun{"produce": {Status: "succeeded", Attempt: 2}},
				Artifacts: []domain.Artifact{
					newArtifact("child", "produce", 2, "report", "report.md", "text/markdown", []byte("evidence")),
				},
			}
			node := domain.WorkflowNode{ID: "stage", ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: "report.md", MediaType: "text/markdown", Required: true}}}
			tc.change(&child, &node)
			got, err := importChildArtifacts("parent", node, 1, child)
			if (err != nil) != tc.wantErr || len(got) != tc.wantCount {
				t.Fatalf("imported %d artifacts, err=%v; want count=%d error=%v", len(got), err, tc.wantCount, tc.wantErr)
			}
			if tc.wantCount == 1 && (got[0].Content != "evidence" || got[0].RunID != "parent" || got[0].NodeID != "stage" || got[0].Attempt != 1) {
				t.Fatalf("successful handoff lost scope or evidence: %+v", got[0])
			}
		})
	}
}
