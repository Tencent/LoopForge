package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
	"agentflow/internal/preview"
	"agentflow/internal/procwatch"
	"agentflow/internal/runtime"
)

// Daemon is the long-running runner process on a user machine or CVM. It
// only makes outbound connections: HTTPS for durable task data and one WSS
// control channel for low-latency server push (cli-connect.md).
type Daemon struct {
	conversationProcesses runtime.ConversationProcessPool
	conversationMu        sync.Mutex
	conversationForward   runtime.ConversationToolForward
	conversationReplies   map[string]chan domain.RunnerToolResponse
	conversationToolSeq   atomic.Uint64
	cfg                   Config
	client                *Client
	executor              *runtime.ExecutorRunner

	mu                   sync.Mutex
	state                daemonState
	runtimes             []domain.RunnerRuntime
	running              int32
	runLimit             atomic.Pointer[int] // nil for platform runners and older servers
	awaitingRunLimit     atomic.Bool         // a restored session has no registration response
	registerMu           sync.Mutex
	controlMu            sync.RWMutex
	controls             map[string]chan string
	pendingControls      map[string]string
	wsOnline             atomic.Bool
	updateMu             sync.RWMutex
	updateReady          atomic.Bool
	updateDownloadMu     sync.Mutex
	dockerHelperSyncDone chan struct{} // closed after the initial macOS helper sync
	cancelClaimLoop      context.CancelFunc
	heartbeatWake        chan struct{}
	maintenance          runnerMaintenanceState
	runSandboxMu         sync.Mutex
	runSandboxes         map[string]*runSandbox
	managedTasks         map[string]*managedTask
	workspacePreparing   sync.Map // run ID -> active environment preflight, not historical file stamp
	workspacePreparation sync.Map
	workspaceTerminals   runtime.TerminalPool
	checkpointTransfers  runtime.CheckpointTransfers
	checkpointGC         runtime.CheckpointSweep
	workspaceGates       sync.Map // run ID -> *sync.RWMutex; fences manual writes locally
	workspaceRequests    runtime.WorkspaceRequestSlots
	workspaceRoots       *workspaceRoots

	msbInitMu       sync.Mutex
	msbProber       *microsandboxProber
	msbOnlineSeq    atomic.Int64
	heartbeatFailed atomic.Bool
}

type Config struct {
	ServerURL      string
	BootstrapToken string
	StatePath      string
	Name           string
	Labels         []string
	MaxConcurrency int // fallback when the server supplies no personal run limit
	// DefaultWorkspaceRoot is where per-task workspaces are created when a
	// task does not carry its own absolute workspace path.
	DefaultWorkspaceRoot string
	HeartbeatInterval    time.Duration
	LongPollTimeout      time.Duration
	DisableAutoUpdate    bool
	// DisableRunSandboxReuse gives every task its own sandbox instead of one
	// per run and sandbox definition.
	DisableRunSandboxReuse bool
	// ExtraBinaries maps a provider kind to a non-default binary name.
	ExtraBinaries map[string]string
	// ManagedCLIRoot explicitly opts platform runners into managed CLI coordination.
	// Empty leaves ordinary user runners unchanged; it is never inferred from PATH.
	ManagedCLIRoot string
}

