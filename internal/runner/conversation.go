package runner

import (
	"agentflow/internal/domain"
	"agentflow/internal/managedcli"
	"agentflow/internal/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var conversationKeyPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (d *Daemon) conversationProcess(ctx context.Context, request domain.RunnerWorkspaceRequest) domain.RunnerWorkspaceResponse {
	var req runtime.ConversationProcessRequest
	if err := json.Unmarshal(request.Conversation, &req); err != nil || !conversationKeyPattern.MatchString(req.SessionKey) {
		return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationProcess, Error: "invalid conversation process request"}
	}
	root := filepath.Join(d.cfg.DefaultWorkspaceRoot, ".conversations", req.SessionKey)
	if req.Transient {
		if request.RunID != "" {
			return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationProcess, Error: "transient processes cannot use a run workspace"}
		}
		root = filepath.Join(d.cfg.DefaultWorkspaceRoot, ".conversations", ".transient", req.SessionKey)
	}
	workspace := ""
	if request.RunID != "" {
		var err error
		workspace, err = d.runnerWorkspaceRoot(request)
		if err != nil {
			response := runnerWorkspaceError(err)
			response.Code = domain.WorkspaceErrorConversationSetup
			return response
		}
		if request.Sandbox == nil || !domain.ConversationSandboxDriver(request.Sandbox.Profile.Driver) {
			return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationSetup, Error: "对话工作区只支持 Docker 或 native 沙箱"}
		}
	}
	if req.GrokWorkspace != nil {
		return d.startGrokWorkspace(ctx, root, workspace, request, req)
	}
	if request.RunID != "" && req.Operation != "poll" && req.Operation != "stop" {
		release, ok := d.admitGrokWorkspaceAccess(requestGateKey(request))
		if !ok {
			return workspaceBusyResponse("ACP workspace is active or quarantined")
		}
		defer release()
	}
	if req.GrokText != nil {
		if req.Operation != "start" || req.Command != nil || request.RunID != "" || req.Transient ||
			req.Gateway != "" || req.Token != "" || len(req.Files) != 0 || req.Data != "" || req.EOF {
			return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationProcess, Error: "invalid typed Grok text request"}
		}
		binary := ""
		for _, rt := range d.currentRuntimes() {
			if rt.Provider == "grok" && slices.Contains(rt.Capabilities, domain.RuntimeCapabilityGrokText) && filepath.IsAbs(rt.BinaryPath) {
				binary = rt.BinaryPath
				break
			}
		}
		if binary == "" {
			return domain.RunnerWorkspaceResponse{Status: 409, Code: domain.WorkspaceErrorConversationProcess, Error: "Grok text transport is unavailable or requires a Runner update"}
		}
		result, err := d.conversationProcesses.StartGrokText(ctx, root, req.ID, binary, *req.GrokText)
		if err != nil {
			response := runnerWorkspaceError(err)
			response.Code = domain.WorkspaceErrorConversationProcess
			return response
		}
		return runnerWorkspacePayload(result)
	}
	d.conversationMu.Lock()
	forward := d.conversationForward
	d.conversationMu.Unlock()
	// The typed text start was handled above. Generic asset mutation and
	// input require a live tool relay; allow polling/stopping an existing
	// process so a lost relay cannot strand a text-only turn or its cleanup.
	if forward == nil && req.Operation != "poll" && req.Operation != "stop" {
		return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationProcess, Error: "conversation control channel unavailable"}
	}
	var factory runtime.ConversationSandboxFactory
	if request.RunID == "" {
		factory = func(envCtx context.Context, _ string) (runtime.Sandbox, func(), error) {
			var lease *managedcli.ClaimLease
			var err error
			var inventory managedcli.Inventory
			if d.cfg.ManagedCLIRoot != "" {
				lease, err = managedcli.BeginClaim(envCtx, d.cfg.ManagedCLIRoot)
				if err == nil {
					inventory, err = managedcli.ReadInventory(d.cfg.ManagedCLIRoot)
				}
				if err != nil {
					_ = lease.Close()
					return nil, nil, err
				}
			}
			release := func() { _ = lease.Close() }
			provider := req.Command.Provider
			binary := strings.TrimSpace(d.cfg.ExtraBinaries[provider])
			if binary == "" {
				binary, _ = inventory.BinaryFor(provider)
			}
			if binary == "" {
				binary, _ = providerBinaryPath(d.currentRuntimes(), provider)
			}
			if binary == "" {
				binary, _ = lookupCLI(defaultProviderBinary(provider))
			}
			if binary == "" {
				release()
				return nil, nil, fmt.Errorf("执行机器未安装 CLI %s", provider)
			}
			req.Command.Argv[0] = binary
			return nil, release, nil
		}
	} else {
		factory = func(envCtx context.Context, nativeRoot string) (runtime.Sandbox, func(), error) {
			gate := d.requestGate(request)
			if err := lockConversationWorkspace(envCtx, gate); err != nil {
				return nil, nil, err
			}
			task, err := d.workspaceSandboxTask(workspace, request)
			if err != nil {
				gate.Unlock()
				return nil, nil, err
			}
			sb, release, err := d.acquireTaskSandbox(envCtx, task)
			if err != nil {
				gate.Unlock()
				return nil, nil, err
			}
			if err = runtime.ConfigureConversationSandbox(envCtx, sb, nativeRoot); err == nil {
				var execution runtime.Sandbox
				execution, err = d.workspaceExecutionSandbox(envCtx, sb, request)
				if err == nil {
					_, err = runtime.EnsureWorkspacePreparation(envCtx, execution, *request.Workflow, request.Repositories, nil)
				}
			}
			if err != nil {
				release()
				gate.Unlock()
				return nil, nil, err
			}
			// A running conversation excludes recreation/checkpoints (writers),
			// while its own delivery task may share the sandbox as a reader.
			gate.Unlock()
			gate.RLock()
			finish := onceRelease(release, gate.RUnlock)
			return sb, finish, nil
		}
	}
	ctx = runtime.WithPrivilegedSandboxSetting(ctx, d.client.privilegedSandboxSetting)
	result, err := d.conversationProcesses.Handle(ctx, root, workspace, request.Sandbox, req, forward, factory)
	if err != nil {
		response := runnerWorkspaceError(err)
		var stateErr *runtime.ConversationStateError
		var workspaceErr *runtime.ConversationWorkspaceSetupError
		switch {
		case errors.As(err, &stateErr):
			response.Code = domain.WorkspaceErrorConversationState
		case errors.As(err, &workspaceErr):
			response.Code = domain.WorkspaceErrorConversationSetup
		default:
			response.Code = domain.WorkspaceErrorConversationProcess
		}
		return response
	}
	return runnerWorkspacePayload(result)
}

// A cancelled background export may have been queued when the API preempted
// it. Wait for that gate here, before any CLI is created; never replay start.
func lockConversationWorkspace(ctx context.Context, gate *sync.RWMutex) error {
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if gate.TryLock() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return newWorkspaceBusyError("workspace is in use")
		case <-ticker.C:
		}
	}
}
