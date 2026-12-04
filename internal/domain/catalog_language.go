package domain

import (
	"slices"

	"agentflow/internal/locale"
)

// LocalizedTemplate leaves editable template fields byte-exact. Generic is an
// execution/listing category, not immutable proof that every field came from
// the platform's built-in catalog; admin edits and custom node instructions
// may exactly match a translation dictionary key.
func (w WorkflowDefinition) LocalizedTemplate(_ locale.Language) WorkflowDefinition {
	w.Nodes = slices.Clone(w.Nodes)
	return w
}

// LocalizedTemplateRole leaves editable role text and verification commands
// byte-exact, including inside generic workflows. Translation can be enabled
// per field only after an immutable built-in provenance check exists.
func (a AgentDefinition) LocalizedTemplateRole(_ locale.Language) AgentDefinition {
	a.Verification = slices.Clone(a.Verification)
	for i := range a.Verification {
		a.Verification[i].Commands = slices.Clone(a.Verification[i].Commands)
	}
	return a
}
