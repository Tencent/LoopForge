package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// Only runs with a frozen target can safely retain their only copy there.
// A legacy Runner ignores the optional offer and returns a normal transfer.
// Do not retry an ambiguous or failed local write as a MySQL upload.
func (e *Engine) offerRunnerCheckpoint(ctx context.Context, run domain.Run, token string, previous *repo.WorkspaceCheckpoint) (*domain.RunnerWorkspaceResponse, error) {
	owner := run.ExecutionContext.ExecutionRunnerID
	offer := &domain.WorkspaceCheckpointTransfer{LocalKey: domain.NewRunnerCheckpointKey(owner)}
	var saved repo.WorkspaceCheckpoint
	if previous != nil {
		saved = *previous
	} else {
		saved, _ = e.repo.WorkspaceCheckpoint(run.ID)
	}
	if saved.RunnerLocal() {
		if !domain.OwnsRunnerCheckpoint(owner, saved.ArchiveID) {
			return nil, fmt.Errorf("工作区快照属于其他执行机器，请先连接原 Runner")
		}
		offer.PreviousKey, offer.Size, offer.SHA256 = saved.ArchiveID, saved.ArchiveBytes, saved.SHA256
	}
	response, err := e.beginCheckpointExport(ctx, run, offer)
	if err != nil {
		return nil, err
	}
	if response.Status >= 400 || response.Error != "" {
		return &response, nil
	}
	var receipt domain.WorkspaceCheckpointTransfer
	if err = json.Unmarshal(response.Payload, &receipt); err != nil {
		return nil, err
	}
	if receipt.LocalKey == "" {
		return &response, nil
	}
	if receipt.ID != "" || len(receipt.Data) != 0 || receipt.Offset != 0 {
		return nil, fmt.Errorf("invalid Runner checkpoint receipt")
	}
	if receipt.LocalKey == offer.PreviousKey && receipt.Size == saved.ArchiveBytes && receipt.SHA256 == saved.SHA256 && saved.SavedAt != nil {
		if previous != nil {
			if saved.Error == "" && saved.SaveRetryAt == nil && saved.SaveFailures == 0 {
				return nil, nil
			}
			return nil, e.repo.ClearVerifiedWorkspaceCheckpointError(run.ID, token, saved.SHA256, time.Now().UTC())
		}
		return nil, e.repo.RefreshVerifiedWorkspaceCheckpoint(saved, time.Now().UTC())
	}
	if receipt.LocalKey != offer.LocalKey {
		return nil, fmt.Errorf("unexpected Runner checkpoint generation")
	}
	return nil, e.repo.PublishRunnerCheckpoint(run.ID, owner, token, receipt, time.Now().UTC())
}

func (e *Engine) readRunnerCheckpoint(ctx context.Context, run domain.Run, meta repo.WorkspaceCheckpoint, restore bool) error {
	op := domain.RunnerWorkspaceOperationCheckpointRead
	if restore {
		op = domain.RunnerWorkspaceOperationCheckpointCommit
	}
	_, err := e.accessRunnerCheckpoint(ctx, run, meta, op, false)
	return err
}

func (e *Engine) accessRunnerCheckpoint(ctx context.Context, run domain.Run, meta repo.WorkspaceCheckpoint, op string, fingerprintOnly bool) (string, error) {
	owner := run.ExecutionContext.ExecutionRunnerID
	if run.ExecutionContext.ExecutionMode != domain.ExecutionModeRunner || !domain.OwnsRunnerCheckpoint(owner, meta.ArchiveID) {
		return "", fmt.Errorf("快照仅保存在原执行机器，请先连接原 Runner")
	}
	ref := domain.WorkspaceCheckpointTransfer{LocalKey: meta.ArchiveID, Size: meta.ArchiveBytes, SHA256: meta.SHA256}
	got, err := e.sendCheckpointTransfer(ctx, run, op, &ref, fingerprintOnly)
	if err != nil {
		return "", fmt.Errorf("无法读取执行机器本地快照，请确认原 Runner 在线、版本兼容且快照文件存在: %w", err)
	}
	if got.LocalKey != ref.LocalKey || got.SHA256 != ref.SHA256 || got.Size != ref.Size || got.ID != "" || len(got.Data) != 0 {
		return "", fmt.Errorf("invalid Runner checkpoint acknowledgement")
	}
	if fingerprintOnly && !validWorkspaceFingerprint(got.ContentFingerprint) {
		return "", fmt.Errorf("原 Runner 未返回有效快照内容摘要，请升级原 Runner 后重试")
	}
	return got.ContentFingerprint, nil
}