type daemonState struct {
	RunnerID     string    `json:"runnerId"`
	ServerURL    string    `json:"serverUrl,omitempty"`
	SessionToken string    `json:"sessionToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

func (st daemonState) usable() bool {
	return st.RunnerID != "" && st.SessionToken != "" && (st.ExpiresAt.IsZero() || st.ExpiresAt.After(time.Now().Add(5*time.Minute)))
}

func DefaultStatePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agentflow-runner", "state.json"), nil
}

func New(cfg Config) (*Daemon, error) {
	cfg.ManagedCLIRoot = strings.TrimSpace(cfg.ManagedCLIRoot)
	cfg.ServerURL = trimTrailingSlash(cfg.ServerURL)
	if cfg.ServerURL == "" {
		return nil, errors.New("server URL is required")
	}
	if cfg.StatePath == "" {
		path, err := DefaultStatePath()
		if err != nil {
			return nil, err
		}
		cfg.StatePath = path
	}
	if cfg.MaxConcurrency < 1 {
		cfg.MaxConcurrency = 1
	}
	if cfg.MaxConcurrency > 32 {
		cfg.MaxConcurrency = 32
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 30 * time.Second
	}
	if cfg.LongPollTimeout <= 0 {
		cfg.LongPollTimeout = 35 * time.Second
	}
	if cfg.DefaultWorkspaceRoot == "" {
		home, _ := os.UserHomeDir()
		cfg.DefaultWorkspaceRoot = filepath.Join(home, ".agentflow-runner", "workspace")
	}
	if cfg.Name == "" {
		host, _ := os.Hostname()
		cfg.Name = host
	}
	roots, err := loadWorkspaceRoots(cfg.DefaultWorkspaceRoot, cfg.StatePath)
	if err != nil {
		return nil, fmt.Errorf("load workspace roots: %w", err)
	}
	cfg.DefaultWorkspaceRoot = roots.legacy
	if err := runtime.SetRepositoryCacheRoot(cfg.DefaultWorkspaceRoot); err != nil {
		log.Printf("repository cache disabled: %v", err)
	}
	d := &Daemon{cfg: cfg, client: NewClient(cfg.ServerURL), executor: runtime.NewExecutorRunner(),
		controls: map[string]chan string{}, pendingControls: map[string]string{}, heartbeatWake: make(chan struct{}, 1),
		workspaceRoots: roots}
	if cfg.BootstrapToken == "" {
		state, err := d.loadState()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load runner session: %w", err)
		}
		if !state.usable() {
			return nil, errors.New("a new runner binding code is required when there is no valid saved session")
		}
	}
	return d, nil
}

func trimTrailingSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// Run blocks until ctx is canceled. It registers (or re-registers) the
// machine, starts heartbeat/control loops, and then long-polls for tasks.
func (d *Daemon) Run(ctx context.Context) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	if err := d.registerUntilReady(ctx); err != nil {
		return err
	}
	d.refreshRuntimes(ctx)
	claimCtx, cancelClaim := context.WithCancel(ctx)
	defer cancelClaim()
	d.cancelClaimLoop = cancelClaim
	if goruntime.GOOS == "darwin" && !d.cfg.DisableAutoUpdate {
		d.dockerHelperSyncDone = make(chan struct{})
	}
	go d.rescanLoop(ctx, 5*time.Minute)
	// Always run the periodic loop so a daemon that resumed a saved session still
	// gets 60s ticks after its first heartbeat response delivers onlineSeq.
	proberDone := d.microsandbox().start(ctx)
	heartbeatDone := d.startHeartbeats(ctx)
	controlDone := make(chan struct{})
	go func() { defer close(controlDone); d.controlLoop(ctx) }()
	err := d.claimLoop(claimCtx)
	if d.updateReady.Load() {
		err = ErrUpdateReady
	}
	// Workspace preparation runs on the control connection. Cancel and join it
	// before closing shared sandboxes, including on an automatic-update exit.
	stop()
	<-controlDone
	d.maintenance.jobs.Wait()
	<-heartbeatDone
	if proberDone != nil {
		<-proberDone
	}
	if d.dockerHelperSyncDone != nil {
		<-d.dockerHelperSyncDone
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	d.closeAllRunSandboxes(closeCtx)
	cancel()
	d.disconnect(context.Background())
	return err
}

// disconnect updates presence immediately on graceful shutdown but retains
// identity/session/default selection so launchd or systemd restarts do not
// require a fresh one-time bind code.
func (d *Daemon) disconnect(ctx context.Context) {
	d.mu.Lock()
	hasSession := d.state.SessionToken != ""
	d.mu.Unlock()
	if !hasSession {
		return
	}
	deregCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := d.client.Disconnect(deregCtx); err != nil {
		log.Printf("disconnect (server will time out the heartbeat instead): %v", err)
	}
}

// ---------- state persistence ----------

func (d *Daemon) loadState() (daemonState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state.RunnerID != "" {
		return d.state, nil
	}
	raw, err := os.ReadFile(d.cfg.StatePath)
	if err != nil {
		return daemonState{}, err
	}
	var st daemonState
	if err := json.Unmarshal(raw, &st); err != nil {
		return daemonState{}, err
	}
	if st.ServerURL != "" && st.ServerURL != d.cfg.ServerURL {
		// Return the parsed state so a caller holding a fresh binding code
		// can rebind this machine (keeping the runner ID for renewal)
		// instead of treating the mismatch as fatal.
		return st, errors.New("runner state belongs to a different server; rebind with a new runner binding code or use a separate state path")
	}
	d.state = st
	return st, nil
}

func (d *Daemon) saveState(st daemonState) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := writeRunnerStateFile(d.cfg.StatePath, raw); err != nil {
		return err
	}
	d.mu.Lock()
	d.state = st
	d.mu.Unlock()
	return nil
}

func writeRunnerStateFile(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Persist a renewed session well before its old deadline, but avoid rewriting
// state.json on every 30-second heartbeat. Registration uses the same lock so
// a renewal cannot overwrite a newly issued token.
func (d *Daemon) refreshSessionExpiry(expires time.Time) {
	if expires.IsZero() {
		return // older servers do not include the renewal field
	}
	d.registerMu.Lock()
	defer d.registerMu.Unlock()
	d.mu.Lock()
	st := d.state
	d.mu.Unlock()
	if st.SessionToken == "" || !st.ExpiresAt.Before(time.Now().Add(7*24*time.Hour)) {
		return
	}
	st.ExpiresAt = expires
	if err := d.saveState(st); err != nil {
		log.Printf("warning: persist renewed runner session: %v", err)
	}
}

// ---------- registration ----------

// LaunchAgents may initially get EHOSTUNREACH until macOS grants Local
// Network access. Keep the process alive across transient startup failures.
func (d *Daemon) registerUntilReady(ctx context.Context) error {
	return d.registerWithBackoff(ctx, 3*time.Second)
}

func (d *Daemon) registerWithBackoff(ctx context.Context, delay time.Duration) error {
	for ctx.Err() == nil {
		err := d.ensureRegistered(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var response *runnerHTTPError
		if errors.As(err, &response) && (response.status == http.StatusUnauthorized || response.status == http.StatusForbidden) &&
			os.Getenv("AGENTFLOW_RUNNER_SERVICE") == "1" {
			// KeepAlive/Restart=always would immediately replay a rejected
			// credential. Rebinding replaces the service and stops this one.
			log.Printf("%v; registration paused until the service is reconfigured", err)
			<-ctx.Done()
			return ctx.Err()
		}
		if !retryRegistration(err) {
			return err
		}
		log.Printf("runner registration temporarily unavailable, retrying in %s", delay)
		if !waitContext(ctx, delay) {
			return ctx.Err()
		}
		delay = min(2*delay, time.Minute)
	}
	return ctx.Err()
}

func retryRegistration(err error) bool {
	var response *runnerHTTPError
	if errors.As(err, &response) {
		return response.status == http.StatusRequestTimeout || response.status == http.StatusTooManyRequests ||
			(response.status >= 500 && response.status < 600)
	}
	var op *net.OpError
	var network net.Error
	return errors.As(err, &op) || errors.Is(err, syscall.EHOSTUNREACH) ||
		(errors.As(err, &network) && network.Timeout()) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func (d *Daemon) ensureRegistered(ctx context.Context) error {
	d.registerMu.Lock()
	defer d.registerMu.Unlock()
	if d.client.sessionToken() != "" {
		return nil
	}
	st, err := d.loadState()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		if d.cfg.BootstrapToken == "" {
			return fmt.Errorf("load runner session: %w", err)
		}
		// A fresh binding code rebinds this machine, including to a new
		// server address (new platform, domain change, or a different
		// spelling of the same one). The saved session never travels to
		// the new address: drop it, keep the runner ID so the server can
		// renew it, and register with the binding code.
		log.Printf("discarding saved runner session (%v); re-registering with a new binding code", err)
		st = daemonState{RunnerID: st.RunnerID}
	}
	if st.usable() {
		d.awaitingRunLimit.Store(true)
		d.client.SetSession(st.SessionToken)
		if st.ServerURL == "" {
			st.ServerURL = d.cfg.ServerURL
			if err := d.saveState(st); err != nil {
				log.Printf("warning: persist runner server URL: %v", err)
			}
		}
		return nil
	}
	return d.registerLocked(ctx, st.RunnerID)
}

func (d *Daemon) registerLocked(ctx context.Context, runnerID string) error {
	if d.cfg.BootstrapToken == "" {
		return errors.New("the saved runner session is no longer valid; generate a new runner binding code")
	}
	d.refreshRuntimes(ctx)
	name := d.cfg.Name
	if name == "" {
		name = "runner"
	}
	regReq := RegisterRequest{
		RunnerID:               runnerID,
		Name:                   name,
		OS:                     goruntime.GOOS,
		Arch:                   goruntime.GOARCH,
		Version:                runnerVersion,
		Labels:                 d.cfg.Labels,
		MaxConcurrency:         d.cfg.MaxConcurrency,
		Runtimes:               d.currentRuntimes(),
		NativeSandboxAvailable: runtime.NativeSandboxAvailable(domain.SandboxDriverNative),
	}
	if p := d.existingMicrosandbox(); p != nil {
		regReq.Microsandbox = p.snapshotForHeartbeat(d.msbOnlineSeq.Load())
	}
	resp, err := d.client.Register(ctx, d.cfg.BootstrapToken, regReq)
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	d.client.SetSession(resp.SessionToken)
	d.applyRunLimit(resp.RunLimit)
	if resp.OnlineSeq > 0 {
		d.msbOnlineSeq.Store(resp.OnlineSeq)
		p := d.microsandbox()
		p.SetOnlineSeq(resp.OnlineSeq)
		p.trigger()
	}
	if err := d.saveState(daemonState{RunnerID: resp.RunnerID, ServerURL: d.cfg.ServerURL, SessionToken: resp.SessionToken, ExpiresAt: resp.ExpiresAt}); err != nil {
		log.Printf("warning: persist runner state: %v", err)
	}
	log.Printf("registered as %s (session expires %s, concurrency=%d)", resp.RunnerID, resp.ExpiresAt.Format(time.RFC3339), d.taskConcurrency())
	return nil
}

func (d *Daemon) clientSession() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state.SessionToken
}

func (d *Daemon) runnerID() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state.RunnerID
}

// reregisterWithLock is the recovery path when the server rejects a session.
func (d *Daemon) reregister(ctx context.Context) error {
	d.registerMu.Lock()
	defer d.registerMu.Unlock()
	d.mu.Lock()
	runnerID := d.state.RunnerID
	d.mu.Unlock()
	return d.registerLocked(ctx, runnerID)
}

// ---------- runtime discovery ----------

func (d *Daemon) refreshRuntimes(ctx context.Context) {
	var runtimes []domain.RunnerRuntime
	if d.cfg.ManagedCLIRoot == "" {
		runtimes = DetectRuntimes(ctx, d.cfg.ExtraBinaries)
	} else {
		var err error
		runtimes, err = d.detectManagedRuntimes(ctx)
		if err != nil {
			log.Printf("managed CLI discovery: %v", err)
			return
		}
	}
	d.mu.Lock()
	d.runtimes = runtimes
	d.mu.Unlock()
}

func (d *Daemon) currentRuntimes() []domain.RunnerRuntime {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]domain.RunnerRuntime(nil), d.runtimes...)
}

func (d *Daemon) availableProviders() []string {
	providers := make([]string, 0)
	for _, rt := range d.currentRuntimes() {
		if rt.Status != domain.RuntimeStatusDisabled {
			providers = append(providers, rt.Provider)
		}
	}
	return providers
}

func (d *Daemon) rescanLoop(ctx context.Context, interval time.Duration) {
	helperSynced := false
	if d.dockerHelperSyncDone != nil {
		helperSynced = d.refreshDockerRunnerHelper(ctx, false)
		close(d.dockerHelperSyncDone)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.refreshRuntimes(ctx)
			if d.dockerHelperSyncDone != nil {
				helperSynced = d.refreshDockerRunnerHelper(ctx, helperSynced)
			}
			d.reapIdleRunSandboxes(ctx, runSandboxIdleTTL)
		}
	}
}

// ---------- heartbeat ----------

func (d *Daemon) startHeartbeats(ctx context.Context) <-chan struct{} {
	// Restarts reuse a saved session. Refresh presence and the limit before
	// the first claim, even when the service still has -concurrency 1.
	d.heartbeat(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer d.checkpointGC.Close()
		ticker := time.NewTicker(d.cfg.HeartbeatInterval)
		defer ticker.Stop()
		backoff := time.Second
		for ctx.Err() == nil {
			// Keep control requests available during a heartbeat outage. Only
			// the initial sync needs a faster retry than the normal ticker.
			var retry <-chan time.Time
			if d.awaitingRunLimit.Load() && backoff < d.cfg.HeartbeatInterval {
				retry = time.After(backoff)
				backoff = min(2*backoff, 30*time.Second)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-retry:
			case <-d.heartbeatWake:
			}
			d.heartbeat(ctx)
		}
	}()
	return done
}

func (d *Daemon) wakeHeartbeat() {
	select {
	case d.heartbeatWake <- struct{}{}:
	default:
	}
}

func (d *Daemon) heartbeat(ctx context.Context) {
	req := HeartbeatRequest{
		Status:                 "idle",
		RunningTasks:           int(atomic.LoadInt32(&d.running)),
		Version:                runnerVersion,
		Runtimes:               d.currentRuntimes(),
		NativeSandboxAvailable: runtime.NativeSandboxAvailable(domain.SandboxDriverNative),
	}
	if !d.awaitingRunLimit.Load() {
		concurrency := d.taskConcurrency()
		req.MaxConcurrency = &concurrency
	}
	if req.RunningTasks > 0 {
		req.Status = "busy"
	}
	if p := d.existingMicrosandbox(); p != nil {
		req.Microsandbox = p.snapshotForHeartbeat(d.msbOnlineSeq.Load())
	}
	req.CheckpointCandidates = d.checkpointGC.Candidates(d.cfg.DefaultWorkspaceRoot, d.runnerID(), time.Now())
	hbCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	response, err := d.client.Heartbeat(hbCtx, req)
	// A single old replica during a rolling update should not change capacity.
	// Confirm a missing field immediately, within the same timeout budget.
	if err == nil && response.RunLimit == nil && d.runLimit.Load() != nil {
		response, err = d.client.Heartbeat(hbCtx, req)
	}
	if err == ErrUnauthorized {
		d.heartbeatFailed.Store(true)
		if regErr := d.reregister(ctx); regErr != nil {
			log.Printf("re-register failed: %v", regErr)
		}
	} else if err != nil {
		d.heartbeatFailed.Store(true)
		log.Printf("heartbeat: %v", err)
	} else {
		recovered := d.heartbeatFailed.Swap(false)
		d.refreshSessionExpiry(response.ExpiresAt)
		d.checkpointGC.Discard(d.cfg.DefaultWorkspaceRoot, d.runnerID(), req.CheckpointCandidates, response.DiscardCheckpoints)
		if d.applyRunLimit(response.RunLimit) {
			d.wakeHeartbeat() // report the applied limit without waiting a full interval
		}
		if response.OnlineSeq > 0 {
			prevSeq := d.msbOnlineSeq.Swap(response.OnlineSeq)
			p := d.microsandbox()
			p.SetOnlineSeq(response.OnlineSeq)
			if prevSeq != response.OnlineSeq || recovered {
				p.trigger()
			}
		}
	}
}

// applyRunLimit returns whether to report a newly confirmed capacity. Legacy
// servers ignore capacity reports, so a rollback needs no extra heartbeat.
func (d *Daemon) applyRunLimit(limit *int) bool {
	if limit != nil && *limit < 0 {
		return false
	}
	prev := d.runLimit.Swap(limit)
	pending := d.awaitingRunLimit.Swap(false)
	if limit != nil && (prev == nil || *prev != *limit) {
		log.Printf("personal runner task concurrency=%d (workspace limit, 0=unlimited)", *limit)
		return true
	}
	if limit == nil && (pending || prev != nil) {
		log.Printf("runner task concurrency=%d (local setting)", d.cfg.MaxConcurrency)
	}
	return pending
}

func (d *Daemon) taskConcurrency() int {
	if limit := d.runLimit.Load(); limit != nil {
		return *limit
	}
	return d.cfg.MaxConcurrency
}

func (d *Daemon) claimCapacity() int {
	if d.awaitingRunLimit.Load() {
		return 0
	}
	limit := d.taskConcurrency()
	if limit == 0 {
		// Unlimited: each request leases just one task. No slot pool to size.
		return 1
	}
	return limit - int(atomic.LoadInt32(&d.running))
}

// ---------- claim loop ----------

func (d *Daemon) claimLoop(ctx context.Context) error {
	for {
		if d.updateReady.Load() {
			return ErrUpdateReady
		}
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		providers := d.availableProviders()
		if len(providers) == 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(10 * time.Second):
			}
			continue
		}
		capacity := d.claimCapacity()
		if capacity <= 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		task, found, err := d.claimTask(ctx, providers, capacity)
		if errors.Is(err, ErrUpdateReady) {
			return err
		}
		if err == ErrUnauthorized {
			if regErr := d.reregister(ctx); regErr != nil {
				log.Printf("re-register failed: %v", regErr)
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(5 * time.Second):
				}
			}
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Printf("claim: %v", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(3 * time.Second):
			}
			continue
		}
		if !found || task == nil {
			continue
		}
		go d.executeTask(ctx, *task)
	}
}

// Request preflight even with updates disabled. A heartbeat can introduce a
// personal limit while a poll started with the local fallback is in flight.
func (d *Daemon) claimTaskUncoordinated(ctx context.Context, providers []string, capacity int) (*domain.RunnerTask, bool, error) {
	waitCtx, cancel := context.WithTimeout(ctx, d.cfg.LongPollTimeout+15*time.Second)
	ready, legacyTask, err := d.client.WaitForTask(waitCtx, ClaimRequest{AvailableRuntimes: providers, Capacity: capacity})
	cancel()
	if err != nil || !ready {
		return nil, false, err
	}
	if legacyTask != nil {
		// Servers that ignore preflight already granted this lease.
		atomic.AddInt32(&d.running, 1)
		return legacyTask, true, nil
	}
	if !d.cfg.DisableAutoUpdate {
		d.checkUpdatesBeforeClaim(ctx)
	}

	d.updateMu.RLock()
	defer d.updateMu.RUnlock()
	if d.updateReady.Load() {
		return nil, false, ErrUpdateReady
	}
	// Recheck after the wait and any update checks. If another runner took
	// the task, return to preflight instead of waiting with this capacity.
	capacity = d.claimCapacity()
	if capacity <= 0 {
		return nil, false, nil
	}
	claimCtx, cancel := context.WithTimeout(ctx, d.cfg.LongPollTimeout+15*time.Second)
	defer cancel()
	task, found, err := d.client.Claim(claimCtx, ClaimRequest{AvailableRuntimes: providers, Capacity: capacity, NoWait: true})
	if found && task != nil && err == nil {
		atomic.AddInt32(&d.running, 1)
	}
	return task, found, err
}

// ---------- task execution ----------

func (d *Daemon) executeTask(ctx context.Context, task domain.RunnerTask) {
	defer atomic.AddInt32(&d.running, -1)
	defer d.releaseManagedTask(task.ID)
	// A claim already owns a lease. Keep it alive while waiting for workspace
	// locks, cloning repositories, creating sandboxes and collecting outputs too.
	ctx, stopLease := d.keepTaskLease(ctx, task, leaseRenewInterval)
	defer stopLease()
	ctx = runtime.WithProjectCredentialEnv(ctx, task.ProjectCredentialEnv)
	ctx = d.withDockerRunnerHelperWait(ctx)
	ctx = gitwork.WithSSHKnownHosts(ctx, task.GitSSHKnownHosts)
	// The read fence ends before the completion report: once the control plane
	// sees this task terminal (and lets a paused run continue), a follow-up
	// preparation or snapshot must not still find the gate held.
	releaseGate := func() {}
	if task.RunID != "" {
		gate := d.workspaceGate(d.taskGateKey(task))
		gate.RLock()
		releaseGate = onceRelease(gate.RUnlock)
	}
	defer releaseGate()
	d.registerTaskControl(task.ID)
	defer d.unregisterTaskControl(task.ID)
	log.Printf("task %s claimed (provider=%s attempt=%d)", task.ID, task.Provider, task.Attempt)

	var result execResult
	var artifacts map[string]string
	managed := d.managedTaskState(task.ID)
	var workspaceErr error
	if task.RunID != "" && task.Action == "" {
		workspaceErr = d.bindWorkspace(relativeWorkspaceOwner(task.Workspace), true)
	}
	switch {
	case len(task.ProjectCredentialIDs) > 0 && len(task.ProjectCredentialEnv) == 0:
		result = execResult{status: domain.RunnerTaskFailed, errMsg: "未收到任务绑定的项目凭据"}
	case managed != nil && managed.err != nil:
		result = execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("pin managed CLI inventory: %v", managed.err)}
	case workspaceErr != nil:
		result = execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("bind workspace: %v", workspaceErr)}
	case task.Action == domain.RunnerTaskActionCleanupRun:
		result = d.executeRunCleanup(ctx, task)
	case task.Action == domain.RunnerTaskActionArchivePreview:
		result = d.executePreviewArchive(ctx, task)
	case task.Action == domain.RunnerTaskActionPullWorkBranch, task.Action == domain.RunnerTaskActionPushWorkBranch:
		result = d.executeWorkBranchSync(ctx, task)
	case task.Action == domain.RunnerTaskActionIntegrate:
		result = d.executeIntegrate(ctx, task)
	case task.Action == domain.RunnerTaskActionAlignBaseline:
		result = d.executeAlignBaseline(ctx, task)
	case task.Action != "":
		// Never fall through to the shell/Agent paths for an action this
		// build does not know.
		result = execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("unsupported runner action %q; update the runner", task.Action)}
	case task.Command != "":
		// Terminal task (verification gate / sandbox-side command).
		result = d.executeTerminal(ctx, task)
		if result.status == domain.RunnerTaskSuccess {
			artifacts = collectRunnerInvocationArtifacts(d.taskWorkspace(task), task.Invocation)
		}
	case task.Invocation != nil:
		// Workflow-dispatched Agent invocation: reconstruct the same
		// materialized asset view the control plane builds locally, then run
		// the Agent CLI in the workflow workspace on this machine.
		result, artifacts = d.executeInvocation(ctx, task)
	case task.Provider == mockProviderKind:
		result = d.executeMock(ctx, task)
	default:
		binary, ok := d.taskProviderBinary(task)
		if !ok {
			result = execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("provider %s is no longer available on this runner", task.Provider)}
		} else {
			argv, err := providerArgv(task.Provider, binary, task.Prompt, task.Args)
			if err != nil {
				result = execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}
			} else {
				result = d.executeProcess(ctx, task, argv, d.taskManagedEnvironment(task))
			}
		}
	}

	d.uploadTaskOutputs(ctx, task, result.outputs)
	if result.dockerExit != "" || task.Invocation != nil && result.status == domain.RunnerTaskFailed {
		if result.outputs == nil {
			result.outputs = &domain.RunnerTaskOutputs{}
		}
		result.outputs.DockerExit = result.dockerExit
	}
	if task.Invocation != nil && result.status == domain.RunnerTaskFailed {
		result.outputs.RecoveryState = result.recoveryState
		if result.outputs.RecoveryState == "" {
			result.outputs.RecoveryState = domain.RunRecoveryNone
		}
	}
	releaseGate()
	completeCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req := CompleteRequest{Status: result.status, Result: result.result, Error: result.errMsg, Artifacts: artifacts, Outputs: result.outputs}
	if result.status == domain.RunnerTaskFailed || result.status == domain.RunnerTaskSuccess {
		exit := result.exitCode
		req.ExitCode = &exit
	}
	if err := d.reportTaskCompletion(completeCtx, task.ID, req); err != nil {
		log.Printf("task %s complete report: %v", task.ID, err)
		if !errors.Is(err, ErrTaskLeaseLost) && !errors.Is(err, ErrUnauthorized) {
			reportCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			report := CompleteRequest{Status: domain.RunnerTaskFailed, Error: fmt.Sprintf("%s：%.512s", domain.RunnerResultReportError, err.Error())}
			if result.dockerExit != "" {
				report.Outputs = &domain.RunnerTaskOutputs{DockerExit: result.dockerExit}
			}
			if reportErr := retryTaskTransfer(reportCtx, func() error { return d.client.Complete(reportCtx, task.ID, report) }); reportErr != nil && !errors.Is(reportErr, ErrTaskLeaseLost) {
				log.Printf("task %s report completion failure: %v", task.ID, reportErr)
			}
		}
	}
	log.Printf("task %s finished (%s)", task.ID, result.status)
}

func (d *Daemon) reportTaskCompletion(ctx context.Context, taskID string, req CompleteRequest) error {
	err := retryTaskTransfer(ctx, func() error { return d.client.Complete(ctx, taskID, req) })
	var response *runnerHTTPError
	if req.Outputs == nil || len(req.Outputs.Patches)+len(req.Outputs.Recovered) == 0 ||
		!errors.As(err, &response) || (response.status != http.StatusBadRequest && response.status != http.StatusRequestEntityTooLarge) {
		return err
	}
	// Repository inventories and recovery notes are optional diagnostics.
	// Preserve the terminal status and declared files if their report is too large.
	log.Printf("task %s retrying completion without optional diagnostics: %v", taskID, err)
	outputs := *req.Outputs
	outputs.Patches, outputs.Recovered = nil, nil
	req.Outputs = &outputs
	return retryTaskTransfer(ctx, func() error { return d.client.Complete(ctx, taskID, req) })
}

func (d *Daemon) executeRunCleanup(ctx context.Context, task domain.RunnerTask) execResult {
	if err := d.client.StartTask(ctx, task.ID); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start cleanup: %v", err)}
	}
	root, err := filepath.Abs(d.taskWorkspaceBase(task))
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("resolve workspace root: %v", err)}
	}
	target, err := filepath.Abs(d.taskWorkspace(task))
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("resolve cleanup workspace: %v", err)}
	}
	rel, err := filepath.Rel(root, target)
	expected := filepath.Join("runs", task.RunID)
	if err != nil || task.RunID == "" || filepath.Clean(rel) != filepath.Clean(expected) || rel == "." || strings.HasPrefix(rel, "..") {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("refusing unsafe runner workspace cleanup %q", target)}
	}
	if err := d.bindWorkspace(relativeWorkspaceOwner(task.Workspace), false); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("bind workspace for cleanup: %v", err)}
	}
	d.closeRunSandboxes(ctx, task.RunID)
	if task.Sandbox != nil && strings.EqualFold(task.Sandbox.Profile.Driver, "docker") {
		if err := cleanupDockerWorkspace(ctx, target); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("cleanup docker sandbox: %v", err)}
		}
	}
	if err := runtime.RemoveWorkspaceTree(target); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("remove runner workspace: %v", err)}
	}
	_ = d.client.SendEvents(ctx, task.ID, []domain.RunnerTaskEvent{{Seq: 1, Type: "system", Data: "run sandbox and workspace removed", Ts: time.Now().UTC()}})
	return execResult{status: domain.RunnerTaskSuccess, exitCode: 0, result: "run sandbox and workspace removed"}
}

func cleanupDockerWorkspace(ctx context.Context, workspace string) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil
	}
	// A task container mounts runs/<run>/<node>, while this cleanup targets
	// runs/<run>. Enumerate only runner-owned containers, then match their bind
	// mount sources against the run directory so crash-orphaned node containers
	// are removed as well.
	out, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "name=^/agentflow-rt-").CombinedOutput()
	if err != nil {
		return fmt.Errorf("list containers: %w: %s", err, strings.TrimSpace(string(out)))
	}
	for _, id := range strings.Fields(string(out)) {
		mountOut, mountErr := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{range .Mounts}}{{println .Source}}{{end}}", id).CombinedOutput()
		if mountErr != nil {
			// The container can exit between ps and inspect: closeRunSandboxes
			// removes it, or the daemon already reaped it. A missing container
			// has nothing left to clean.
			if dockerObjectGone(string(mountOut), mountErr) {
				continue
			}
			return fmt.Errorf("inspect container %s mounts: %w: %s", id, mountErr, strings.TrimSpace(string(mountOut)))
		}
		belongsToRun := false
		for _, source := range strings.Fields(string(mountOut)) {
			if workspaceContainsPath(workspace, source) {
				belongsToRun = true
				break
			}
		}
		if !belongsToRun {
			continue
		}
		imageOut, _ := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.Config.Image}}", id).Output()
		image := strings.TrimSpace(string(imageOut))
		if removeOut, removeErr := exec.CommandContext(ctx, "docker", "rm", "-f", "-v", id).CombinedOutput(); removeErr != nil {
			if dockerObjectGone(string(removeOut), removeErr) {
				continue
			}
			return fmt.Errorf("remove container %s: %w: %s", id, removeErr, strings.TrimSpace(string(removeOut)))
		}
		if strings.HasPrefix(image, "agentflow-tmp-rt-") {
			_ = exec.CommandContext(ctx, "docker", "rmi", "-f", image).Run()
		}
	}
	return nil
}

// dockerObjectGone reports that id disappeared after docker ps listed it.
func dockerObjectGone(output string, err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(output + "\n" + err.Error())
	return strings.Contains(msg, "no such object") ||
		strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "container not found")
}

func workspaceContainsPath(workspace, candidate string) bool {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return false
	}
	path, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// taskWorkspace resolves the task's workspace. Workflow tasks carry a
// relative path shared by the node's CLI runs and gate commands; manual
// tasks fall back to a per-task directory.
func (d *Daemon) taskWorkspace(task domain.RunnerTask) string {
	ws := strings.TrimSpace(task.Workspace)
	if ws == "" {
		return d.defaultWorkspace(task.ID)
	}
	if filepath.IsAbs(ws) {
		return ws
	}
	return filepath.Join(d.taskWorkspaceBase(task), filepath.FromSlash(ws))
}

func (d *Daemon) taskWorkspaceBase(task domain.RunnerTask) string {
	if task.RunID == "" {
		return d.cfg.DefaultWorkspaceRoot
	}
	return d.workspaceBase(relativeWorkspaceOwner(task.Workspace))
}

// executeTerminal runs a command task (`sh -lc <command>`) in the task
// workspace. This is the remote-terminal capability used by workflow scripts
// and verification gates.
func (d *Daemon) executeTerminal(ctx context.Context, task domain.RunnerTask) execResult {
	workspace := d.taskWorkspace(task)
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("workspace %s: %v", workspace, err)}
	}
	sandbox, release, err := d.acquireExecutionTaskSandbox(ctx, task)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("create runner sandbox: %v", err)}
	}
	defer release()
	if task.Invocation != nil {
		checkoutCtx := taskRepositoryContext(ctx, task, sandbox, task.Invocation)
		if err := checkoutInvocationRepositories(checkoutCtx, workspace, task.Invocation); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("repository checkout: %v", err), recoveryState: runnerErrorRecoveryState(err)}
		}
		if err := writeRunnerHumanContext(workspace, task.Invocation.HumanContext); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("write human context: %v", err)}
		}
		if err := d.prepareTaskInvocation(ctx, workspace, task); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}
		}
	}
	command := runtime.CommandSpec{Argv: []string{"sh", "-lc", task.Command}, Provider: "script"}
	if task.Invocation != nil {
		servers := task.Invocation.MCPCallServers
		if len(servers) == 0 {
			servers = task.Invocation.Assets.MCPServers
		}
		bound, _, _ := runtime.PrepareMCPServers(domain.AgentAssetBundle{MCPServers: servers, MCPFiles: task.Invocation.Assets.MCPFiles}, d.mcpTarget(false, task.Invocation.GitHTTPCredentials))
		if err := runtime.ProvisionMCPAssets(ctx, sandbox, workspace, bound, nil); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("provision MCP: %v", err)}
		}
		env, err := runtime.ScriptMCPEnvironment(ctx, sandbox, workspace, bound.MCPServers)
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare mcp call: %v", err)}
		}
		command = runtime.WithCommandEnvironment(command, env)
		command.Argv = runtime.BindMCPCallArgv(sandbox, command.Argv)
		gitEnv, closeGit, err := runtime.RunGitEnvironment(ctx, sandbox, workspace, invocationGitCredentials(task.Invocation))
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare git credentials: %v", err)}
		}
		defer closeGit()
		command = runtime.WithCommandEnvironment(command, gitEnv)
		cleanup, err := runtime.BindGitSSH(ctx, sandbox, workspace, &command, task.Invocation.GitSSHKeys)
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare git credentials: %v", err)}
		}
		defer cleanup()
	}
	var baseline runtime.ArtifactOutputBaseline
	if task.Invocation != nil {
		baseline, err = runtime.SnapshotArtifactOutputs(workspace, task.Invocation.FreshOutputFiles)
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("check prior outputs: %v", err)}
		}
	}
	var result execResult
	if sandbox != nil {
		result = d.executeSandboxProcess(ctx, task, sandbox, command)
	} else {
		result = d.executeProcess(ctx, task, command.Argv, runtime.CommandEnvironment(command))
	}
	result.outputs = collectTaskOutputs(workspace, task.Invocation, baseline)
	return result
}

// mcpTarget addresses platform-served MCP servers through this runner's own
// server URL, the one platform address known to be reachable from here.
func (d *Daemon) mcpTarget(requireCredentials bool, hostCredentials ...map[string]domain.GitHTTPExecutionCredential) runtime.MCPTarget {
	var credentials map[string]domain.GitHTTPExecutionCredential
	if len(hostCredentials) > 0 {
		credentials = hostCredentials[0]
	}
	return runtime.MCPTarget{ServerURL: d.cfg.ServerURL, GitHTTPCredentials: credentials, RequireCredentials: requireCredentials}
}

// executeInvocation runs a workflow Agent node locally: it materializes the
// Agent asset view (rules/skills/MCP, provider configuration, task prompt)
// in the task workspace, checks out the run's repository when the task
// carries one (the sandbox and workspace live on this machine), and spawns
// the CLI through the same closed command contract the control plane uses.
// On success it uploads the declared artifact files so the engine can
// continue its verification pipeline.
func (d *Daemon) executeInvocation(ctx context.Context, task domain.RunnerTask) (execResult, map[string]string) {
	inv := task.Invocation
	workspace := d.taskWorkspace(task)
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("workspace %s: %v", workspace, err)}, nil
	}
	sandbox, release, err := d.acquireExecutionTaskSandbox(ctx, task)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("create runner sandbox: %v", err)}, nil
	}
	defer release()
	checkoutCtx := taskRepositoryContext(ctx, task, sandbox, inv)
	checkoutErr := checkoutInvocationRepositories(checkoutCtx, workspace, inv)
	repositoryFallback := checkoutErr != nil && !errors.Is(checkoutErr, gitwork.ErrWorkBranchExists) && inv.RepositoryPreparationFallback && ctx.Err() == nil
	if checkoutErr != nil {
		if !repositoryFallback {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("repository checkout: %v", checkoutErr), recoveryState: runnerErrorRecoveryState(checkoutErr)}, nil
		}
		task.Prompt = runtime.GitPreparationFallbackPrompt(locale.Language(inv.Language), invocationRepositoryContexts(inv), checkoutErr.Error()) + task.Prompt
	}
	if err := writeRunnerHumanContext(workspace, inv.HumanContext); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("write human context: %v", err)}, nil
	}
	if err := d.prepareTaskInvocation(ctx, workspace, task); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
	}
	var previewBuild *preview.RepositoryBuild
	if inv.RepositoryPreview != nil && !repositoryFallback {
		previewBuild, err = preview.InspectRepositoryBuild(workspace, inv.RepositoryPreview)
		if errors.Is(err, preview.ErrNoFrontendRepositories) {
			if err := d.client.StartTask(ctx, task.ID); err != nil {
				return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start: %v", err)}, nil
			}
			return skippedRepositoryPreview(), nil
		}
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
		}
	}
	baseline, err := runtime.SnapshotArtifactOutputs(workspace, inv.FreshOutputFiles)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("check prior outputs: %v", err)}, nil
	}
	finish := func(result execResult) (execResult, map[string]string) {
		// The engine can accept a gate and its artifacts after a provider stream
		// drops its final event. Publish the index in that case too.
		missingTerminal := !repositoryFallback && strings.Contains(result.errMsg, "without a terminal result")
		if inv.RepositoryPreview != nil && (result.status == domain.RunnerTaskSuccess || missingTerminal) {
			if previewBuild == nil {
				var err error
				previewBuild, err = preview.InspectRepositoryBuild(workspace, inv.RepositoryPreview)
				if errors.Is(err, preview.ErrNoFrontendRepositories) {
					return skippedRepositoryPreview(), nil
				}
				if err != nil {
					return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
				}
			}
			if err := previewBuild.PublishIndex(); err != nil {
				return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error(), exitCode: 1}, nil
			}
		}
		result.outputs = collectTaskOutputs(workspace, inv, baseline)
		if result.status != domain.RunnerTaskSuccess {
			return result, nil
		}
		if inv.RepositoryPreview != nil {
			if result.outputs == nil {
				result.outputs = &domain.RunnerTaskOutputs{}
			}
			result.outputs.RepositoryPreview = domain.PreviewReady
		}
		return result, collectRunnerInvocationArtifacts(workspace, inv)
	}
	driver := "runner"
	if task.Sandbox != nil {
		driver = task.Sandbox.Profile.Driver
	}
	target := d.mcpTarget(true, inv.GitHTTPCredentials)
	sshRepoCount := len(inv.GitSSHRemotes())
	target.SSHRepositoriesOnly = sshRepoCount > 0 && sshRepoCount == max(len(inv.Repositories), 1)
	boundAssets, _, err := runtime.PrepareMCPServers(inv.Assets, target)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("bind MCP credentials: %v", err)}, nil
	}
	if err := runtime.ProvisionMCPAssets(ctx, sandbox, workspace, boundAssets, nil); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("provision MCP: %v", err)}, nil
	}
	executor := d.invocationExecutor(task)
	var browserMCP *domain.MCPServerDefinition
	if !inv.DisableBrowser && runtime.BrowserWantedForExecutor(executor.Kind) {
		browserMCP = runtime.EnsureSandboxBrowser(ctx, sandbox, workspace, inv.RunID, nil)
	}
	prepared, err := d.executor.PrepareRemote(workspace, runtime.RemoteInvocation{
		InvocationID: inv.InvocationID,
		Executor:     executor,
		Agent:        inv.Agent,
		Assets:       boundAssets,
		Prompt:       task.Prompt,
		Options: runtime.InvocationOptions{
			RunID: inv.RunID, NodeID: inv.NodeID, ResumeSessionID: inv.ResumeSessionID,
			Language:       inv.Language,
			GateResultPath: inv.GateResultPath, Repositories: invocationRepositoryContexts(inv),
			BrowserMCP: browserMCP, RunnerLogin: inv.CredentialSource == domain.RuntimeAuthLocal,
			DisableBrowser:     inv.DisableBrowser,
			CodexContextWindow: inv.CodexContextWindow,
		},
		Driver: driver,
	})
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare invocation: %v", err)}, nil
	}
	if prepared.Builtin {
		if repositoryFallback {
			return execResult{status: domain.RunnerTaskFailed, errMsg: "builtin executor cannot recover a failed repository checkout"}, nil
		}
		// Builtin executors (mock) need no CLI process.
		if err := d.client.StartTask(ctx, task.ID); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start: %v", err)}, nil
		}
		_ = d.client.SendEvents(ctx, task.ID, []domain.RunnerTaskEvent{{Seq: 1, Type: "system", Data: "builtin executor completed in-process", Ts: time.Now().UTC()}})
		return finish(execResult{status: domain.RunnerTaskSuccess, exitCode: 0, result: prepared.BuiltinResult})
	}
	argv := prepared.Command.Argv
	if sandbox == nil || !strings.EqualFold(task.Sandbox.Profile.Driver, "docker") {
		argv = resolveCommandPath(argv)
	}
	argv, credentialEnv, err := bindInvocationCredentials(inv, prepared.Command.CredentialBindings, argv, workspace, driver == domain.SandboxDriverDocker)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
	}
	if runtime.IsAgentCLI(prepared.Command.Provider) {
		var agentEnv map[string]string
		if inv.CredentialSource == domain.RuntimeAuthLocal && domain.SupportsRunnerLogin(prepared.Command.Provider) {
			var cleanup func() error
			agentEnv, cleanup, err = runtime.PrepareRunnerAgentCLILogin(sandbox, prepared.Command)
			if cleanup != nil {
				defer func() {
					if err := cleanup(); err != nil {
						log.Printf("task %s: clean sandbox CLI login: %v", task.ID, err)
					}
				}()
			}
		} else {
			cred := runtime.ProviderCredential{APIKey: inv.AgentCLIAPIKey, BaseURL: inv.AgentCLIBaseURL, Protocol: inv.AgentCLIProtocol, Models: inv.AgentCLIModels}
			argv, agentEnv, err = runtime.BindAgentCLICommand(sandbox, workspace, prepared.Command, cred, argv)
		}
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
		}
		for key, value := range agentEnv {
			credentialEnv[key] = value
		}
	} else if sandbox != nil && inv.CredentialSource == domain.RuntimeAuthPersonal && prepared.Command.PrivateHome {
		credentialEnv, err = bindSandboxPrivateHome(workspace, task.Sandbox.Profile.Driver, task.Provider, credentialEnv)
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
		}
	} else if sandbox != nil && inv.CredentialSource == domain.RuntimeAuthLocal && prepared.Command.PrivateHome {
		loginEnv, cleanup, err := runtime.PrepareRunnerSandboxLogin(sandbox, prepared.Command.Provider, inv.RunID, inv.NodeID)
		if err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: err.Error()}, nil
		}
		if cleanup != nil {
			defer func() {
				if err := cleanup(); err != nil {
					log.Printf("task %s: clean sandbox CLI login: %v", task.ID, err)
				}
			}()
		}
		for key, value := range loginEnv {
			credentialEnv[key] = value
		}
	}
	var commandEnv map[string]string
	if sandbox != nil && task.Sandbox != nil {
		commandEnv = runtime.CommandEnvironmentForSandbox(prepared.Command, task.Sandbox.Profile.Environment)
	} else {
		commandEnv = runtime.CommandEnvironment(prepared.Command)
	}
	for key, value := range d.taskManagedEnvironment(task) {
		commandEnv[key] = value
	}
	if prepared.Command.HookOutput != "" {
		commandEnv["AGENTFLOW_HOOK_OUTPUT"] = prepared.Command.HookOutput
	}
	for key, value := range credentialEnv {
		commandEnv[key] = value
	}
	var gitSSHKeys map[string]string
	if slices.Contains(prepared.Command.CredentialBindings, runtime.BindGit) {
		gitEnv, closeGit, gitErr := runtime.RunGitEnvironment(ctx, sandbox, workspace, invocationGitCredentials(inv))
		if gitErr != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare git credentials: %v", gitErr)}, nil
		}
		defer closeGit()
		gitSSHKeys = inv.GitSSHKeys
		for key, value := range gitEnv {
			commandEnv[key] = value
		}
	}
	if slices.Contains(prepared.Command.CredentialBindings, runtime.BindMCP) {
		servers := inv.MCPCallServers
		if len(servers) == 0 {
			servers = boundAssets.MCPServers
		} else {
			gateAssets, _, _ := runtime.PrepareMCPServers(domain.AgentAssetBundle{MCPServers: servers}, d.mcpTarget(false, inv.GitHTTPCredentials))
			servers = gateAssets.MCPServers
		}
		mcpEnv, mcpErr := runtime.ScriptMCPEnvironment(ctx, sandbox, workspace, servers)
		if mcpErr != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare mcp call: %v", mcpErr)}, nil
		}
		for key, value := range mcpEnv {
			commandEnv[key] = value
		}
		argv = runtime.BindMCPCallArgv(sandbox, argv)
	}
	var result execResult
	command := prepared.Command
	command.Argv = argv
	command = runtime.WithCommandEnvironment(command, commandEnv)
	stopSSH, err := runtime.BindGitSSH(ctx, sandbox, workspace, &command, gitSSHKeys)
	if err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("prepare git credentials: %v", err)}, nil
	}
	defer stopSSH()
	if sandbox != nil {
		result = d.executeSandboxProcess(ctx, task, sandbox, command)
	} else {
		command = runtime.WithCodexShellCredentials(command)
		result = d.executeHostCommand(ctx, task, command, runtime.CommandEnvironment(command))
	}
	if result.status == domain.RunnerTaskSuccess && repositoryFallback {
		if err := runtime.VerifyGitPreparation(invocationGitHTTPContext(checkoutCtx, inv), workspace, invocationRepositoryContexts(inv)); err != nil {
			return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("Agent repository preparation failed validation: %v", err), recoveryState: runnerErrorRecoveryState(err)}, nil
		}
	}
	return finish(result)
}

func skippedRepositoryPreview() execResult {
	return execResult{status: domain.RunnerTaskSuccess, outputs: &domain.RunnerTaskOutputs{RepositoryPreview: domain.PreviewSkipped}}
}

func writeRunnerHumanContext(workspace, context string) error {
	path := filepath.Join(workspace, "human-context.md")
	context = strings.TrimSpace(context)
	if context == "" {
		return nil
	}
	return os.WriteFile(path, []byte("# 人工补充上下文\n\n"+context+"\n"), 0o644)
}

func collectRunnerInvocationArtifacts(workspace string, inv *domain.RunnerInvocation) map[string]string {
	if inv == nil {
		return nil
	}
	base := workspace
	if dir := safeRunnerRepoDir(inv.ArtifactDirectory); dir != "" {
		base = filepath.Join(workspace, dir)
	}
	artifacts := map[string]string{}
	for _, contract := range inv.Artifacts {
		if strings.TrimSpace(contract.Path) == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(contract.Path)))
		if err != nil || len(data) > maxArtifactUploadBytes {
			continue
		}
		artifacts[contract.Name] = string(data)
	}
	if len(artifacts) == 0 {
		return nil
	}
	return artifacts
}

// invocationRepositories returns the repositories an invocation carries:
// Repositories when set, otherwise the persisted legacy single Repository.
func invocationRepositories(inv *domain.RunnerInvocation) []domain.RunnerRepository {
	if inv == nil {
		return nil
	}
	if len(inv.Repositories) == 0 && inv.Repository != nil {
		return []domain.RunnerRepository{*inv.Repository}
	}
	return inv.Repositories
}

func invocationRepositoryContexts(inv *domain.RunnerInvocation) []domain.RepositoryContext {
	if inv == nil {
		return nil
	}
	repositories := invocationRepositories(inv)
	out := make([]domain.RepositoryContext, 0, len(repositories))
	for _, repository := range repositories {
		out = append(out, domain.RepositoryContext{
			RepositoryID:              repository.RepositoryID,
			Name:                      repository.Name,
			WorkspaceDir:              repository.Dir,
			CloneURL:                  repository.CloneURL,
			BaseBranch:                repository.Ref,
			ExplicitBaseBranch:        repository.ExplicitBaseBranch,
			WorkBranch:                repository.WorkBranch,
			RequireExistingWorkBranch: repository.RequireExistingWorkBranch,
			CreateNewWorkBranch:       repository.CreateNewWorkBranch,
		})
	}
	return out
}

func bindSandboxPrivateHome(workspace, driver, provider string, env map[string]string) (map[string]string, error) {
	home := filepath.Join(workspace, ".agentflow", "private-home", provider)
	tmp := filepath.Join(workspace, ".agentflow", "tmp", provider)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, fmt.Errorf("create sandbox private home: %w", err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return nil, fmt.Errorf("create sandbox private temp: %w", err)
	}
	if env == nil {
		env = map[string]string{}
	}
	if strings.EqualFold(driver, "docker") {
		env["HOME"] = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "private-home", provider))
		env["TMPDIR"] = filepath.ToSlash(filepath.Join("/workspace", ".agentflow", "tmp", provider))
	} else {
		env["HOME"] = home
		env["TMPDIR"] = tmp
	}
	switch provider {
	case "codex":
		if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
			return nil, err
		}
		env["CODEX_HOME"] = filepath.ToSlash(filepath.Join(env["HOME"], ".codex"))
	case "claude-code":
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
			return nil, err
		}
		env["CLAUDE_CONFIG_DIR"] = filepath.ToSlash(filepath.Join(env["HOME"], ".claude"))
	}
	return env, nil
}

// bindInvocationCredentials maps the closed credential bindings onto the
// task process. Local mode leaves the CLI login state untouched; personal
// mode injects only the selected provider's saved credential.
func bindInvocationCredentials(inv *domain.RunnerInvocation, bindings []runtime.CredentialBinding, argv []string, workspace string, docker bool) ([]string, map[string]string, error) {
	env := map[string]string{}
	personal := inv.CredentialSource == domain.RuntimeAuthPersonal
	for _, binding := range bindings {
		switch binding {
		case runtime.BindCodeBuddy:
			key := strings.TrimSpace(inv.CodeBuddyAPIKey)
			if key == "" {
				return nil, nil, errors.New("CodeBuddy 个人 API Key 未配置")
			}
			var err error
			argv, err = runtime.BindCodeBuddyCredential(argv, env, runtime.CodeBuddyCredential{
				APIKey: key, BaseURL: inv.CodeBuddyBaseURL, InternetEnvironment: inv.CodeBuddyInternetEnvironment,
			}, workspace, "", docker)
			if err != nil {
				return nil, nil, err
			}
		case runtime.BindCodex:
			if !personal {
				continue
			}
			key := strings.TrimSpace(inv.CodexAPIKey)
			if key == "" {
				return nil, nil, errors.New("Codex 个人 API Key 未配置")
			}
			env["CODEX_API_KEY"] = key
			withProvider, err := runtime.CodexUserProviderArgv(argv, inv.CodexBaseURL)
			if err != nil {
				return nil, nil, err
			}
			argv = withProvider
		case runtime.BindClaudeCode:
			if !personal {
				continue
			}
			if !runtime.BindClaudeCodeCredential(env, inv.ClaudeCodeAPIKey, inv.ClaudeCodeBaseURL) {
				return nil, nil, errors.New("Claude Code 个人 API Key 未配置")
			}
		case runtime.BindGit, runtime.BindMCP, runtime.BindAgentCLI:
			continue
		}
	}
	return argv, env, nil
}

// checkoutInvocationRepositories checks out every repository the invocation
// carries: each into its Dir under the task workspace. Empty Dir is only
// kept for persisted legacy invocations that already checked out at the
// workspace root. Later invocations and gates reuse the existing checkout
// (once per workspace).
func checkoutInvocationRepositories(ctx context.Context, workspace string, inv *domain.RunnerInvocation, refreshClean ...bool) error {
	repos := invocationRepositories(inv)
	if len(repos) < 2 || (len(refreshClean) > 0 && refreshClean[0]) {
		return checkoutRepositoryGroup(ctx, workspace, inv, refreshClean...)
	}
	return gitwork.PrepareCheckouts(ctx, workspace, invocationRepositoryContexts(inv), func(ctx context.Context, i int) error {
		one := *inv
		one.Repositories = repos[i : i+1 : i+1]
		return checkoutRepositoryGroup(ctx, workspace, &one)
	})
}

func checkoutRepositoryGroup(ctx context.Context, workspace string, inv *domain.RunnerInvocation, refreshClean ...bool) error {
	if inv == nil {
		return nil
	}
	ctx = gitwork.WithSSHKeys(ctx, inv.GitSSHKeys)
	ctx = invocationGitHTTPContext(ctx, inv)
	ctx = gitwork.WithWorkspaceCheckoutRoot(ctx, workspace)
	repos := invocationRepositories(inv)
	refresh := len(refreshClean) > 0 && refreshClean[0]
	for i := range repos {
		repo := repos[i]
		if strings.TrimSpace(repo.CloneURL) == "" {
			continue
		}
		target := workspace
		if dir := safeRunnerRepoDir(repo.Dir); dir != "" {
			target = filepath.Join(workspace, dir)
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("create repository directory %s: %w", dir, err)
			}
		}
		if err := prepareInvocationRepository(ctx, target, &repo, refresh, inv.GitUserName, inv.GitUserEmail); err != nil {
			return err
		}
	}
	return nil
}

func prepareInvocationRepository(ctx context.Context, target string, repo *domain.RunnerRepository, refresh bool, gitUserName, gitUserEmail string) error {
	unlock, err := lockRepositoryCheckout(ctx, target)
	if err != nil {
		return err
	}
	defer unlock()
	if err := checkoutRepositoryForPreparation(ctx, target, repo, refresh); err != nil {
		return err
	}
	if err := gitwork.RecordBaselineContext(ctx, target, repo.Ref); err != nil {
		return err
	}
	return configureRepositoryGitIdentity(ctx, target, gitUserName, gitUserEmail)
}

func configureRepositoryGitIdentity(ctx context.Context, workspace, name, email string) error {
	return gitwork.EnsureLocalIdentity(ctx, workspace, name, email)
}

func runnerTaskSandboxDriver(task domain.RunnerTask) string {
	if task.Sandbox == nil || strings.TrimSpace(task.Sandbox.Profile.Driver) == "" {
		return "local"
	}
	return strings.TrimSpace(task.Sandbox.Profile.Driver)
}

// safeRunnerRepoDir normalizes a repository workspace dir and rejects path
// traversal, absolute paths and the workspace root itself.
func safeRunnerRepoDir(dir string) string {
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(dir)))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return ""
	}
	return clean
}

// checkoutRepository clones the run's repository into the task workspace
// (once per workspace; later invocations and gates reuse the checkout). The
// token, when present, authenticates private HTTPS remotes.
func checkoutRepository(ctx context.Context, workspace string, repo *domain.RunnerRepository) error {
	unlock, err := lockRepositoryCheckout(ctx, workspace)
	if err != nil {
		return err
	}
	defer unlock()
	return checkoutRepositoryForPreparation(ctx, workspace, repo, false)
}

func cloneRepository(ctx context.Context, workspace string, repo *domain.RunnerRepository) error {
	if repo.RequireExistingWorkBranch && strings.TrimSpace(repo.WorkBranch) == "" {
		return fmt.Errorf("继续已有分支时必须指定工作分支")
	}
	if info, err := os.Stat(workspace); err != nil || !info.IsDir() {
		return fmt.Errorf("clone workspace is not a directory: %s", workspace)
	}
	url := strings.TrimSpace(repo.CloneURL)
	if err := gitwork.ValidateRemoteURL(url, true); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	// The clone's credential helper is scoped to the command. Origin keeps
	// the clean URL and the token never lands in .git/config.
	ref, workBranch := strings.TrimSpace(repo.Ref), strings.TrimSpace(repo.WorkBranch)
	options := gitwork.CloneOptions{Shallow: repo.ShallowClone}
	var args []string
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, "--", url, ".")
	watch := runnerCloneWatch(repo)
	// The platform cannot see this host's output yet; the operator can.
	ctx = procwatch.WithObserver(ctx, func(event procwatch.Event) { log.Printf("runner checkout: %s", event.Message) })
	gitCtx := repositoryGitContext(ctx, *repo)
	cached, err := cloneFromRepositoryCache(gitCtx, workspace, repo, options, watch)
	if err != nil {
		return err
	}
	if !cached {
		tail, err := gitwork.WatchClone(gitCtx, workspace, watch, options, args...)
		if err != nil {
			return fmt.Errorf("git clone %s: %w (%s)", domain.StripURLCredentials(repo.CloneURL), err, cloneOutput([]byte(tail), repo.GitToken))
		}
	}
	// The branch steps below keep the bound they always had.
	cloneCtx := gitCtx
	if watch.Timeout > 0 {
		var cancel context.CancelFunc
		cloneCtx, cancel = context.WithTimeout(cloneCtx, watch.Timeout)
		defer cancel()
	}
	if repo.ExplicitBaseBranch {
		if _, ok := gitwork.RevParse(cloneCtx, workspace, "refs/remotes/origin/"+ref); !ok {
			return fmt.Errorf("不存在远端基线分支 %q", ref)
		}
	}
	if repo.RequireExistingWorkBranch {
		return checkoutExistingRepositoryBranch(cloneCtx, workspace, repo)
	}
	if repo.CreateNewWorkBranch {
		return createNewRepositoryBranch(cloneCtx, workspace, repo)
	}
	if workBranch != "" && workBranch != ref {
		return checkoutGeneratedRepositoryBranch(cloneCtx, workspace, workBranch, options.Shallow)
	}
	return nil
}

func checkoutGeneratedRepositoryBranch(ctx context.Context, workspace, branch string, checkRemote bool) error {
	if checkRemote {
		if err := gitwork.TrackRemoteBranches(ctx, workspace); err != nil {
			return err
		}
	}
	remoteRef := "refs/remotes/origin/" + branch
	_, found := gitwork.RevParse(ctx, workspace, remoteRef)
	if checkRemote && !found {
		// A generated branch may already be published when a run rebuilds
		// its workspace. The shallow clone only loaded the base branch.
		if err := gitwork.FetchWorkBranchHistoryIfExists(ctx, workspace, branch); err != nil {
			return fmt.Errorf("fetch work branch %q: %w", branch, err)
		}
		_, found = gitwork.RevParse(ctx, workspace, remoteRef)
	}
	args := []string{"checkout", "--quiet", "-b", branch}
	if found {
		args = append(args, "--track", "origin/"+branch)
	}
	if _, err := gitwork.C(ctx, workspace, args...); err != nil {
		return fmt.Errorf("git checkout work branch %s: %w", branch, err)
	}
	return nil
}

func repositoryGitContext(ctx context.Context, repo domain.RunnerRepository) context.Context {
	if repo.UseSSH {
		return gitwork.WithSSHRemote(ctx, repo.CloneURL)
	}
	return gitwork.WithHTTPRemote(ctx, repo.CloneURL)
}

// checkoutExistingRepositoryBranch validates the remote head even when the
// run reuses a checkout. A normal tracking checkout may create a local ref;
// it never invents a remote branch or resets existing local work.
func checkoutExistingRepositoryBranch(ctx context.Context, workspace string, repo *domain.RunnerRepository) error {
	branch := strings.TrimSpace(repo.WorkBranch)
	if branch == "" {
		return fmt.Errorf("继续已有分支时必须指定工作分支")
	}
	repoCtx := repositoryGitContext(ctx, *repo)
	trackingRef := "refs/remotes/origin/" + branch
	if err := gitwork.FetchBranchHistory(repoCtx, workspace, branch, "--no-tags"); err != nil {
		return fmt.Errorf("无法读取已有远端分支 %s，请确认分支存在且有访问权限: %w", branch, err)
	}
	if _, ok := gitwork.RevParse(repoCtx, workspace, trackingRef); !ok {
		return fmt.Errorf("找不到已有远端分支 %s", branch)
	}
	if current, _ := gitwork.C(repoCtx, workspace, "branch", "--show-current"); strings.TrimSpace(current) == branch {
		return nil
	}
	args := []string{"checkout", "--quiet", branch}
	if _, ok := gitwork.RevParse(repoCtx, workspace, "refs/heads/"+branch); !ok {
		args = []string{"checkout", "--quiet", "-b", branch, "--track", "origin/" + branch}
	}
	if _, err := gitwork.C(repoCtx, workspace, args...); err != nil {
		return fmt.Errorf("检出已有工作分支 %s: %w", branch, err)
	}
	return nil
}

// createNewRepositoryBranch creates the caller-named branch on a fresh clone.
// The name must not exist remotely: the caller asked for a new branch, so a
// same-named head belongs to other work and must not be resumed silently.
func createNewRepositoryBranch(ctx context.Context, workspace string, repo *domain.RunnerRepository) error {
	branch := strings.TrimSpace(repo.WorkBranch)
	if branch == "" {
		return fmt.Errorf("新建分支时必须指定工作分支")
	}
	repoCtx := repositoryGitContext(ctx, *repo)
	if err := gitwork.RequireNewRemoteWorkBranch(repoCtx, workspace, branch); err != nil {
		return err
	}
	if err := gitwork.TrackRemoteBranches(repoCtx, workspace); err != nil {
		return err
	}
	if _, err := gitwork.C(ctx, workspace, "checkout", "--quiet", "-b", branch); err != nil {
		return fmt.Errorf("git create work branch %s: %w", branch, err)
	}
	return nil
}

// checkoutCreatedRepositoryBranch reuses a checkout that already created its
// named branch: only the local ref matters, because the remote copy is ours.
func checkoutCreatedRepositoryBranch(ctx context.Context, workspace string, repo *domain.RunnerRepository) error {
	branch := strings.TrimSpace(repo.WorkBranch)
	if branch == "" {
		return fmt.Errorf("新建分支时必须指定工作分支")
	}
	repoCtx := repositoryGitContext(ctx, *repo)
	if current, _ := gitwork.C(repoCtx, workspace, "branch", "--show-current"); strings.TrimSpace(current) == branch {
		return nil
	}
	if _, ok := gitwork.RevParse(repoCtx, workspace, "refs/heads/"+branch); ok {
		if _, err := gitwork.C(repoCtx, workspace, "checkout", "--quiet", branch); err != nil {
			return fmt.Errorf("检出工作分支 %s: %w", branch, err)
		}
		return nil
	}
	if err := gitwork.RequireNewRemoteWorkBranch(repoCtx, workspace, branch); err != nil {
		return err
	}
	if err := gitwork.TrackRemoteBranches(repoCtx, workspace); err != nil {
		return err
	}
	base := strings.TrimSpace(repo.Ref)
	if repo.ExplicitBaseBranch {
		if err := gitwork.CheckoutRemoteBase(repoCtx, workspace, base); err != nil {
			return err
		}
		base = "HEAD"
	} else if base == "" {
		base = "HEAD"
	} else if _, ok := gitwork.RevParse(repoCtx, workspace, "refs/remotes/origin/"+base); ok {
		base = "origin/" + base
	}
	if _, err := gitwork.C(ctx, workspace, "checkout", "--quiet", "-b", branch, base); err != nil {
		return fmt.Errorf("git create work branch %s: %w", branch, err)
	}
	return nil
}

// cloneOutput keeps a git failure short and strips the token before the text
// can be stored on the task or shown in the run timeline.
// runnerCloneWatch bounds a clone on the execution machine. The total keeps
// the runner's long-standing 10 minute default, because a task checkout has no
// other bound here; the stall window ends a hung transfer well before that.
func runnerCloneWatch(repo *domain.RunnerRepository) procwatch.Options {
	name := strings.TrimSpace(repo.Name)
	if name == "" {
		name = strings.TrimSuffix(path.Base(strings.TrimSpace(repo.CloneURL)), ".git")
	}
	return procwatch.Options{
		Stage: "clone", Label: "克隆仓库 " + name,
		Stall: procwatch.DurationEnv(gitwork.CloneStallEnv, 5*time.Minute), StallEnv: gitwork.CloneStallEnv,
		Timeout: procwatch.DurationEnv(gitwork.CloneTimeoutEnv, 10*time.Minute), TimeoutEnv: gitwork.CloneTimeoutEnv,
		Redact: func(line string) string { return gitwork.Redact(line, repo.GitToken) },
	}
}

func cloneOutput(out []byte, token string) string {
	detail := gitwork.Redact(strings.TrimSpace(string(out)), token)
	if len(detail) > 300 {
		detail = detail[len(detail)-300:]
	}
	return detail
}

// maxArtifactUploadBytes bounds one uploaded artifact; the complete endpoint
// enforces the same limit server-side.
const maxArtifactUploadBytes = 1 << 20

// resolveCommandPath turns a bare binary name into an absolute path so the
// spawn cannot accidentally resolve against the daemon's own directory.
func resolveCommandPath(argv []string) []string {
	if len(argv) == 0 || argv[0] == "" || strings.ContainsRune(argv[0], os.PathSeparator) {
		return argv
	}
	if resolved, err := exec.LookPath(argv[0]); err == nil {
		argv[0] = resolved
	}
	return argv
}

// executeMock serves the built-in mock provider: it echoes the prompt so the
// full register/claim/execute/complete loop works without a real Agent CLI.
func (d *Daemon) executeMock(ctx context.Context, task domain.RunnerTask) execResult {
	batcher := newEventBatcher(task, d.client)
	if err := d.client.StartTask(ctx, task.ID); err != nil {
		return execResult{status: domain.RunnerTaskFailed, errMsg: fmt.Sprintf("start: %v", err)}
	}
	batcher.addLine("stdout", "MOCK "+task.Prompt)
	batcher.flush(ctx)
	return execResult{status: domain.RunnerTaskSuccess, exitCode: 0, result: "MOCK " + task.Prompt}
}

func (d *Daemon) defaultWorkspace(taskID string) string {
	return filepath.Join(d.cfg.DefaultWorkspaceRoot, taskID)
}

// runnerVersion is reported at registration; it matches the module build.
var runnerVersion = domain.RunnerVersionMicrosandbox

// Version returns the runner build version reported at registration.
func Version() string { return runnerVersion }

// microsandbox lazily constructs and wires the prober so literal Daemon{}
// instances in tests remain safe. It never runs commands on construction.
func (d *Daemon) microsandbox() *microsandboxProber {
	d.msbInitMu.Lock()
	defer d.msbInitMu.Unlock()
	if d.msbProber == nil {
		p := newMicrosandboxProber()
		p.report = func(rep domain.MicrosandboxReport) {
			ctx, cancel := context.WithTimeout(context.Background(), microsandboxReportTimeout)
			defer cancel()
			if err := d.client.ReportMicrosandbox(ctx, d.client.sessionToken(), rep); err != nil {
				if errors.Is(err, ErrUnauthorized) {
					d.wakeHeartbeat() // existing heartbeat 401 path re-registers
				} else {
					log.Printf("microsandbox: report delivery failed; will retry via heartbeat/cycle")
				}
			}
		}
		p.SetOnlineSeq(d.msbOnlineSeq.Load())
		d.msbProber = p
	}
	return d.msbProber
}

func (d *Daemon) existingMicrosandbox() *microsandboxProber {
	d.msbInitMu.Lock()
	defer d.msbInitMu.Unlock()
	return d.msbProber
}
