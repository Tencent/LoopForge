package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
	"agentflow/internal/workspaceview"
)

var runnerBrowserReads = map[string]bool{"": true, "status": true, "frame": true}

// ensureRunnerBrowser launches the browser in the run's shared sandbox, the
// one its agents execute in, and returns why it could not.
func (d *Daemon) ensureRunnerBrowser(ctx context.Context, request domain.RunnerWorkspaceRequest) string {
	if !runtime.BrowserEnabled() {
		return "平台已关闭 Agent 浏览器"
	}
	root, err := d.runnerWorkspaceRoot(request)
	if err != nil {
		return "无法定位任务工作区：" + err.Error()
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "任务工作区不在这台执行机上或已被回收；阶段 Agent 下次执行时会自动准备浏览器"
	}
	task, err := d.workspaceSandboxTask(root, request)
	if err != nil {
		return "执行机无法打开该任务的沙箱：" + err.Error()
	}
	sandbox, release, err := d.acquireTaskSandbox(ctx, task)
	if err != nil {
		return "执行机无法打开该任务的沙箱：" + err.Error()
	}
	defer release()
	if runtime.EnsureSandboxBrowser(ctx, sandbox, root, request.RunID, nil) == nil {
		return "Agent 浏览器启动失败：当前运行环境不支持，或 Chromium 不可用"
	}
	return ""
}

// handleRunnerWorkspaceBrowser serves the side-panel browser. It needs no
// workspace root or gate, so readRunnerWorkspace dispatches it first.
func (d *Daemon) handleRunnerWorkspaceBrowser(ctx context.Context, request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
	if request.Browser == nil {
		return domain.RunnerWorkspaceResponse{Status: 400, Error: "invalid browser request"}
	}
	if request.Browser.Ensure && !runtime.BrowserRunning(ctx, request.RunID) {
		if reason := d.ensureRunnerBrowser(ctx, request); reason != "" {
			return runnerWorkspacePayload(domain.BrowserState{Reason: reason})
		}
	}
	if !runnerBrowserReads[request.Browser.Operation] {
		d.touchRunSandboxes(request.RunID)
	}
	state, err := runtime.HandleBrowser(ctx, request.RunID, *request.Browser)
	if err != nil {
		return domain.RunnerWorkspaceResponse{Status: 409, Error: err.Error()}
	}
	return runnerWorkspacePayload(state)
}

