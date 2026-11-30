package domain

import (
	"fmt"
	"strings"
)

const (
	// PreviewDeployNodeID is the synthetic node that deploys compose preview
	// environments. It takes the static build node's place in the graph.
	PreviewDeployNodeID = "af-preview-deploy"
	PreviewDeployEdgeID = "af-preview-deploy-edge"
)

func IsPreviewDeployNode(id string) bool { return id == PreviewDeployNodeID }

// PreviewDeployNode is executed by the engine itself (never as a shell
// script): it pushes each work branch and dispatches preview_deploy. The
// script body only satisfies script-node validation and the canvas.
func PreviewDeployNode(position Position) WorkflowNode {
	return WorkflowNode{
		ID:             PreviewDeployNodeID,
		Name:           "部署预览环境",
		Type:           "script",
		ScriptLanguage: "shell",
		Script:         "# 平台步骤：部署 Compose 预览环境（由平台执行，不运行此脚本）",
		ExecutionScope: ExecutionScopeRun,
		OnFailure:      "fail",
		MaxAttempts:    1,
		Position:       position,
	}
}

// attachPreviewDeploy guarantees the compose deploy node. An existing deploy
// node is kept; a static build node left from a kind switch is replaced in
// place (same position and edges). Otherwise the node goes right before the
// first approval gate reached by success edges, so reviewers can open the
// preview, or, without such a gate, after every success sink like the static
// build node.
func attachPreviewDeploy(wf WorkflowDefinition) WorkflowDefinition {
	for _, node := range wf.Nodes {
		if IsPreviewDeployNode(node.ID) {
			return wf
		}
	}
	nodes := make([]WorkflowNode, 0, len(wf.Nodes)+1)
	replaced := false
	for _, node := range wf.Nodes {
		if IsPreviewBuildNode(node.ID) {
			nodes = append(nodes, PreviewDeployNode(node.Position))
			replaced = true
			continue
		}
		nodes = append(nodes, node)
	}
	if replaced {
		edges := make([]WorkflowEdge, 0, len(wf.Edges))
		for _, edge := range wf.Edges {
			if IsPreviewBuildNode(edge.Source) {
				edge.Source = PreviewDeployNodeID
			}
			if IsPreviewBuildNode(edge.Target) {
				edge.Target = PreviewDeployNodeID
			}
			edges = append(edges, edge)
		}
		wf.Nodes, wf.Edges = nodes, edges
		return wf
	}
	if gate, ok := firstApprovalGate(wf); ok {
		// Preview before human acceptance: the deploy takes the gate's
		// incoming success edges and leads into the gate.
		edges := make([]WorkflowEdge, 0, len(wf.Edges)+1)
		for _, edge := range wf.Edges {
			if edge.Target == gate.ID && successEdge(edge) {
				edge.Target = PreviewDeployNodeID
			}
			edges = append(edges, edge)
		}
		edges = append(edges, WorkflowEdge{ID: PreviewDeployEdgeID + "-1", Source: PreviewDeployNodeID, Target: gate.ID, When: "success"})
		wf.Nodes = append(nodes, PreviewDeployNode(Position{X: gate.Position.X, Y: gate.Position.Y + 140}))
		wf.Edges = edges
		return wf
	}
	sinks := previewSuccessSinks(wf)
	x, y := previewBuildPosition(wf.Nodes)
	wf.Nodes = append(nodes, PreviewDeployNode(Position{X: x, Y: y}))
	wf.Edges = append([]WorkflowEdge(nil), wf.Edges...)
	for i, source := range sinks {
		wf.Edges = append(wf.Edges, WorkflowEdge{
			ID:     fmt.Sprintf("%s-%d", PreviewDeployEdgeID, i+1),
			Source: source,
			Target: PreviewDeployNodeID,
			When:   "success",
		})
	}
	return wf
}

func successEdge(edge WorkflowEdge) bool {
	when := strings.TrimSpace(edge.When)
	return when == "" || strings.EqualFold(when, "success")
}

// firstApprovalGate is the approval node with success-edge predecessors and
// no other approval upstream of it; ties go to node order.
func firstApprovalGate(wf WorkflowDefinition) (WorkflowNode, bool) {
	upstream := map[string][]string{}
	for _, edge := range wf.Edges {
		if successEdge(edge) {
			upstream[edge.Target] = append(upstream[edge.Target], edge.Source)
		}
	}
	approval := map[string]bool{}
	for _, node := range wf.Nodes {
		approval[node.ID] = node.Type == "approval"
	}
	for _, node := range wf.Nodes {
		if !approval[node.ID] || len(upstream[node.ID]) == 0 {
			continue
		}
		seen, todo, gated := map[string]bool{}, append([]string(nil), upstream[node.ID]...), false
		for len(todo) > 0 && !gated {
			id := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if seen[id] {
				continue
			}
			seen[id] = true
			gated = approval[id]
			todo = append(todo, upstream[id]...)
		}
		if !gated {
			return node, true
		}
	}
	return WorkflowNode{}, false
}
