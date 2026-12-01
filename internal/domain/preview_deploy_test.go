package domain

import (
	"strings"
	"testing"
)

func TestAttachPreviewDeploy(t *testing.T) {
	base := WorkflowDefinition{
		Nodes: []WorkflowNode{{ID: "impl", Type: "agent"}, {ID: "accept", Type: "approval"}},
		Edges: []WorkflowEdge{{ID: "e1", Source: "impl", Target: "accept"}},
	}
	compose := &PreviewContract{Enabled: true, Kind: PreviewKindCompose}

	// With an approval gate the deploy goes right before it: impl → deploy → accept.
	wf := base
	wf.Preview = compose
	got, err := AttachPreviewBuild(wf)
	if err != nil || len(got.Nodes) != 3 || got.Nodes[2].ID != PreviewDeployNodeID {
		t.Fatalf("insert: %v %+v", err, got.Nodes)
	}
	if edges := edgePairs(got.Edges); edges != "impl>af-preview-deploy,af-preview-deploy>accept" {
		t.Fatalf("deploy edges = %s", edges)
	}
	// Without a gate it is appended after the success sinks.
	noGate := WorkflowDefinition{Preview: compose, Nodes: []WorkflowNode{{ID: "impl", Type: "agent"}, {ID: "test", Type: "script"}}, Edges: []WorkflowEdge{{ID: "e1", Source: "impl", Target: "test"}}}
	if appended, _ := AttachPreviewBuild(noGate); edgePairs(appended.Edges) != "impl>test,test>af-preview-deploy" {
		t.Fatalf("append edges = %s", edgePairs(appended.Edges))
	}
	if again, _ := AttachPreviewBuild(got); len(again.Nodes) != 3 || len(again.Edges) != len(got.Edges) {
		t.Fatal("attach must be idempotent")
	}

	// A user-placed static build node is replaced in place on a kind switch.
	wf = base
	wf.Preview = &PreviewContract{Enabled: true}
	static, err := AttachPreviewBuild(wf)
	if err != nil {
		t.Fatal(err)
	}
	static.Edges = append(static.Edges, WorkflowEdge{ID: "after", Source: PreviewBuildNodeID, Target: "accept"})
	static.Preview = compose
	switched, err := AttachPreviewBuild(static)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range switched.Nodes {
		if IsPreviewBuildNode(n.ID) {
			t.Fatal("static build node survived a switch to compose")
		}
	}
	retargeted := 0
	for _, e := range switched.Edges {
		if e.Source == PreviewDeployNodeID || e.Target == PreviewDeployNodeID {
			retargeted++
		}
	}
	if retargeted != 2 {
		t.Fatalf("edges not retargeted: %+v", switched.Edges)
	}

	// Switching back to static or disabling drops the deploy node.
	switched.Preview = &PreviewContract{Enabled: true}
	back, _ := AttachPreviewBuild(switched)
	if hasPreviewNode(back, IsPreviewDeployNode) || !hasPreviewNode(back, IsPreviewBuildNode) {
		t.Fatalf("static after compose = %+v", back.Nodes)
	}
	switched.Preview = nil
	if off, _ := AttachPreviewBuild(switched); hasPreviewNode(off, IsPreviewDeployNode) {
		t.Fatal("disabled preview kept the deploy node")
	}
}

func TestAttachPreviewDeployKeepsManualPlacement(t *testing.T) {
	compose := &PreviewContract{Enabled: true, Kind: PreviewKindCompose}
	// A → node → B, placed by hand, for both kinds of preview node.
	for _, placed := range []string{PreviewBuildNodeID, PreviewDeployNodeID} {
		wf := WorkflowDefinition{
			Preview: compose,
			Nodes:   []WorkflowNode{{ID: "a", Type: "agent"}, {ID: placed, Type: "script", Script: "x", Position: Position{X: 333, Y: 44}}, {ID: "b", Type: "approval"}},
			Edges:   []WorkflowEdge{{ID: "in", Source: "a", Target: placed}, {ID: "out", Source: placed, Target: "b"}},
		}
		got, err := AttachPreviewBuild(wf)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Nodes) != 3 || got.Nodes[1].ID != PreviewDeployNodeID || got.Nodes[1].Position != (Position{X: 333, Y: 44}) {
			t.Fatalf("%s: nodes = %+v", placed, got.Nodes)
		}
		if len(got.Edges) != 2 || got.Edges[0].Source != "a" || got.Edges[0].Target != PreviewDeployNodeID || got.Edges[1].Source != PreviewDeployNodeID || got.Edges[1].Target != "b" {
			t.Fatalf("%s: B lost its upstream: %+v", placed, got.Edges)
		}
	}
}

func edgePairs(edges []WorkflowEdge) string {
	out := make([]string, 0, len(edges))
	for _, e := range edges {
		out = append(out, e.Source+">"+e.Target)
	}
	return strings.Join(out, ",")
}

func TestAttachPreviewDeployBeforeFirstGate(t *testing.T) {
	// plan → gate1 → impl → {review(reject→impl), gate2}; a reject edge into
	// gate1 is kept. The deploy goes before gate1, the first gate reached.
	wf := WorkflowDefinition{
		Preview: &PreviewContract{Enabled: true, Kind: PreviewKindCompose},
		Nodes: []WorkflowNode{{ID: "plan", Type: "agent"}, {ID: "impl", Type: "agent"}, {ID: "gate2", Type: "approval"},
			{ID: "gate1", Type: "approval", Position: Position{X: 300, Y: 20}}, {ID: "entry-gate", Type: "approval"}},
		Edges: []WorkflowEdge{{Source: "plan", Target: "gate1"}, {Source: "gate1", Target: "impl"}, {Source: "impl", Target: "gate2", When: "success"},
			{Source: "impl", Target: "gate1", When: "failure"}},
	}
	got, err := AttachPreviewBuild(wf)
	if err != nil {
		t.Fatal(err)
	}
	if edges := edgePairs(got.Edges); edges != "plan>af-preview-deploy,gate1>impl,impl>gate2,impl>gate1,af-preview-deploy>gate1" {
		t.Fatalf("edges = %s", edges)
	}
	if deploy := got.Nodes[len(got.Nodes)-1]; deploy.ID != PreviewDeployNodeID || deploy.Position.X != 300 {
		t.Fatalf("deploy = %+v", deploy)
	}
	// Static previews keep appending after the sinks.
	wf.Preview = &PreviewContract{Enabled: true}
	static, _ := AttachPreviewBuild(wf)
	for _, e := range static.Edges {
		if e.Target == "gate1" && e.Source == PreviewBuildNodeID {
			t.Fatal("static build moved before a gate")
		}
	}
	if !hasPreviewNode(static, IsPreviewBuildNode) || static.Edges[len(static.Edges)-1].Target != PreviewBuildNodeID {
		t.Fatalf("static edges = %s", edgePairs(static.Edges))
	}
}