func (d *Daemon) readRunnerWorkspace(ctx context.Context, request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
	d.updateMu.RLock()
	defer d.updateMu.RUnlock()
	if d.updateReady.Load() {
		return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Error: "Runner 即将重启，请稍后重试"}
	}
	if request.Operation == domain.RunnerWorkspaceOperationResources {
		return d.handleResources(ctx, request.Resources)
	}
	if request.Operation == domain.RunnerWorkspaceOperationRootSettings {
		return d.workspaceRootSettings(ctx, request.WorkspaceRootSettings)
	}
	// Keep release exclusive with browser, conversation and terminal RPCs
	// without blocking other workspaces on the same machine.
	if key := requestGateKey(request); key != "" {
		control := d.workspaceGate("resource:" + key)
		control.RLock()
		defer control.RUnlock()
	}
	ctx = d.withDockerRunnerHelperWait(ctx)
	ctx = gitwork.WithSSHKnownHosts(ctx, request.GitSSHKnownHosts)
	if request.Operation == domain.RunnerWorkspaceOperationConversationCLI {
		return d.conversationProcess(ctx, request)
	}
	if request.Operation == domain.RunnerWorkspaceOperationLoginModels {
		return d.runnerLoginModels(ctx, request.ModelProvider)
	}
	if request.Operation == domain.RunnerWorkspaceOperationSSHHostKeyProbe {
		dialer := &net.Dialer{}
		key, err := gitwork.ProbeSSHHostPublicKey(ctx, request.SSHHostKeyAddress, dialer.DialContext)
		if err != nil {
			return domain.RunnerWorkspaceResponse{Status: http.StatusBadGateway, Error: err.Error()}
		}
		return runnerWorkspacePayload(key)
	}
	if request.Operation == domain.RunnerWorkspaceOperationBrowser {
		return d.handleRunnerWorkspaceBrowser(ctx, request)
	}
	root, err := d.runnerWorkspaceRoot(request)
	if err != nil {
		return runnerWorkspaceError(err)
	}
	if request.Operation == domain.RunnerWorkspaceOperationCheckpointStatus {
		gate := d.requestGate(request)
		if !gate.TryLock() {
			return workspaceBusyResponse("workspace is still in use")
		}
		defer gate.Unlock()
		return runtime.WorkspaceCheckpointStatus(root)
	}
	if domain.IsWorkspaceCheckpointTransferOperation(request.Operation) {
		if request.Operation == domain.RunnerWorkspaceOperationCheckpointExport || request.Operation == domain.RunnerWorkspaceOperationCheckpointCommit {
			if d.workspaceTerminals.HasRunScope(request.RunID) {
				return workspaceTerminalActiveResponse("workspace terminal is still active")
			}
			gate := d.requestGate(request)
			if !gate.TryLock() {
				return workspaceBusyResponse("workspace is still in use")
			}
			defer gate.Unlock()
			if request.Operation == domain.RunnerWorkspaceOperationCheckpointCommit {
				if hasContent, err := runtime.WorkspaceDirHasContent(root); err == nil && !hasContent {
					d.closeRunSandboxes(ctx, request.RunID)
				}
			}
		}
		return d.checkpointTransfers.Handle(ctx, root, request)
	}
	if (request.Operation == domain.RunnerWorkspaceOperationRestore || request.Operation == domain.RunnerWorkspaceOperationCheckpoint) && d.workspaceTerminals.HasRunScope(request.RunID) {
		return workspaceTerminalActiveResponse("workspace terminal is still active")
	}
	if request.Operation == domain.RunnerWorkspaceOperationRestore {
		gate := d.requestGate(request)
		if !gate.TryLock() {
			return workspaceBusyResponse("workspace is still in use")
		}
		defer gate.Unlock()
		if hasContent, err := runtime.WorkspaceDirHasContent(root); err == nil && !hasContent {
			d.closeRunSandboxes(ctx, request.RunID)
		}
		if err := runtime.RestoreWorkspaceCheckpoint(root, request.Checkpoint); err != nil {
			return runnerWorkspaceError(err)
		}
		return runnerWorkspacePayload(map[string]bool{"restored": true})
	}
	if request.Operation == domain.RunnerWorkspaceOperationPrepare {
		return d.prepareRunnerWorkspace(ctx, root, request)
	}
	if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
		if statErr == nil {
			statErr = fmt.Errorf("workspace is not a directory")
		}
		return runnerWorkspaceError(statErr)
	}

	if request.Operation == domain.RunnerWorkspaceOperationPreparationRecord {
		return d.recordRunnerWorkspacePreparation(ctx, root, request)
	}
	if request.Operation == domain.RunnerWorkspaceOperationPreparationStatus {
		return runnerWorkspacePayload(d.runnerWorkspacePreparationStatus(ctx, root, request))
	}
	if request.Operation == domain.RunnerWorkspaceOperationPreviewService {
		return d.workspacePreviewService(ctx, root, request)
	}
	if request.Operation == domain.RunnerWorkspaceOperationReclaim {
		return d.reclaimRunnerWorkspace(ctx, root, request)
	}

	if request.RunKind == domain.RunKindWorkspace && request.ReadsGit() && request.Sandbox != nil && len(request.Repositories) == 0 {
		if discovered := gitwork.UnboundWorkspaceRepositories(ctx, root); len(discovered) > 0 {
			task, err := d.workspaceSandboxTask(root, request)
			if err != nil {
				return runnerWorkspaceError(err)
			}
			sb, release, err := d.acquireTaskSandbox(ctx, task)
			if err != nil {
				return runnerWorkspaceError(err)
			}
			defer release()
			ctx = runtime.WithSandboxGit(ctx, sb, runtime.RunCredentials{})
			request.Repositories = discovered
		}
	}

	liveWorkspace := request.RunKind == domain.RunKindWorkspace && (request.RunStatus == "running" || request.RunStatus == "waiting")
	// A person editing from the IDE only shares the workspace with running
	// agent tasks (gate readers). Preparation, restore and checkpoints hold the
	// gate exclusively and must still exclude the edit.
	concurrentEdit := request.ConcurrentEdit && !liveWorkspace
	workspaceWrite := liveWorkspace || concurrentEdit
	switch request.Operation {
	case domain.RunnerWorkspaceOperationArtifacts:
		if concurrentEdit {
			gate := d.requestGate(request)
			if !gate.TryRLock() {
				return workspaceBusyResponse("workspace is still in use")
			}
			defer gate.RUnlock()
		}
		if !workspaceWrite {
			gate := d.requestGate(request)
			if !gate.TryLock() {
				return workspaceBusyResponse("workspace is still in use")
			}
			defer gate.Unlock()
			if request.RunStatus == "running" || request.RunStatus == "queued" {
				return domain.RunnerWorkspaceResponse{Status: 409, Error: "run must be stopped before restoring archived outputs"}
			}
		}
		restored, err := runtime.RestoreMissingWorkspaceArtifacts(root, request.ArtifactFiles)
		if err != nil {
			return runnerWorkspaceError(err)
		}
		return runnerWorkspacePayload(map[string]any{"restoredArtifacts": restored})
	case domain.RunnerWorkspaceOperationCheckpoint:
		gate := d.requestGate(request)
		if !gate.TryLock() {
			return workspaceBusyResponse("workspace is still in use")
		}
		defer gate.Unlock()
		archive, err := runtime.CreateWorkspaceCheckpointContext(ctx, root)
		if err != nil {
			return runnerWorkspaceError(err)
		}
		return runnerWorkspacePayload(map[string]any{"checkpoint": archive})
	case domain.RunnerWorkspaceOperationTerminal:
		if request.Terminal == nil || request.TerminalOwner <= 0 {
			return domain.RunnerWorkspaceResponse{Status: 400, Error: "invalid terminal request"}
		}
		scope := fmt.Sprintf("%s:%d", request.RunID, request.TerminalOwner)
		if request.Terminal.Operation == "close-all" {
			d.workspaceTerminals.CloseScope(scope)
			return runnerWorkspacePayload(map[string]bool{"ok": true})
		}
		if !workspaceWrite && request.RunStatus != "waiting" && request.RunStatus != "succeeded" && request.RunStatus != "failed" && request.RunStatus != "cancelled" {
			return domain.RunnerWorkspaceResponse{Status: 409, Error: "stop execution before editing"}
		}
		result, err := d.handleRunnerWorkspaceTerminal(ctx, root, scope, request, workspaceWrite)
		if err != nil {
			if isWorkspaceBusyError(err) {
				return workspaceBusyResponse(err.Error())
			}
			return domain.RunnerWorkspaceResponse{Status: 409, Error: err.Error()}
		}
		return runnerWorkspacePayload(result)

	case domain.RunnerWorkspaceOperationWrite:
		// The same human may save files while their terminal holds the fence.
		scope := fmt.Sprintf("%s:%d", request.RunID, request.TerminalOwner)
		ownTerminal := request.TerminalOwner > 0 && d.workspaceTerminals.HasScope(scope)
		if concurrentEdit && !ownTerminal {
			gate := d.requestGate(request)
			if !gate.TryRLock() {
				return workspaceBusyResponse("workspace is being prepared, restored or saved")
			}
			defer gate.RUnlock()
		}
		if !workspaceWrite && !ownTerminal {
			gate := d.requestGate(request)
			if !gate.TryLock() {
				return workspaceBusyResponse("execution is still stopping")
			}
			defer gate.Unlock()
		}
		if !workspaceWrite && request.RunStatus != "waiting" && request.RunStatus != "succeeded" && request.RunStatus != "failed" && request.RunStatus != "cancelled" {
			return domain.RunnerWorkspaceResponse{Status: 409, Error: "run must be paused before editing"}
		}
		for _, id := range d.activeTaskIDs() {
			if !workspaceWrite && strings.Contains(id, request.RunID) {
				return workspaceBusyResponse("execution is still stopping")
			}
		}
		sha, err := runtime.WriteWorkspaceFile(root, request.Path, request.Content, request.ExpectedSHA256)
		if err != nil {
			return domain.RunnerWorkspaceResponse{Status: 409, Error: err.Error()}
		}
		return runnerWorkspacePayload(map[string]any{"sha256": sha})
	case domain.RunnerWorkspaceOperationInfo:
		changes, warning := workspaceview.Changes(ctx, root, request.Repositories)
		payload := map[string]any{
			"available": true, "readOnly": true, "runStatus": request.RunStatus,
			"changes": changes, "repositories": workspaceview.Repositories(root, request.Repositories), "warning": warning,
		}
		response := runnerWorkspacePayload(payload)
		if request.IncludeHostPath && response.Error == "" {
			response.HostPath = root
		}
		return response
	case domain.RunnerWorkspaceOperationCheckouts:
		if request.Sandbox != nil {
			task, err := d.workspaceSandboxTask(root, request)
			if err != nil {
				return runnerWorkspaceError(err)
			}
			sandbox, release, err := d.acquireTaskSandbox(ctx, task)
			if err != nil {
				return runnerWorkspaceError(err)
			}
			defer release()
			checkouts, err := runtime.SandboxCheckouts(ctx, sandbox)
			if err != nil {
				return runnerWorkspaceError(err)
			}
			return runnerWorkspacePayload(map[string]any{"checkouts": checkouts})
		}
		return runnerWorkspacePayload(map[string]any{"checkouts": gitwork.Checkouts(ctx, root)})
	default:
		payload, err := workspaceview.Read(ctx, root, &request)
		if err != nil {
			return runnerWorkspaceError(err)
		}
		return runnerWorkspacePayload(payload)
	}
}

