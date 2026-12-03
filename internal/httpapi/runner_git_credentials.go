package httpapi

import (
	"context"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
)

func (h *runnersHandlers) runnerTaskGitHTTPCredentials(ctx context.Context, task domain.RunnerTask) map[string]domain.GitHTTPExecutionCredential {
	invocation := task.Invocation
	var run domain.Run
	if task.RunID != "" {
		run, _ = h.repo.RunHeader(task.RunID)
	}
	repositories := invocation.Repositories
	if len(repositories) == 0 && invocation.Repository != nil {
		repositories = []domain.RunnerRepository{*invocation.Repository}
	}
	if task.RunID == "" && task.Action == domain.RunnerTaskActionAlignBaseline && len(repositories) == 1 {
		definition, found := h.repo.Repository(repositories[0].RepositoryID)
		if found && definition.CloneURL == repositories[0].CloneURL {
			run.ExecutionContext.ProjectID = definition.ProjectID
		}
	}
	for _, repository := range repositories {
		run.Repositories = append(run.Repositories, domain.RepositoryContext{CloneURL: repository.CloneURL})
	}
	return engine.RunGitHTTPCredentials(ctx, h.repo, run, invocation.GitHTTPUserID)
}
