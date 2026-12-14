package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/procwatch"
	"agentflow/internal/runtime"
)

// runSandboxIdleTTL closes a shared sandbox no task has used for this long:
// failed runs that are never deleted get no cleanup_run. A later task of the
// run recreates it over the same workspace.
const runSandboxIdleTTL = 30 * time.Minute

// runSandbox is a sandbox shared by every task of one run with the same
// sandbox definition, like the persistent per-run container of the cloud
// path. cleanup_run, the idle reaper or daemon shutdown closes it.
type runSandbox struct {
	runID         string
	mu            sync.Mutex
	sandbox       runtime.Sandbox
	active        int
	lastUsed      time.Time
	closing       chan struct{}
	cleanupFailed bool
}

func preparesBorrowedCheckout(inv *domain.RunnerInvocation) bool {
	return slices.ContainsFunc(invocationRepositories(inv), func(repo domain.RunnerRepository) bool {
		return repo.PreserveCheckout
	})
}

func (d *Daemon) acquireExecutionTaskSandbox(ctx context.Context, task domain.RunnerTask) (runtime.Sandbox, func(), error) {
	if task.Sandbox != nil {
		// Docker sandboxes are lazy. Detect a missing CLI before spending a
		// task slot cloning repositories for a command that cannot start.
		if runnerTaskSandboxDriver(task) == domain.SandboxDriverDocker {
			if _, err := exec.LookPath("docker"); err != nil {
				return nil, nil, fmt.Errorf("Docker sandbox requires the docker CLI on the runner PATH: %w", err)
			}
		}
		return d.acquireTaskSandbox(ctx, task)
	}
	if preparesBorrowedCheckout(task.Invocation) {
		return nil, nil, fmt.Errorf("shared checkout preparation requires the frozen LOOP sandbox")
	}
	return nil, func() {}, nil
}

func taskRepositoryContext(ctx context.Context, task domain.RunnerTask, sandbox runtime.Sandbox, inv *domain.RunnerInvocation) context.Context {
	if preparesBorrowedCheckout(inv) {
		credentials := invocationGitCredentials(inv)
		credentials.GitSSHKeys = inv.GitSSHKeys
		return runtime.WithSandboxGit(ctx, sandbox, credentials)
	}
	return runtime.WithRepositoryCacheFor(ctx, runnerTaskSandboxDriver(task))
}

// acquireTaskSandbox returns the sandbox a task executes in and the function
// to call when the task is done. Tasks of a shared run checkout reuse one
// sandbox per definition; other tasks get a throwaway one.
func (d *Daemon) acquireTaskSandbox(ctx context.Context, task domain.RunnerTask) (runtime.Sandbox, func(), error) {
	if task.Sandbox == nil {
		return nil, nil, fmt.Errorf("frozen run sandbox definition is required")
	}
	ctx = runtime.WithPrivilegedSandboxSetting(ctx, d.client.privilegedSandboxSetting)
	requirements, resources := taskSandboxSpec(task)
	workspace := d.taskWorkspace(task)
	key, id, shared := runSandboxKey(task, workspace, requirements, resources)
	if !shared || d.cfg.DisableRunSandboxReuse {
		sandbox, err := runtime.OpenRemoteSandbox(ctx, task.ID, workspace, task.Sandbox.Profile, requirements, resources)
		if err != nil {
			return nil, nil, err
		}
		return sandbox, func() { _ = sandbox.Close(context.Background()) }, nil
	}
	d.runSandboxMu.Lock()
	if d.runSandboxes == nil {
		d.runSandboxes = map[string]*runSandbox{}
	}
	entry := d.runSandboxes[key]
	// Docker teardown targets a stable name. Don't let a replacement start
	// until the previous generation has finished removing that name.
	for entry != nil && entry.closing != nil {
		done := entry.closing
		d.runSandboxMu.Unlock()
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-done:
		}
		d.runSandboxMu.Lock()
		entry = d.runSandboxes[key]
	}
	if entry == nil {
		entry = &runSandbox{runID: task.RunID}
		d.runSandboxes[key] = entry
	}
	entry.active++
	d.runSandboxMu.Unlock()
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			d.runSandboxMu.Lock()
			entry.active--
			entry.lastUsed = time.Now()
			d.runSandboxMu.Unlock()
		})
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.cleanupFailed {
		if err := entry.sandbox.Close(ctx); err != nil {
			release()
			return nil, nil, fmt.Errorf("retry sandbox teardown: %w", err)
		}
		entry.sandbox = nil
		entry.cleanupFailed = false
	}
	if entry.sandbox == nil {
		sandbox, err := runtime.OpenRemoteSandbox(ctx, id, workspace, task.Sandbox.Profile, requirements, resources)
		if err != nil {
			release()
			return nil, nil, err
		}
		entry.sandbox = sandbox
	}
	return entry.sandbox, release, nil
}

