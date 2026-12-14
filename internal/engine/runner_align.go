package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

const alignTaskTimeout = 15 * time.Minute

// AlignBaseline merges the repository's default branch into its integration
// branch. Use the repository's project routing policy. A required remote
// pool is never bypassed, even for a local-only repository.
func (e *Engine) AlignBaselineForUser(repository domain.RepositoryContext, userID int64) error {
	return e.alignBaseline(repository, userID)
}

func (e *Engine) alignBaseline(repository domain.RepositoryContext, userID int64) error {
	if !ShouldAlignIntegrate(repository) {
		return nil
	}
	runner, ok, err := e.alignRunner(repository)
	if err != nil {
		return err
	}
	ssh := repository.Provider == domain.RepositoryProviderSSH
	if !ok {
		ctx := withRunGitCredentials(context.Background(), runtime.RunCredentials{GitHTTPCredentials: e.repo.GitHTTPCredentialSecrets(context.Background(), userID)})
		if ssh {
			ctx = gitwork.WithSSHKeys(e.withSSHKnownHosts(ctx), e.repo.GitSSHKeysForRemotes(userID, []string{repository.CloneURL}))
		}
		return alignIntegrateBaseline(ctx, repository, e.repo)
	}
	if err := e.requireRunnerRepositoryCapabilities(runner.ID, []domain.RepositoryContext{repository}); err != nil {
		return err
	}
	unlock, err := lockIntegration(e.repo, repository.RepositoryID)
	if err != nil {
		return err
	}
	defer unlock()
	integrate := domain.NormalizeIntegrateBranch(repository.IntegrateBranch)
	id := fmt.Sprintf("rt-%d-%s-align", time.Now().UnixNano(), safeRunnerPath(repository.RepositoryID))
	task := domain.RunnerTask{
		ID:          id,
		RunnerID:    runner.ID,
		Provider:    "terminal",
		Action:      domain.RunnerTaskActionAlignBaseline,
		Workspace:   "align/" + id,
		Status:      domain.RunnerTaskQueued,
		MaxAttempts: 1,
		Invocation: &domain.RunnerInvocation{GitHTTPUserID: userID, Repositories: []domain.RunnerRepository{{
			RepositoryID:    repository.RepositoryID,
			Name:            repository.Name,
			CloneURL:        repository.CloneURL,
			UseSSH:          ssh,
			IntegrateBranch: integrate,
			DefaultBranch:   strings.TrimSpace(repository.DefaultBranch),
		}}},
	}
	if ssh {
		task.Invocation.GitSSHUserID = userID
	}
	if err := e.repo.PutRunnerTask(task); err != nil {
		return err
	}
	e.notifyRunnerDispatch("terminal")
	ctx, cancel := context.WithTimeout(context.Background(), alignTaskTimeout)
	defer cancel()
	final, err := e.awaitRunnerTask(ctx, id, nil)
	if err != nil {
		return err
	}
	return runnerAlignOutcome(final, integrate, strings.TrimSpace(repository.DefaultBranch))
}

// runnerAlignOutcome turns a finished align_baseline runner task into the
// error alignBaseline reports: the runner's failure, a decode error, an
// AlignConflictError when the branches diverged, or nil on a clean merge.
func runnerAlignOutcome(final domain.RunnerTask, integrate, defaultBranch string) error {
	if final.Status != domain.RunnerTaskSuccess {
		msg := strings.TrimSpace(final.Error)
		if msg == "" {
			msg = "align_baseline " + final.Status + " on runner"
		}
		return errors.New(msg)
	}
	var result domain.RunnerAlignResult
	if err := json.Unmarshal([]byte(final.Result), &result); err != nil {
		return fmt.Errorf("decode align result: %w", err)
	}
	if len(result.Conflicts) > 0 {
		return &AlignConflictError{Integrate: integrate, Default: defaultBranch, Files: result.Conflicts, Blocks: result.Blocks}
	}
	return nil
}

func (e *Engine) alignRunner(repository domain.RepositoryContext) (domain.Runner, bool, error) {
	if e.cloudPoolLabel() == "" {
		return domain.Runner{}, false, nil
	}
	catalog, found := e.repo.Repository(repository.RepositoryID)
	// A wildcard pool can also serve a transient repository. A scoped pool
	// must derive project identity from the catalog, never from a clone URL.
	pool := e.ProjectPool(catalog.ProjectID)
	if !found && pool.Label == "" {
		return domain.Runner{}, false, errors.New("无法确认仓库的项目归属，请检查仓库配置")
	}
	if pool.Label == "" {
		return domain.Runner{}, false, nil
	}
	if strings.TrimSpace(repository.CloneURL) != "" {
		if r, ok := e.pickPoolRunner(pool.Label, func(r domain.Runner) bool { return r.SupportsAlignBaseline() }); ok {
			return r, true, nil
		}
	}
	if pool.Required {
		return domain.Runner{}, false, errors.New("此项目要求云端执行基线对齐，请确认仓库可远程访问且执行池中有可用的机器")
	}
	return domain.Runner{}, false, nil
}
