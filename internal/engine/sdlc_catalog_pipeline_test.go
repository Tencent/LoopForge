package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Fixture orchestration only: exact draft graphs, contracts and approval edges;
// replace model-backed agent execution with deterministic local file writers.
// No fixture is eligible as a real behavioral evaluation or human review.
func TestSDLCCatalogPipelineTopologyNative(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	root := "../../catalog/universal-engineering-v1"
	load := func(dir string) []domain.WorkflowDefinition {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(root, dir, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		var result []domain.WorkflowDefinition
		for _, p := range files {
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var w domain.WorkflowDefinition
			if err := json.Unmarshal(raw, &w); err != nil {
				t.Fatal(err)
			}
			w.ProjectID = "platform"
			w.SandboxProfileID = repo.TestNativeSandboxID
			if err := validate(w); err != nil {
				t.Fatalf("%s: %v", w.ID, err)
			}
			result = append(result, w)
		}
		return result
	}
	sops, pipelines := load("sops"), load("pipelines")
	if len(sops) != 10 || len(pipelines) != 4 {
		t.Fatal("catalog shape changed")
	}
	for _, p := range pipelines {
		t.Run(p.ID, func(t *testing.T) {
			s, err := repo.OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			for _, w := range sops {
				w.Nodes = append([]domain.WorkflowNode(nil), w.Nodes...)
				for i := range w.Nodes {
					n := &w.Nodes[i]
					if n.Type != "agent" {
						continue
					}
					n.Type = "script"
					n.AgentID = ""
					n.ScriptLanguage = "shell"
					n.ExecutionScope = domain.ExecutionScopeRun
					n.Script = "set -eu\n"
					for _, a := range n.ArtifactOutputs {
						n.Script += "printf '%s\\n' " + shellSingleQuote(w.ID+":"+n.ID+":"+a.Name) + " > " + shellSingleQuote(a.Path) + "\n"
					}
				}
				if err := s.PutWorkflow(w); err != nil {
					t.Fatal(err)
				}
			}
			p.Nodes = append([]domain.WorkflowNode(nil), p.Nodes...)
			for i := range p.Nodes {
				n := &p.Nodes[i]
				if n.Type != "agent" {
					continue
				}
				n.Type = "script"
				n.AgentID = ""
				n.ScriptLanguage = "shell"
				n.ExecutionScope = domain.ExecutionScopeRun
				n.Script = "set -eu\n"
				for _, a := range n.ArtifactOutputs {
					n.Script += "printf '%s\\n' " + shellSingleQuote(p.ID+":"+n.ID+":"+a.Name) + " > " + shellSingleQuote(a.Path) + "\n"
				}
			}
			if err := s.PutWorkflow(p); err != nil {
				t.Fatal(err)
			}
			e := New(s, runtime.NewManagerWithLimit(t.TempDir(), 2))
			r, err := e.StartWithExecutionContext(p.ID, "synthetic topology fixture", domain.RepositoryContext{}, domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: 1})
			if err != nil {
				t.Fatal(err)
			}
			// Act as the test harness, not a real independent approver. Never approve a failed node.
			var approve func(string)
			approve = func(id string) {
				current, ok := s.RunProgress(id)
				if !ok {
					return
				}
				for _, n := range current.WorkflowSnapshot.Nodes {
					nr := current.Nodes[n.ID]
					if nr == nil {
						continue
					}
					if nr.ChildRunID != "" && !domain.TerminalRunStatus(nr.Status) {
						approve(nr.ChildRunID)
					}
					if n.Type == "approval" && nr.Status == "waiting_approval" {
						if err := e.Approve(id, n.ID, "fixture approval only"); err != nil {
							t.Fatalf("approve %s/%s: %v", id, n.ID, err)
						}
					}
				}
			}
			until := time.Now().Add(60 * time.Second)
			for time.Now().Before(until) {
				current, ok := s.RunProgress(r.ID)
				if ok && domain.TerminalRunStatus(current.Status) {
					break
				}
				approve(r.ID)
				time.Sleep(25 * time.Millisecond)
			}
			done, ok := s.Run(r.ID)
			if !ok || done.Status != "succeeded" {
				for name, n := range done.Nodes {
					t.Logf("%s %s %s", name, n.Status, n.Error)
					if c, ok := s.Run(n.ChildRunID); ok {
						for cn, cr := range c.Nodes {
							t.Logf("child %s %s %s", cn, cr.Status, cr.Error)
						}
					}
				}
				t.Fatalf("pipeline status %s", done.Status)
			}
			for _, n := range p.Nodes {
				if n.Type != "sop" {
					continue
				}
				child, ok := s.Run(done.Nodes[n.ID].ChildRunID)
				if !ok || child.Status != "succeeded" {
					t.Fatalf("missing successful child %s", n.ID)
				}
				count := 0
				for _, a := range child.Artifacts {
					if inheritedSOPInput(a) {
						count++
					}
				}
				if count != len(n.SOPArtifactInputs) {
					t.Fatalf("%s: inherited %d want %d", n.ID, count, len(n.SOPArtifactInputs))
				}
				for _, in := range n.SOPArtifactInputs {
					var expected *domain.Artifact
					for _, a := range done.Artifacts {
						if a.NodeID == in.SourceNodeID && a.Name == in.Name {
							copy := a
							expected = &copy
							break
						}
					}
					found := false
					for _, a := range child.Artifacts {
						if a.NodeID == sopParentInputPrefix+in.SourceNodeID && a.Name == in.Name && expected != nil && a.SHA256 == expected.SHA256 && a.Content == expected.Content {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("%s lost exact input %s/%s", n.ID, in.SourceNodeID, in.Name)
					}
				}
				for _, out := range n.ArtifactOutputs {
					found := false
					for _, a := range done.Artifacts {
						if a.NodeID == n.ID && a.Name == out.Name && strings.HasPrefix(a.Content, n.SOPWorkflowID+":") {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("%s missing child deliverable %s", n.ID, out.Name)
					}
				}
			}
		})
	}
}
