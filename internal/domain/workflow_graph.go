package domain

import (
	"fmt"
	"unicode/utf8"
)

// MaxWorkflowNodeIDLength matches the node_id columns that persist a run
// (run_nodes, run_events, run_artifacts are varchar(64)). A longer node id can
// still be saved as a draft, but publishing the definition and starting a run
// both reject it before any run_nodes write.
const MaxWorkflowNodeIDLength = 64

// ValidateWorkflowNodeID rejects a node id that cannot be persisted with a run.
func ValidateWorkflowNodeID(id string) error {
	if utf8.RuneCountInString(id) > MaxWorkflowNodeIDLength {
		return fmt.Errorf("节点标识不能超过 %d 个字符", MaxWorkflowNodeIDLength)
	}
	return nil
}

// ValidateWorkflowDAG checks node identities and dependency edges. Failure
// routes are separate from the execution graph and may return to an ancestor.
func ValidateWorkflowDAG(wf WorkflowDefinition) error {
	indegree := make(map[string]int, len(wf.Nodes))
	for _, node := range wf.Nodes {
		if node.ID == "" {
			return fmt.Errorf("node id is required")
		}
		if err := ValidateWorkflowNodeID(node.ID); err != nil {
			return err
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
		return fmt.Errorf("依赖形成了循环：请去掉其中一条连线；需要返工请把下游节点的「失败打回」指向它（workflow must be a DAG. To remove the dependency loop, remove one of the wires, or point a later step's failure rework at it instead.）")
	}
	return nil
}
