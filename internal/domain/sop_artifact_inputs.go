package domain

import (
	"fmt"
	"regexp"
)

var sopInputSegment = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`)

// ValidateSOPArtifactInputs requires a declared, mandatory run-scoped artifact
// from a strict ancestor. The bounded text handoff never grants new access.
func ValidateSOPArtifactInputs(w WorkflowDefinition) error {
	nodes := map[string]WorkflowNode{}
	incoming := map[string][]string{}
	for _, n := range w.Nodes {
		nodes[n.ID] = n
	}
	for _, e := range w.Edges {
		incoming[e.Target] = append(incoming[e.Target], e.Source)
	}
	for _, n := range w.Nodes {
		if len(n.SOPArtifactInputs) == 0 {
			continue
		}
		if n.Type != "sop" || len(n.SOPArtifactInputs) > 64 {
			return fmt.Errorf("node %s: invalid SOP artifact inputs", n.ID)
		}
		prior := map[string]bool{n.ID: true}
		queue := []string{n.ID}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, p := range incoming[id] {
				if !prior[p] {
					prior[p] = true
					queue = append(queue, p)
				}
			}
		}
		delete(prior, n.ID)
		seen := map[SOPArtifactInput]bool{}
		for _, in := range n.SOPArtifactInputs {
			if !sopInputSegment.MatchString(in.SourceNodeID) || !sopInputSegment.MatchString(in.Name) || in.Name == "repository-patch" || !prior[in.SourceNodeID] || seen[in] {
				return fmt.Errorf("node %s: invalid SOP input %s/%s", n.ID, in.SourceNodeID, in.Name)
			}
			seen[in] = true
			source, ok := nodes[in.SourceNodeID]
			if !ok || source.ExecutionScope == ExecutionScopeRepositories {
				return fmt.Errorf("node %s: SOP input must be run scoped", n.ID)
			}
			found := false
			for _, out := range source.ArtifactOutputs {
				if out.Name == in.Name && out.Required && (out.MediaType == "text/markdown" || out.MediaType == "text/plain" || out.MediaType == "application/json") {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("node %s: required text artifact %s/%s not declared", n.ID, in.SourceNodeID, in.Name)
			}
		}
	}
	return nil
}
