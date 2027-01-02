package domain

import "fmt"

// ValidateWorkflowDAG checks node identities and dependency edges. Failure
// routes are separate from the execution graph and may return to an ancestor.
func ValidateWorkflowDAG(wf WorkflowDefinition) error {
	indegree := make(map[string]int, len(wf.Nodes))
	for _, node := range wf.Nodes {
		if node.ID == "" {
			return fmt.Errorf("node id is required")
		}
		if _, exists := indegree[node.ID]; exists {
			return fmt.Errorf("duplicate node %s", node.ID)
		}
		indegree[node.ID] = 0
	}

	outgoing := make(map[string][]string)
	for _, edge := range wf.Edges {
		_, hasSource := indegree[edge.Source]
		_, hasTarget := indegree[edge.Target]
		if !hasSource || !hasTarget {
			return fmt.Errorf("edge references missing node")
		}
		indegree[edge.Target]++
		outgoing[edge.Source] = append(outgoing[edge.Source], edge.Target)
	}

	queue := make([]string, 0, len(wf.Nodes))
	for id, count := range indegree {
		if count == 0 {
			queue = append(queue, id)
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, target := range outgoing[queue[i]] {
			indegree[target]--
			if indegree[target] == 0 {
				queue = append(queue, target)
			}
		}
	}
	if len(queue) != len(wf.Nodes) {
		return fmt.Errorf("workflow must be a DAG; use rejectTo for controlled rework")
	}
	return nil
}
