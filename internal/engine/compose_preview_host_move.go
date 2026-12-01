package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// claimPreviewEnvironmentDeploy is the deploy claim every compose preview
// path (SOP node, conversation publish) goes through. When the environment
// still lives on a previous preview host, it is torn down there first and
// only then claimed for env.RunnerID, so changing the preview host never
// orphans containers on the old one. If the old host cannot tear it down,
// the claim fails and runner_id keeps pointing at the old host.
func (e *Engine) claimPreviewEnvironmentDeploy(ctx context.Context, env domain.PreviewEnvironment, nonce string) (domain.PreviewEnvironment, bool, error) {
	stored, claimed, err := e.repo.ClaimPreviewEnvironmentDeploy(env, nonce, time.Now().Add(-composePreviewDeployStale))
	if !errors.Is(err, repo.ErrPreviewEnvOnOtherRunner) {
		return stored, claimed, err
	}
	if err := e.teardownOnPreviousHost(ctx, stored); err != nil {
		current, _ := e.repo.PreviewEnvironment(env.ID)
		return current, false, err
	}
	return e.repo.ClaimPreviewEnvironmentDeploy(env, nonce, time.Now().Add(-composePreviewDeployStale))
}

// teardownOnPreviousHost synchronously tears env down on the runner recorded
// for it, refusing when that runner cannot take the task.
func (e *Engine) teardownOnPreviousHost(ctx context.Context, env domain.PreviewEnvironment) error {
	notCleaned := func(reason string) error {
		return fmt.Errorf("旧预览主机 %s 上的环境 %s 尚未清理：%s", env.RunnerID, env.ID, reason)
	}
	runner, ok := e.repo.Runner(env.RunnerID)
	switch {
	case !ok:
		return notCleaned("这台执行机器已不在平台注册，无法派发销毁")
	case runner.Status != domain.RunnerStatusOnline:
		return notCleaned("机器不在线，请启动它后重试")
	case runner.ComposePreviewUnsupportedReason() != "":
		return notCleaned(runner.ComposePreviewUnsupportedReason())
	}
	nonce, err := randomHex(16)
	if err != nil {
		return err
	}
	now := time.Now()
	claimed, won, err := e.repo.ClaimPreviewEnvironmentTeardown(env.ID, nonce, now.Add(-composePreviewTeardownStale), now.Add(-composePreviewDeployStale))
	if err != nil {
		return err
	}
	if !won {
		return notCleaned("它正在部署或销毁，稍后重试")
	}
	if err := e.teardownPreviewEnvironment(ctx, claimed, nonce); err != nil {
		return notCleaned(err.Error())
	}
	return nil
}