// closeRunSandboxes closes every shared sandbox of a finished run.
func (d *Daemon) closeRunSandboxes(ctx context.Context, runID string) {
	d.closeSharedSandboxes(ctx, func(entry *runSandbox) bool { return entry.runID == runID })
}

// touchRunSandboxes counts operating the panel browser as use, so the idle
// reaper does not close a sandbox whose browser a person is driving.
func (d *Daemon) touchRunSandboxes(runID string) {
	d.runSandboxMu.Lock()
	defer d.runSandboxMu.Unlock()
	for _, entry := range d.runSandboxes {
		if entry.runID == runID && !entry.lastUsed.IsZero() {
			entry.lastUsed = time.Now()
		}
	}
}

func runSandboxIdleTimeout() time.Duration {
	idle := procwatch.DurationEnv("AGENTFLOW_RUNNER_SANDBOX_IDLE_TIMEOUT", runSandboxIdleTTL)
	if idle < time.Minute {
		return runSandboxIdleTTL
	}
	return idle
}

// Runtime discovery and helper updates may block on external programs.
// Run the idle sweep independently so they cannot delay container teardown.
func (d *Daemon) sweepRunSandboxes(ctx context.Context) {
	idle := runSandboxIdleTimeout()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.reapIdleRunSandboxes(ctx, idle)
		}
	}
}

// reapIdleRunSandboxes closes shared sandboxes unused for longer than idle.
func (d *Daemon) reapIdleRunSandboxes(ctx context.Context, idle time.Duration) {
	cutoff := time.Now().Add(-idle)
	d.closeSharedSandboxes(ctx, func(entry *runSandbox) bool {
		return entry.active == 0 && !entry.lastUsed.IsZero() && entry.lastUsed.Before(cutoff)
	})
}

// closeAllRunSandboxes runs on shutdown: a restarted daemon no longer knows
// the containers it started.
func (d *Daemon) closeAllRunSandboxes(ctx context.Context) {
	d.closeSharedSandboxes(ctx, func(*runSandbox) bool { return true })
}

// Failed closes remain eligible for the next sweep. Readers may not reuse a
// partially torn down environment. The match callback runs under runSandboxMu.
func (d *Daemon) closeSharedSandboxes(ctx context.Context, match func(*runSandbox) bool) {
	d.runSandboxMu.Lock()
	entries := make(map[string]*runSandbox)
	for key, entry := range d.runSandboxes {
		if entry.closing == nil && match(entry) {
			entry.closing = make(chan struct{})
			entries[key] = entry
		}
	}
	d.runSandboxMu.Unlock()
	for key, entry := range entries {
		entry.mu.Lock()
		var err error
		if entry.sandbox != nil {
			err = entry.sandbox.Close(ctx)
			if err != nil {
				log.Printf("close shared sandbox for %s: %v", entry.runID, err)
			}
		}
		entry.cleanupFailed = err != nil
		if err == nil {
			entry.sandbox = nil
		}
		entry.mu.Unlock()
		d.runSandboxMu.Lock()
		if err == nil {
			delete(d.runSandboxes, key)
		}
		close(entry.closing)
		entry.closing = nil
		d.runSandboxMu.Unlock()
	}
}

// runSandboxKey identifies the shared sandbox of a task that runs in a
// shared checkout (runs/<run>/workspace). A child LOOP works in its parent's
// checkout but keeps a sandbox of its own. The id doubles as the container
// name suffix, so it keeps the runner-owned "rt-" prefix that cleanup_run
// enumerates.
func runSandboxKey(task domain.RunnerTask, workspace string, requirements runtime.SandboxRequirements, resources runtime.SandboxResources) (string, string, bool) {
	runID := strings.TrimSpace(task.RunID)
	if runID == "" || task.Sandbox == nil || !sharedRunWorkspace(task.Workspace) {
		return "", "", false
	}
	// Include the resolved bind mount and original run ID. Different roots
	// and names that sanitize identically must never share a container.
	spec, err := json.Marshal(struct {
		RunID        string
		Workspace    string
		Profile      domain.SandboxProfile
		Requirements runtime.SandboxRequirements
		Resources    runtime.SandboxResources
	}{runID, workspace, task.Sandbox.Profile, requirements, resources})
	if err != nil {
		return "", "", false
	}
	sum := sha256.Sum256(spec)
	fingerprint := hex.EncodeToString(sum[:])[:12]
	return runID + "|" + fingerprint, "rt-run-" + containerSafe(runID) + "-" + fingerprint, true
}

