package engine

import (
	"encoding/json"
	"testing"

	"agentflow/internal/domain"
)

func TestRouteDecisionsCompatible(t *testing.T) {
	base := domain.WorkflowDefinition{
		Nodes: []domain.WorkflowNode{
			{ID: "router", Name: "Router", DefaultTarget: "fallback"},
			{ID: "fast", Name: "Fast"},
			{ID: "fallback", Name: "Fallback"},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "e1", Source: "router", Target: "fast", Condition: &domain.WorkflowCondition{Type: "route", Equals: json.RawMessage(`"yes"`)}},
			{ID: "e2", Source: "router", Target: "fallback"},
		},
	}
	nodes := map[string]*domain.NodeRun{
		"router": {NodeID: "router", RouteDecision: &domain.RouteDecision{SelectedEdges: map[string]bool{"e1": true}}},
	}

	// Non-routing edits on nodes are allowed.
	sameGraph := base
	sameGraph.Nodes = append([]domain.WorkflowNode(nil), base.Nodes...)
	sameGraph.Nodes[1].Name = "Fast (updated prompt)"
	if !routeDecisionsCompatible(base, sameGraph, nodes) {
		t.Fatal("expected compatible refresh when decided node edges are unchanged")
	}

	// Changing a decided node's outgoing edge target must be rejected.
	changedEdge := base
	changedEdge.Edges = append([]domain.WorkflowEdge(nil), base.Edges...)
	changedEdge.Edges[0].Target = "other"
	if routeDecisionsCompatible(base, changedEdge, nodes) {
		t.Fatal("expected incompatible refresh when decided node edge target changed")
	}

	// Changing a decided node's defaultTarget must be rejected.
	changedDefault := base
	changedDefault.Nodes = append([]domain.WorkflowNode(nil), base.Nodes...)
	changedDefault.Nodes[0].DefaultTarget = "fast"
	if routeDecisionsCompatible(base, changedDefault, nodes) {
		t.Fatal("expected incompatible refresh when decided node defaultTarget changed")
	}
}
