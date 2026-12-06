package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"fmt"
	"strings"
	"unicode/utf8"
)

const sopParentInputPrefix = "sop-parent-"
const maxSOPParentInputBytes = 2 << 20

func inheritedSOPInput(a domain.Artifact) bool {
	return a.Attempt == 0 && strings.HasPrefix(a.NodeID, sopParentInputPrefix)
}

// Copy frozen, explicitly selected text bytes before the child is persisted.
// Never accept workspace files or outputs from a stale/failed source attempt.
func inheritParentSOPInputs(parent domain.Run, child *domain.Run) error {
	var node domain.WorkflowNode
	for _, n := range parent.WorkflowSnapshot.Nodes {
		if n.ID == child.ExecutionContext.ParentNodeID {
			node = n
			break
		}
	}
	if len(node.SOPArtifactInputs) == 0 {
		return nil
	}
	if err := domain.ValidateSOPArtifactInputs(parent.WorkflowSnapshot); err != nil {
		return err
	}
	if parent.ID != child.ExecutionContext.ParentRunID || (child.WorkflowSnapshot.ProjectID != "" && child.WorkflowSnapshot.ProjectID != parent.ExecutionContext.ProjectID) || parent.Nodes[node.ID] == nil || parent.Nodes[node.ID].Status != "running" || node.Type != "sop" || node.SOPWorkflowID != child.WorkflowID || parent.ExecutionContext.ProjectID == "" || parent.ExecutionContext.ProjectID != child.ExecutionContext.ProjectID || parent.ExecutionContext.ResponsibleUserID != child.ExecutionContext.ResponsibleUserID {
		return fmt.Errorf("SOP artifact handoff scope mismatch")
	}
	for _, n := range child.WorkflowSnapshot.Nodes {
		if strings.HasPrefix(n.ID, sopParentInputPrefix) {
			return fmt.Errorf("reserved SOP input node prefix: %s", n.ID)
		}
	}
	total := 0
	for _, in := range node.SOPArtifactInputs {
		source := parent.Nodes[in.SourceNodeID]
		if source == nil || source.Status != "succeeded" || source.Attempt < 1 {
			return fmt.Errorf("SOP artifact source not successful: %s", in.SourceNodeID)
		}
		var selected *domain.Artifact
		for _, a := range parent.Artifacts {
			if a.NodeID == in.SourceNodeID && a.Name == in.Name && a.Attempt == source.Attempt {
				if selected != nil || a.RepositoryDir != "" {
					return fmt.Errorf("ambiguous SOP artifact %s/%s", in.SourceNodeID, in.Name)
				}
				copy := a
				selected = &copy
			}
		}
		if selected == nil {
			return fmt.Errorf("missing SOP artifact %s/%s", in.SourceNodeID, in.Name)
		}
		a := *selected
		declared := false
		for _, n := range parent.WorkflowSnapshot.Nodes {
			if n.ID == in.SourceNodeID {
				for _, contract := range n.ArtifactOutputs {
					if contract.Name == a.Name && contract.Path == a.Path && contract.MediaType == a.MediaType && contract.Required {
						declared = true
					}
				}
			}
		}
		if !declared || a.RunID != parent.ID {
			return fmt.Errorf("SOP artifact contract mismatch %s/%s", in.SourceNodeID, in.Name)
		}
		if (a.MediaType != "text/plain" && a.MediaType != "text/markdown" && a.MediaType != "application/json") || !utf8.ValidString(a.Content) || len(a.Content) > maxArtifactBytes || int64(len(a.Content)) != a.Size || a.SHA256 != runtime.WorkspaceContentSHA(a.Content) {
			return fmt.Errorf("invalid SOP artifact bytes %s/%s", in.SourceNodeID, in.Name)
		}
		total += len(a.Content)
		if total > maxSOPParentInputBytes {
			return fmt.Errorf("SOP artifact handoff exceeds size limit")
		}
		child.Artifacts = append(child.Artifacts, newArtifact(child.ID, sopParentInputPrefix+in.SourceNodeID, 0, a.Name, a.Path, a.MediaType, []byte(a.Content)))
	}
	return nil
}

func selectedRunInputArtifacts(run domain.Run, direct, prior map[string]bool) []domain.Artifact {
	// Match upstream freshness semantics: stale or failed attempts must never
	// be handed to a child, even while retaining frozen parent SOP inputs.
	out := latestInputArtifacts(currentNodeArtifacts(run), direct, prior)
	if run.ExecutionContext.ParentRunID == "" {
		return out
	}
	for _, a := range run.Artifacts {
		if inheritedSOPInput(a) {
			out = append(out, a)
		}
	}
	return out
}
