package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/gitwork"
	"agentflow/internal/repo"
)

// A client cannot opt an arbitrary run into cache access by setting Purpose.
type trustedReplayKey struct{}

// Capture the actual initial checkout, once, before the first model or script
// sees it. Never infer a historical baseline from a later HEAD or a dirty
// conversation workspace. A missing pin disables replay, not business work.
func (e *Engine) captureCheckoutPins(ctx context.Context, run domain.Run, workspace string) {
	if len(run.RepositoryContexts()) > 16 || run.UsesConversationWorkspace() || run.IsWorkspace() || run.ExecutionContext.IsEvolutionReplay() || run.ExecutionContext.ExecutionMode != domain.ExecutionModeCloud || run.ExecutionContext.ExecutionRunnerID != "" || gitwork.RepositoryCacheFrom(ctx) == "" {
		return
	}
	for _, n := range run.Nodes {
		if n == nil || n.Status == "succeeded" || n.Attempt > 1 {
			return
		}
	}
	pins := map[string]string{}
	for _, rc := range run.RepositoryContexts() {
		if rc.CheckoutCommit != "" || rc.CloneURL == "" || rc.RepositoryID == "" {
			continue
		}
		if sha, ok := gitRevParse(ctx, repositoryWorkspacePath(workspace, rc), "HEAD"); ok && gitwork.IsPinnedCommit(sha) {
			pins[rc.RepositoryID] = sha
		}
	}
	if len(pins) == 0 {
		return
	}
	e.updateRun(run.ID, func(r *domain.Run) {
		if r.Generation != run.Generation {
			return
		}
		for i := range r.Repositories {
			rc := &r.Repositories[i]
			if rc.CheckoutCommit == "" {
				rc.CheckoutCommit = pins[rc.RepositoryID]
			}
		}
		if r.Repository.CheckoutCommit == "" {
			r.Repository.CheckoutCommit = pins[r.Repository.RepositoryID]
		}
	})
}

func (e *Engine) gitReplaySource(source domain.Run) error {
	repositories := source.RepositoryContexts()
	if len(repositories) == 0 {
		return nil
	}
	projectID := source.ExecutionContext.ProjectID
	if projectID == "" || source.ExecutionContext.IsEvolutionReplay() || source.IsWorkspace() || source.UsesConversationWorkspace() || source.ExecutionContext.ExecutionMode != domain.ExecutionModeCloud || source.ExecutionContext.ExecutionRunnerID != "" || !domain.TerminalRunStatus(source.Status) {
		return errors.New("代码仓库回放只接受云端独立工作区已结束且有固定提交的样本")
	}
	if len(repositories) > 16 {
		return errors.New("单次回放最多支持 16 个固定提交的仓库")
	}
	for _, rc := range repositories {
		if !gitwork.IsPinnedCommit(rc.CheckoutCommit) {
			return fmt.Errorf("代码仓库 %s 未记录初始提交，请重新采集样本", rc.Name)
		}
		current, ok := e.repo.Repository(rc.RepositoryID)
		if !ok || current.ProjectID != projectID || current.CloneURL == "" || current.CloneURL != rc.CloneURL {
			return errors.New("代码仓库已移除、已换源或不属于本项目")
		}
	}
	return nil
}

func (e *Engine) gitReplayPolicy(wf domain.WorkflowDefinition, repos []domain.RepositoryContext, ec domain.TelemetryContext) error {
	if ec.ProjectID == "" || ec.ExecutionMode != domain.ExecutionModeCloud || ec.ExecutionRunnerID != "" || ec.ExecutionPool != "" || ec.WorkspaceRunID != "" || ec.ParentRunID != "" || !ec.ExecutionPinned || ec.EvolutionReplayID == "" {
		return errors.New("代码仓库回放需要独立的云端执行环境")
	}
	if len(wf.ProjectCredentialIDs) != 0 || wf.AutoSelectSandbox || wf.SandboxProfileID != repo.DefaultSandboxProfileID || !e.workflowSupportsIsolatedCommandGate(wf) {
		return errors.New("代码仓库回放只支持不含项目凭据的非特权平台 Docker 沙箱")
	}
	for _, rc := range repos {
		if !gitwork.IsPinnedCommit(rc.CheckoutCommit) || !rc.ReadOnly || !rc.ReferenceOnly || rc.RepositoryID == "" || rc.BaseBranch != "" || rc.WorkBranch != "" || rc.CloneURL != "" || rc.LocalPath != "" || rc.IntegrateBranch != "" || rc.PipelineProjectID != 0 {
			return errors.New("代码仓库回放只能挂载无远端、无分支的固定提交快照")
		}
	}
	return nil
}

// Use only the authoritative persisted checkout, not a caller-provided
// revision. Automatic assignment and conversation workspace reuse are off.
func (e *Engine) prepareGitReplay(source domain.Run, repositories []domain.RepositoryContext, wf *domain.WorkflowDefinition, ec *domain.TelemetryContext) error {
	persisted, err := e.repo.RunWithNodes(source.ID)
	if err != nil || persisted.ID == "" || persisted.WorkflowID != source.WorkflowID || persisted.ExecutionContext.ProjectID != ec.ProjectID || ec.ProjectID != source.ExecutionContext.ProjectID || !slices.Equal(persisted.RepositoryContexts(), source.RepositoryContexts()) || !slices.Equal(evolution.ReplayRepositories(persisted, ""), repositories) {
		return errors.New("固定提交必须来自同一项目已保存的原始运行")
	}
	if err := e.gitReplaySource(persisted); err != nil {
		return err
	}
	if e.cloudPoolRequired(ec.ProjectID) {
		return errors.New("代码仓库回放暂不支持强制远程执行池")
	}
	*ec = domain.TelemetryContext{ProjectID: ec.ProjectID, ResponsibleUserID: ec.ResponsibleUserID, Language: ec.Language, Purpose: domain.RunPurposeEvolutionReplay, EvolutionReplayID: ec.EvolutionReplayID, ExecutionPinned: true, ExecutionMode: domain.ExecutionModeCloud}
	wf.SandboxProfileID, wf.AutoSelectSandbox, wf.SandboxSnapshot = repo.DefaultSandboxProfileID, false, nil
	return e.gitReplayPolicy(*wf, repositories, *ec)
}

func (e *Engine) materializeGitReplay(ctx context.Context, run domain.Run, workspace string) error {
	for _, rc := range run.RepositoryContexts() {
		def, found := e.repo.Repository(rc.RepositoryID)
		if !found || def.ProjectID != run.ExecutionContext.ProjectID || strings.TrimSpace(def.CloneURL) == "" {
			return errors.New("回放仓库不再属于项目")
		}
		err := gitwork.ExportReplayTree(ctx, gitwork.RepositoryCacheFrom(ctx), rc.RepositoryID, def.CloneURL, rc.CheckoutCommit, workspace, rc.WorkspaceDir)
		if err != nil {
			return fmt.Errorf("回放仓库 %s：%w", rc.Name, err)
		}
	}
	return nil
}
