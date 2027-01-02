package domain

import "fmt"

// ValidateKeepProcesses validates the optional keep-processes flag. A flagged
// node stays an ordinary LOOP script whose sandbox is not reaped on node
// completion, so only script nodes may hold it.
func ValidateKeepProcesses(workflow WorkflowDefinition) error {
	for _, node := range workflow.Nodes {
		if node.KeepProcesses && node.Type != "script" && node.Type != "command" {
			return fmt.Errorf("node %s: only script nodes may keep processes", node.ID)
		}
	}
	return nil
}
