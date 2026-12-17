package domain

import (
	"slices"

	"agentflow/internal/locale"
)

// LocalizedTemplate returns localized catalog copy without changing the stored
// template or identifiers used by the graph and artifact lookup.
func (w WorkflowDefinition) LocalizedTemplate(lang locale.Language) WorkflowDefinition {
	if lang != locale.English || (!w.Generic && w.ID != BaselineAlignWorkflowID) {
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
		if w.ID == BaselineAlignWorkflowID {
			node.Script = lang.Message(node.Script)
		}
	}
	return w
}

// LocalizedTemplateRole is called only for roles from the built-in catalog.
func (a AgentDefinition) LocalizedTemplateRole(lang locale.Language) AgentDefinition {
	if lang != locale.English {
		return a
	}
	a.Name = lang.Message(a.Name)
	a.Description = lang.Message(a.Description)
	a.Prompt = lang.Message(a.Prompt)
	a.Verification = slices.Clone(a.Verification)
	for i := range a.Verification {
		gate := &a.Verification[i]
		gate.Name = lang.Message(gate.Name)
		gate.Commands = slices.Clone(gate.Commands)
		for j, command := range gate.Commands {
			gate.Commands[j] = lang.Message(command)
		}
	}
	return a
}