// reclaimRunnerWorkspace deletes a finished run's checkout and sandboxes on
// this machine after the platform saved its snapshot and reserved the cleanup
// lease, so a failed run neither keeps disk nor blocks its own retry as a
// foreign workspace bind.
func (d *Daemon) reclaimRunnerWorkspace(ctx context.Context, root string, request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
	// The request root is runs/<owner> (per-node) or its workspace/ (shared);
	// the parent runs/<owner> holds every checkout and sandbox of the run.
	ownerID := requestGateKey(request)
	ownerDir := root
	if request.WorkspaceLayout == domain.RunnerWorkspaceLayoutShared {
		ownerDir = filepath.Dir(root)
	}
	if filepath.Base(ownerDir) != ownerID || filepath.Base(filepath.Dir(ownerDir)) != "runs" {
		return runnerWorkspaceError(fmt.Errorf("unexpected run directory %s", ownerDir))
	}
	if strings.TrimSpace(request.CheckpointLease) == "" {
		return domain.RunnerWorkspaceResponse{Status: http.StatusConflict, Error: "workspace cleanup not reserved"}
	}
	if d.workspaceTerminals.HasRunScope(request.RunID) {
		return workspaceTerminalActiveResponse("workspace terminal is still active")
	}
	gate := d.requestGate(request)
	if !gate.TryLock() {
		return workspaceBusyResponse("workspace is still in use")
	}
	d.closeRunSandboxes(ctx, request.RunID)
	if _, statErr := os.Lstat(ownerDir); statErr == nil {
		if sandbox := request.Sandbox; sandbox != nil && strings.EqualFold(sandbox.Profile.Driver, "docker") {
			if err := cleanupDockerWorkspace(ctx, ownerDir); err != nil {
				gate.Unlock()
				return runnerWorkspaceError(err)
			}
		}
		if err := runtime.RemoveWorkspaceTree(ownerDir); err != nil {
			gate.Unlock()
			return runnerWorkspaceError(err)
		}
	} else if !os.IsNotExist(statErr) {
		gate.Unlock()
		return runnerWorkspaceError(statErr)
	}
	gate.Unlock()
	return runnerWorkspacePayload(map[string]bool{"reclaimed": true})
}

