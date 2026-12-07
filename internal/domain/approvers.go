package domain

import (
	"fmt"
	"slices"
)

// NodeApprovers names the people who may decide an approval node. It only
// narrows the default rule: a designated user still needs write access to the
// run's project, and platform administrators can always decide. Empty keeps
// the default, where any project writer may decide.
type NodeApprovers struct {
	UserIDs []int64 `json:"userIds,omitempty"`
}

func (a *NodeApprovers) Empty() bool {
	return a == nil || len(a.UserIDs) == 0
}

// Allows reports whether userID is one of the designated approvers. An empty
// list designates nobody, so callers check Empty first.
func (a *NodeApprovers) Allows(userID int64) bool {
	return a != nil && userID > 0 && slices.Contains(a.UserIDs, userID)
}

// NormalizeNodeApprovers drops duplicates and returns nil when nothing is left,
// so an emptied editor field does not persist as {"userIds":[]}.
func NormalizeNodeApprovers(a *NodeApprovers) *NodeApprovers {
	if a == nil {
		return nil
	}
	ids := make([]int64, 0, len(a.UserIDs))
	for _, id := range a.UserIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return &NodeApprovers{UserIDs: ids}
}

// ValidateWorkflowApprovers keeps designated approvers on approval nodes, the
// only nodes a person decides as their whole step.
func ValidateWorkflowApprovers(workflow WorkflowDefinition) error {
	for _, node := range workflow.Nodes {
		if node.Approvers == nil {
			continue
		}
		if node.Type != "approval" {
			return fmt.Errorf("workflow node %q: only approval nodes can designate approvers", node.ID)
		}
		for _, id := range node.Approvers.UserIDs {
			if id <= 0 {
				return fmt.Errorf("workflow node %q has invalid approver user id %d", node.ID, id)
			}
		}
	}
	return nil
}

// ApprovalNodeApprovers returns the designated approvers of an approval node,
// or nil for other nodes and approval nodes open to every project writer.
func (w WorkflowDefinition) ApprovalNodeApprovers(nodeID string) *NodeApprovers {
	for _, node := range w.Nodes {
		if node.ID == nodeID && node.Type == "approval" && !node.Approvers.Empty() {
			return node.Approvers
		}
	}
	return nil
}

// AttachWaitingApprovers copies each waiting approval node's designated
// approvers onto its node state, which is where list views read them. Nodes
// that already carry approvers keep them: list summaries attach them before
// the workflow graph is dropped.
func AttachWaitingApprovers(nodes map[string]*NodeRun, workflow WorkflowDefinition) {
	for id, node := range nodes {
		if node == nil || node.Status != "waiting_approval" {
			continue
		}
		if approvers := workflow.ApprovalNodeApprovers(id); approvers != nil {
			node.Approvers = approvers
		}
	}
}
