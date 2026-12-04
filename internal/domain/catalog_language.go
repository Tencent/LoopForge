package domain

import (
	"slices"

	"agentflow/internal/locale"
)

// LocalizedTemplate returns localized catalog copy without changing the stored
// template or identifiers used by the graph and artifact lookup.
func (w WorkflowDefinition) LocalizedTemplate(lang locale.Language) WorkflowDefinition {
	if !w.Generic || lang != locale.English {
		return w
	}
	w.Name = lang.Message(w.Name)
	w.Description = lang.Message(w.Description)
	w.Nodes = slices.Clone(w.Nodes)
	for i := range w.Nodes {
		node := &w.Nodes[i]
		node.Name = lang.Message(node.Name)
		node.TaskPrompt = lang.Message(node.TaskPrompt)
		node.NodePrompt = lang.Message(node.NodePrompt)
	}
	return w
}

// LocalizedTemplateRole is called only for roles from the built-in catalog.
func (a AgentDefinition) LocalizedTemplateRole(lang locale.Language) AgentDefinition {
	a.Name = lang.Message(a.Name)
	a.Description = lang.Message(a.Description)
	a.Prompt = lang.Message(a.Prompt)
	return a
}