func (d *Daemon) runnerWorkspaceRoot(request domain.RunnerWorkspaceRequest) (string, error) {
	runID := strings.TrimSpace(request.RunID)
	if !validWorkspaceOwner(runID) {
		return "", fmt.Errorf("invalid run id")
	}
	ownerID := requestGateKey(request)
	if !validWorkspaceOwner(ownerID) {
		return "", fmt.Errorf("invalid workspace owner run id")
	}
	switch request.Operation {
	case domain.RunnerWorkspaceOperationPrepare, domain.RunnerWorkspaceOperationConversationCLI:
		if request.WorkspaceLayout == domain.RunnerWorkspaceLayoutShared && request.Sandbox != nil && request.Workflow != nil {
			if err := d.bindWorkspace(ownerID, true); err != nil {
				return "", err
			}
		}
	case domain.RunnerWorkspaceOperationRestore, domain.RunnerWorkspaceOperationCheckpointUpload, domain.RunnerWorkspaceOperationCheckpointCommit:
		if err := d.bindWorkspace(ownerID, false); err != nil {
			return "", err
		}
	}
	root, err := filepath.Abs(d.workspaceBase(ownerID))
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, "runs", ownerID)
	if request.WorkspaceLayout == domain.RunnerWorkspaceLayoutShared {
		target = filepath.Join(target, "workspace")
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("workspace escapes runner root")
	}
	return target, nil
}

func validWorkspaceOwner(owner string) bool {
	return owner != "" && owner != "." && owner != ".." && safeWorkspaceComponent(owner) == owner
}

func safeWorkspaceComponent(value string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(value) {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

func runnerWorkspacePayload(value any) domain.RunnerWorkspaceResponse {
	payload, err := json.Marshal(value)
	if err != nil {
		return domain.RunnerWorkspaceResponse{Error: err.Error(), Status: http.StatusInternalServerError}
	}
	return domain.RunnerWorkspaceResponse{Payload: payload, Status: http.StatusOK}
}

func runnerWorkspaceError(err error) domain.RunnerWorkspaceResponse {
	status := http.StatusBadRequest
	if errors.Is(err, os.ErrNotExist) {
		status = http.StatusNotFound
	}
	return domain.RunnerWorkspaceResponse{Error: err.Error(), Status: status}
}
