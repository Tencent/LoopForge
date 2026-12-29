package runner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func localCheckpointLimit() (int64, error) {
	raw := os.Getenv("LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB")
	if raw == "" {
		return 20 << 30, nil
	}
	mib, err := strconv.ParseUint(raw, 10, 43)
	if err != nil {
		return 0, fmt.Errorf("invalid LOOPFORGE_RUNNER_CHECKPOINT_MAX_MIB")
	}
	return int64(mib) << 20, nil
}

// Executed under the existing export/commit terminal and workspace fences.
// Only an explicit offer can change the storage mode of an export.
func (d *Daemon) localCheckpoint(ctx context.Context, root string, request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if requestGateKey(request) != request.RunID {
		return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Code: "local_checkpoint_failed", Error: "checkpoint owner mismatch"}
	}
	offer := *request.CheckpointTransfer
	offer.ContentFingerprint = ""
	runnerID := d.runnerID()
	var err error
	switch request.Operation {
	case domain.RunnerWorkspaceOperationCheckpointExport:
		var limit int64
		limit, err = localCheckpointLimit()
		if err == nil && limit == 0 {
			request.CheckpointTransfer = nil
			return d.checkpointTransfers.Handle(ctx, root, request)
		}
		if err == nil {
			offer, err = runtime.SaveRunnerCheckpoint(ctx, d.cfg.DefaultWorkspaceRoot, root, runnerID, request.RunID, offer, limit)
			if errors.Is(err, os.ErrNotExist) {
				if _, statErr := os.Lstat(root); os.IsNotExist(statErr) {
					return domain.RunnerWorkspaceResponse{Status: http.StatusNotFound, Code: domain.WorkspaceErrorMissing, Error: "workspace missing"}
				}
			}
		}
	case domain.RunnerWorkspaceOperationCheckpointRead, domain.RunnerWorkspaceOperationCheckpointCommit:
		if request.Operation == domain.RunnerWorkspaceOperationCheckpointRead {
			if request.CheckpointFingerprintOnly {
				offer.ContentFingerprint, err = runtime.RunnerCheckpointFingerprint(ctx, d.cfg.DefaultWorkspaceRoot, runnerID, request.RunID, offer)
				break
			}
			root = ""
		}
		err = runtime.ReadRunnerCheckpoint(ctx, d.cfg.DefaultWorkspaceRoot, root, runnerID, request.RunID, offer)
	default:
		err = fmt.Errorf("invalid local checkpoint operation")
	}
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Code: "local_checkpoint_failed", Error: err.Error()}
	}
	return runnerWorkspacePayload(offer)
}
