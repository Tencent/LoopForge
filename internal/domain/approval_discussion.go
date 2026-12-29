package domain

// ApprovalReplayTargets describes shortcuts for a *single* approval attempt.
// Never guess a reviewer by name or by the order of nodes on the canvas.
type ApprovalReplayTargets struct {
	EditID   string `json:"editId,omitempty"`
	ReviewID string `json:"reviewId,omitempty"`
}

func (r Run) ApprovalReplayTargets(gateID string) ApprovalReplayTargets {
	var targets ApprovalReplayTargets
	if r.IsWorkspace() || r.HistoricalGroup() || r.Status != "waiting" || r.PauseRequested || r.CancelRequested || r.HasActiveNode() {
		return targets
	}
	for id, node := range r.Nodes {
		if node != nil && id != gateID && (node.Status == "waiting_approval" || node.Status == "cancelled") {
			return targets
		}
	}
	nodes := make(map[string]WorkflowNode)
	for _, node := range r.WorkflowSnapshot.Nodes {
		nodes[node.ID] = node
	}
	gate := nodes[gateID]
	if gate.Type != "approval" || r.Nodes[gateID] == nil || r.Nodes[gateID].Status != "waiting_approval" {
		return targets
	}
	// Retrying resets all descendants. Only offer the shortcut on an
	// unambiguous, unconditional path that leads back to this human gate.
	previous := func(id string) WorkflowNode {
		src := ""
		for _, edge := range r.WorkflowSnapshot.Edges {
			if edge.Target != id {
				continue
			}
			if src != "" || edge.Condition != nil || (edge.When != "" && edge.When != "success") {
				return WorkflowNode{}
			}
			src = edge.Source
		}
		n := nodes[src]
		if src == "" || n.Type != "agent" || n.DefaultTarget != "" || r.Nodes[src] == nil || r.Nodes[src].Status != "succeeded" {
			return WorkflowNode{}
		}
		for _, edge := range r.WorkflowSnapshot.Edges {
			if edge.Source == src && edge.Target != id {
				return WorkflowNode{}
			}
		}
		return n
	}
	review := previous(gateID)
	if review.ID == "" || (review.MetricStage != "testing" && (gate.RejectTo == "" || review.RejectTo != gate.RejectTo)) {
		return targets
	}
	targets.ReviewID = review.ID
	edit := previous(review.ID)
	if edit.ID != "" && edit.ID == gate.RejectTo && edit.RetryStrategy != "full_redo" &&
		(edit.MetricStage == "" || edit.MetricStage == "development") {
		targets.EditID = edit.ID
	}
	return targets
}

func (t ApprovalReplayTargets) Allows(id string) bool {
	return id != "" && (id == t.EditID || id == t.ReviewID)
}
