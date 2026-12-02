package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

// An active marker also fences a workspace after Runner termination or
// unverified cgroup cleanup. It is outside the checkout and never exposed
// through an ACP file or terminal broker. Only an administrator who has
// verified all associated scopes empty may clear an abandoned marker.
func (d *Daemon) grokWorkspaceAdmission(owner string) *sync.RWMutex {
	gate, _ := d.grokWorkspaceAdmissions.LoadOrStore(owner, &sync.RWMutex{})
	return gate.(*sync.RWMutex)
}

// Outer admission spans complete workspace RPCs and task lifetimes, even
// paths that intentionally do not use the inner execution gate. It also
// makes the durable quarantine check atomic with admission.
func (d *Daemon) admitGrokWorkspaceAccess(owner string) (func(), bool) {
	admission := d.grokWorkspaceAdmission(owner)
	if !admission.TryRLock() {
		return nil, false
	}
	if d.grokWorkspaceQuarantined(owner) {
		admission.RUnlock()
		return nil, false
	}
	return admission.RUnlock, true
}

func (d *Daemon) grokWorkspaceMarker(owner string) (string, error) {
	if owner == "" || owner == "." || owner == ".." || safeWorkspaceComponent(owner) != owner {
		return "", errors.New("invalid ACP workspace owner")
	}
	return filepath.Join(d.cfg.DefaultWorkspaceRoot, ".grok-acp-leases", owner), nil
}
func (d *Daemon) grokWorkspaceQuarantined(owner string) bool {
	marker, err := d.grokWorkspaceMarker(owner)
	if err != nil {
		return false // ACP cannot create a marker for an invalid owner.
	}
	_, err = os.Lstat(marker)
	return !errors.Is(err, os.ErrNotExist)
}

func (d *Daemon) runGrokWorkspaceWithLease(ctx context.Context, request domain.RunnerWorkspaceRequest, run func(context.Context) error) (runErr error) {
	owner := requestGateKey(request)
	admission := d.grokWorkspaceAdmission(owner)
	if err := lockConversationWorkspace(ctx, admission); err != nil {
		return err
	}
	defer admission.Unlock()
	gate := d.requestGate(request)
	if err := lockConversationWorkspace(ctx, gate); err != nil {
		return err
	}
	defer gate.Unlock()
	if d.workspaceTerminals.HasRunScope(request.RunID) || d.workspaceTerminals.HasRunScope(owner) {
		return newWorkspaceBusyError("close workspace terminals before ACP")
	}
	marker, err := d.grokWorkspaceMarker(owner)
	if err != nil {
		return err
	}
	parent := filepath.Dir(marker)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("ACP lease state is not private")
	}
	dir, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("ACP workspace already in use or quarantined")
	}
	err = f.Sync()
	err = errors.Join(err, f.Close(), dir.Sync())
	if err != nil {
		return runtime.ErrACPTerminalCleanup
	}
	defer func() {
		if errors.Is(runErr, runtime.ErrACPTerminalCleanup) {
			return
		}
		if err := os.Remove(marker); err != nil {
			runErr = errors.Join(runErr, runtime.ErrACPTerminalCleanup)
			return
		}
		if err := dir.Sync(); err != nil {
			runErr = errors.Join(runErr, runtime.ErrACPTerminalCleanup)
		}
	}()
	return run(ctx)
}

// The initial dispatch candidate is limited to an explicitly configured
// owner Runner, a stopped standalone LOOP's shared native checkout, and
// non-reused sandbox environments. API capability advertisement is separate.
func (d *Daemon) startGrokWorkspace(ctx context.Context, root, workspace string, request domain.RunnerWorkspaceRequest, req runtime.ConversationProcessRequest) domain.RunnerWorkspaceResponse {
	bad := func(message string) domain.RunnerWorkspaceResponse {
		return domain.RunnerWorkspaceResponse{Status: 400, Code: domain.WorkspaceErrorConversationProcess, Error: message}
	}
	if req.Operation != "start" || req.Command != nil || req.GrokText != nil || req.Transient || req.Gateway != "" || req.Token != "" || len(req.Files) != 0 || req.Data != "" || req.EOF || request.RunID == "" || request.WorkspaceLayout != domain.RunnerWorkspaceLayoutShared || request.RunKind != "" || request.ConcurrentEdit || requestGateKey(request) != request.RunID || (!domain.TerminalRunStatus(request.RunStatus) && request.RunStatus != "waiting") {
		return bad("invalid typed ACP LOOP workspace request")
	}
	if !runtime.GrokACPWorkspaceSandboxSupported(request.Sandbox) {
		return bad("ACP requires the supported native sandbox profile")
	}
	if d.cfg.ManagedCLIRoot != "" || runtime.BrowserEnabled() || !d.cfg.DisableRunSandboxReuse || !filepath.IsAbs(d.cfg.GrokACPBinary) || !filepath.IsAbs(d.cfg.GrokACPProfile) {
		return domain.RunnerWorkspaceResponse{Status: 409, Code: domain.WorkspaceErrorConversationProcess, Error: "Grok ACP requires explicit local configuration, disabled sandbox reuse and disabled Agent browser"}
	}
	if d.grokWorkspaceQuarantined(request.RunID) {
		return workspaceBusyResponse("ACP workspace is already active or quarantined")
	}
	result, err := d.conversationProcesses.StartGrokWorkspace(ctx, root, workspace, req.ID, *req.GrokWorkspace, func(runCtx context.Context, turn runtime.GrokWorkspaceTurn, sink runtime.EventSink) error {
		return d.runGrokWorkspaceWithLease(runCtx, request, func(leaseCtx context.Context) error {
			if runtime.BrowserRunning(leaseCtx, request.RunID) {
				return errors.New("ACP cannot share a workspace with a running browser")
			}
			return runtime.RunGrokWorkspaceTurn(leaseCtx, d.cfg.GrokACPBinary, d.cfg.GrokACPProfile, workspace, turn, sink)
		})
	})
	if err != nil {
		return bad(fmt.Sprintf("ACP start failed: %v", err))
	}
	return runnerWorkspacePayload(result)
}