// sharedRunWorkspace reports whether workspace is a run's shared checkout,
// runs/<run>/workspace.
func sharedRunWorkspace(workspace string) bool {
	parts := strings.Split(path.Clean(workspace), "/")
	return len(parts) == 3 && parts[0] == "runs" && parts[1] != "" && parts[1] != "." && parts[1] != ".." && parts[2] == "workspace"
}

func containerSafe(v string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '-'
	}, v)
}

// taskSandboxSpec is the sandbox a task asks for: the provider's CLI needs
// plus the Dockerfile it carries.
func taskSandboxSpec(task domain.RunnerTask) (runtime.SandboxRequirements, runtime.SandboxResources) {
	resources := runtime.SandboxResources{}
	if task.Sandbox.Dockerfile != nil {
		resources.Dockerfile = *task.Sandbox.Dockerfile
	}
	// Tasks queued before RunnerLoginRelay was added still carry their auth mode.
	codexLoginRelay := task.Invocation != nil && task.Invocation.CredentialSource == domain.RuntimeAuthLocal &&
		task.Provider == "codex" && strings.TrimSpace(task.Sandbox.Profile.Driver) == domain.SandboxDriverDocker
	if frozen := task.Sandbox.Requirements; frozen != nil {
		requirements := runtime.SandboxRequirements{
			PrivateHome:      frozen.PrivateHome,
			BunFS:            frozen.BunFS,
			RunnerLoginRelay: frozen.RunnerLoginRelay || codexLoginRelay,
		}
		for _, state := range frozen.CLIStates {
			requirements.CLIStates = append(requirements.CLIStates, runtime.CLIStateRequirement{Directory: state.Directory, Files: append([]string(nil), state.Files...)})
		}
		return requirements, resources
	}
	requirements := runtime.ProviderRequirements(task.Provider)
	requirements.RunnerLoginRelay = codexLoginRelay
	if task.Invocation != nil && task.Invocation.CredentialSource != domain.RuntimeAuthPersonal {
		switch task.Provider {
		case "codex":
			requirements.CLIStates = []runtime.CLIStateRequirement{{Directory: ".codex"}}
		case "claude-code":
			requirements.CLIStates = []runtime.CLIStateRequirement{{Directory: ".claude", Files: []string{".claude.json"}}}
		case "codebuddy":
			requirements.CLIStates = []runtime.CLIStateRequirement{{Directory: ".codebuddy", Files: []string{".codebuddy.json"}}}
		}
	}
	return requirements, resources
}

// acquireExistingTaskSandbox takes a reference only to an existing matching
// shared environment. Status readers must never create a replacement container
// while an agent still owns the previous workspace generation.
func (d *Daemon) acquireExistingTaskSandbox(task domain.RunnerTask) (runtime.Sandbox, func()) {
	if task.Sandbox == nil || d.cfg.DisableRunSandboxReuse {
		return nil, nil
	}
	requirements, resources := taskSandboxSpec(task)
	key, _, shared := runSandboxKey(task, d.taskWorkspace(task), requirements, resources)
	if !shared {
		return nil, nil
	}
	d.runSandboxMu.Lock()
	entry := d.runSandboxes[key]
	if entry == nil || entry.closing != nil {
		d.runSandboxMu.Unlock()
		return nil, nil
	}
	entry.active++
	d.runSandboxMu.Unlock()
	release := onceRelease(func() { d.runSandboxMu.Lock(); entry.active--; entry.lastUsed = time.Now(); d.runSandboxMu.Unlock() })
	entry.mu.Lock()
	sb := entry.sandbox
	if entry.cleanupFailed {
		sb = nil
	}
	entry.mu.Unlock()
	if sb == nil {
		release()
		return nil, nil
	}
	return sb, release
}
