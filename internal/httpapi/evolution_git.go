package httpapi

import (
	"context"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

func (h *evolutionHandlers) preflightReplaySample(ctx context.Context, source domain.Run) error {
	if err := h.engine.ValidateEvolutionReplay(source); err != nil {
		return err
	}
	if len(source.RepositoryContexts()) == 0 {
		return nil
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, rc := range source.RepositoryContexts() {
		if err := gitwork.CheckReplayCommit(probe, runtime.RepositoryCacheRoot(), rc.RepositoryID, rc.CloneURL, rc.CheckoutCommit); err != nil {
			return err
		}
	}
	return nil
}

// Keep shell arguments and raw tool traces out of Git sample prompts. The
// generated candidate and replay receive only scrubbed text evidence.
func (h *evolutionHandlers) diagnosticEvidence(run domain.Run, finding domain.EvoFinding, actor domain.User) evolution.Evidence {
	if len(run.RepositoryContexts()) == 0 {
		tools, _ := h.repo.SOPDetectionTools(run.ID, 120)
		return evolution.BuildEvidenceWithTools(run, finding, tools)
	}
	owner, _ := h.repo.User(run.ExecutionContext.ResponsibleUserID)
	clean := func(v string) string {
		return evolution.SanitizeReplayInput(redactSecretValues(redactAgentToolResult(redactAgentToolResult(v, owner), actor)))
	}
	evidence := evolution.BuildEvidence(run, finding)
	evidence.Input = clean(evidence.Input)
	evidence.Error = clean(evidence.Error)
	evidence.Feedback = clean(evidence.Feedback)
	evidence.Output = clean(evidence.Output)
	return evidence
}
