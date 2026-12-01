package domain

import "testing"

func TestValidateSOPArtifactInputs(t *testing.T) {
	fixture := func() WorkflowDefinition {
		return WorkflowDefinition{Nodes: []WorkflowNode{{ID: "source", Type: "script", ArtifactOutputs: []ArtifactContract{{Name: "report", Path: "report.md", MediaType: "text/markdown", Required: true}}}, {ID: "child", Type: "sop", SOPWorkflowID: "child-wf", SOPArtifactInputs: []SOPArtifactInput{{SourceNodeID: "source", Name: "report"}}}}, Edges: []WorkflowEdge{{Source: "source", Target: "child"}}}
	}
	if err := ValidateSOPArtifactInputs(fixture()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*WorkflowDefinition){
		"nonancestor":         func(w *WorkflowDefinition) { w.Edges = nil },
		"self":                func(w *WorkflowDefinition) { w.Nodes[1].SOPArtifactInputs[0].SourceNodeID = "child" },
		"missing declaration": func(w *WorkflowDefinition) { w.Nodes[0].ArtifactOutputs = nil },
		"optional":            func(w *WorkflowDefinition) { w.Nodes[0].ArtifactOutputs[0].Required = false },
		"binary":              func(w *WorkflowDefinition) { w.Nodes[0].ArtifactOutputs[0].MediaType = "application/octet-stream" },
		"repository scope":    func(w *WorkflowDefinition) { w.Nodes[0].ExecutionScope = ExecutionScopeRepositories },
		"duplicate": func(w *WorkflowDefinition) {
			w.Nodes[1].SOPArtifactInputs = append(w.Nodes[1].SOPArtifactInputs, w.Nodes[1].SOPArtifactInputs[0])
		},
		"unsafe name": func(w *WorkflowDefinition) { w.Nodes[1].SOPArtifactInputs[0].Name = "../report" },
		"wrong type":  func(w *WorkflowDefinition) { w.Nodes[1].Type = "agent" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			w := fixture()
			mutate(&w)
			if err := ValidateSOPArtifactInputs(w); err == nil {
				t.Fatal("invalid contract accepted")
			}
		})
	}
}
