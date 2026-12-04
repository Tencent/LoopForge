package runtime

import (
	"agentflow/internal/domain"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

type Manager struct {
	root       string
	slots      chan struct{}
	imageCache dockerImageCache

	// Cleanup may create locks for an existing legacy/checkpoint workspace,
	// but must not repopulate a lock namespace its owner is tearing down.
	lockNamespaceSeen atomic.Bool
	observedLockFiles sync.Map // lock filename -> struct{}
}

func NewManager(root string) *Manager { return NewManagerWithLimit(root, 8) }

func NewManagerWithLimit(root string, concurrency int) *Manager {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Manager{root: root, slots: make(chan struct{}, concurrency), imageCache: newDockerImageCache(root, "")}
}

// ConfigureDockerImageCache sets the platform's database identity before use.
// Installations sharing a workspace path and Docker daemon may use different
// database catalogs, so they need independent cache tags.
func (m *Manager) ConfigureDockerImageCache(database string) {
	m.imageCache = newDockerImageCache(m.root, database)
}

func (m *Manager) Root() string {
	if m == nil {
		return ""
	}
	return m.root
}

// RunWorkspace returns the host path reserved for a run. It does not create
// the directory; callers must still check whether the run has materialized it.
func (m *Manager) RunWorkspace(runID string) string {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return ""
	}
	return filepath.Join(m.root, safeID(runID))
}

func (m *Manager) Create(ctx context.Context, runID, nodeID string, profile domain.SandboxProfile) (Sandbox, error) {
	id := safeID(runID + "-" + nodeID)
	return m.open(ctx, id, id, profile, true, true, SandboxRequirements{}, RunCredentials{}, SandboxResources{})
}

// AcquirePersistent reuses a run/issue workspace across LOOP nodes. An existing
// git checkout is kept so later nodes continue the same branch.
func (m *Manager) AcquirePersistent(ctx context.Context, persistID string, profile domain.SandboxProfile) (Sandbox, error) {
	id := "persist-" + safeID(persistID)
	return m.open(ctx, id, id, profile, false, false, SandboxRequirements{}, RunCredentials{}, SandboxResources{})
}

// AcquireRun opens or reconstructs the one sandbox/workspace owned by a
// workflow run. Requirements must be aggregated across all workflow providers
// before this call so Docker mounts cannot depend on whichever node runs first.
func (m *Manager) AcquireRun(ctx context.Context, runID string, profile domain.SandboxProfile, requirements SandboxRequirements, credentials RunCredentials, resources SandboxResources) (Sandbox, error) {
	return m.AcquireRunIn(ctx, runID, runID, profile, requirements, credentials, resources)
}

// AcquireRunIn opens the sandbox of runID on the workspace of workspaceRunID.
// A child LOOP keeps its own sandbox (lock, container, environment install)
// but works in the checkout of the run that owns the workspace.
func (m *Manager) AcquireRunIn(ctx context.Context, runID, workspaceRunID string, profile domain.SandboxProfile, requirements SandboxRequirements, credentials RunCredentials, resources SandboxResources) (Sandbox, error) {
	if strings.TrimSpace(workspaceRunID) == "" {
		workspaceRunID = runID
	}
	return m.open(ctx, safeID(runID), safeID(workspaceRunID), profile, false, false, requirements, credentials, resources)
}

func (m *Manager) open(ctx context.Context, id, dir string, profile domain.SandboxProfile, wipe, ephemeral bool, requirements SandboxRequirements, credentials RunCredentials, resources SandboxResources) (Sandbox, error) {
	lock, err := m.acquireLock(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("sandbox lock: %w", err)
	}
	// Parent and child LOOPs may share a checkout. A shared usage flock
	// protects that directory without serializing their concurrent execution.
	useLock, err := m.acquireWorkspaceUse(ctx, dir)
	if err != nil {
		_ = unlockFile(lock)
		return nil, fmt.Errorf("workspace usage lock: %w", err)
	}
	fail := func(err error) (Sandbox, error) {
		_ = unlockFile(useLock)
		_ = unlockFile(lock)
		return nil, err
	}
	if profile.Driver, err = domain.ResolveSandboxDriver(profile.Driver, goruntime.GOOS); err != nil {
		return fail(err)
	}
	workspace := filepath.Join(m.root, dir)
	if wipe {
		if err := RemoveWorkspaceTree(workspace); err != nil {
			return fail(fmt.Errorf("clean sandbox workspace: %w", err))
		}
	}
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		return fail(err)
	}
	if !ephemeral && profile.DependencyCache && profile.SupportsDependencyCache() {
		requirements.dependencyCacheRoot = m.dependencyCacheRoot(dir)
	}
	sandbox, err := createDriverSandbox(ctx, "sandbox", id, workspace, profile, requirements, resources.Dockerfile)
	if err != nil {
		return fail(err)
	}
	if docker, ok := sandbox.(*dockerSandbox); ok {
		docker.imageCache = m.imageCache
	}
	return &managedSandbox{Sandbox: sandbox, slots: m.slots, lock: lock, useLock: useLock, ephemeral: ephemeral, workspace: workspace, credentials: credentials}, nil
}

// DestroyRun deletes the host workspace for a finished LOOP run: the persistent
// git checkout and any per-node directories. Artifacts must already be in the
// store before calling this.
func (m *Manager) DestroyRun(runID string) error {
	return m.removeRunWorkspace(runID, false)
}

// RecycleRun removes a checkpointed workspace while keeping its local
// package downloads available for a later restore on this host.
func (m *Manager) RecycleRun(runID string) error {
	return m.removeRunWorkspace(runID, true)
}

func (m *Manager) removeRunWorkspace(runID string, retainDependencyCache bool) error {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return nil
	}
	id := safeID(runID)
	if id == "" {
		return nil
	}
	// Removing the directory alone leaves the container running against a bind
	// that no longer exists. Keep both locks through Docker teardown: retry or
	// a child LOOP may have acquired this checkout since cleanup was requested.
	release, held, err := m.tryHoldSandboxLocks(id)
	if err != nil {
		return err
	}
	if held {
		useRelease, useHeld, useErr := m.tryHoldWorkspaceUse(id)
		if useErr != nil {
			release()
			return useErr
		}
		if useHeld {
			removeDockerSandbox(context.Background(), dockerContainerName(id), tempDockerImageName(id))
			useRelease()
		}
		release()
	}
	_, err = m.removeMatching(func(name string) bool {
		return name == id || strings.HasPrefix(name, id+"-") || name == "persist-"+id || strings.HasPrefix(name, "persist-"+id+"-")
	})
	if err == nil {
		// A new owner takes run EX before workspace-use SH. Acquire the same
		// lock pair, in that order, or cache finalization can race its startup.
		// Child LOOPs hold workspace-use SH even without the parent's run lock.
		cacheRelease, cacheHeld, lockErr := m.tryHoldSandboxLocks(id)
		if lockErr != nil {
			return lockErr
		}
		if cacheHeld {
			useRelease, useHeld, useErr := m.tryHoldWorkspaceUse(id)
			if useErr != nil {
				cacheRelease()
				return useErr
			}
			if useHeld {
				func() {
					defer cacheRelease()
					defer useRelease()
					if retainDependencyCache {
						_ = touchDependencyCacheRoot(m.dependencyCacheRoot(id))
					} else if cacheErr := removeDependencyCacheRoot(m.dependencyCacheRoot(id)); cacheErr != nil {
						log.Printf("remove dependency cache for %s: %v", id, cacheErr)
					}
				}()
			} else {
				cacheRelease()
			}
		}
	}
	return err
}

// DiscardRunContainer drops a run's sandbox container and image but keeps its
// workspace. A rerun needs the existing git checkout; it does not need the
// writable layer the previous attempt filled with installs and caches.
func (m *Manager) DiscardRunContainer(ctx context.Context, runID string) {
	m.discardRunContainerIfIdle(ctx, safeID(runID))
}

// DiscardIdleRunContainer retains the run and shared workspace usage locks
// across Docker teardown. A worker may acquire either lock after the idle
// candidate list was built, so both must be checked again at deletion time.
func (m *Manager) DiscardIdleRunContainer(ctx context.Context, runID string) bool {
	return m.discardRunContainerIfIdle(ctx, safeID(runID))
}

func (m *Manager) discardRunContainerIfIdle(ctx context.Context, id string) bool {
	if m == nil || strings.TrimSpace(m.root) == "" || id == "" || ctx.Err() != nil {
		return false
	}
	release, held, err := m.tryHoldSandboxLocks(id)
	if err != nil || !held {
		return false
	}
	defer release()
	useRelease, useHeld, err := m.tryHoldWorkspaceUse(id)
	if err != nil || !useHeld {
		return false
	}
	defer useRelease()
	removeDockerSandbox(ctx, dockerContainerName(id), tempDockerImageName(id))
	return true
}

// RunsWithIdleDockerSandbox narrows runIDs to those that still have a sandbox
// container on this host and whose workspace no process currently holds open.
func (m *Manager) RunsWithIdleDockerSandbox(ctx context.Context, runIDs []string) ([]string, error) {
	if m == nil || strings.TrimSpace(m.root) == "" || len(runIDs) == 0 {
		return nil, nil
	}
	found, err := dockerSandboxesUnder(ctx, m.root)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	workspaces := make(map[string]struct{}, len(found))
	for _, workspace := range found {
		workspaces[workspace] = struct{}{}
	}
	var out []string
	for _, runID := range runIDs {
		id := safeID(runID)
		if id == "" {
			continue
		}
		// A child LOOP's container is named after the child but binds the
		// workspace of the run owning the checkout; its lock is the child's.
		if _, ok := found[dockerContainerName(id)]; ok {
			if !m.workspaceInUse(id) {
				out = append(out, runID)
			}
			continue
		}
		for _, workspace := range []string{id, "persist-" + id} {
			if _, ok := workspaces[workspace]; ok && !m.workspaceInUse(workspace) {
				out = append(out, runID)
				break
			}
		}
	}
	return out, nil
}

// Workspace usage is independent of the per-run execution lock: parent and
// child LOOPs must be able to share the same checkout concurrently, but a
// directory sweep needs exclusive access to that checkout.
func (m *Manager) openWorkspaceUseLock(dir string) (*os.File, error) {
	id := safeID(dir)
	if id == "" {
		return nil, fmt.Errorf("workspace usage lock: missing workspace identity")
	}
	if err := os.MkdirAll(filepath.Join(m.root, sandboxLockDir), 0o700); err != nil {
		return nil, err
	}
	m.lockNamespaceSeen.Store(true)
	name := ".workspace-use-" + id + ".lock"
	f, err := os.OpenFile(filepath.Join(m.root, sandboxLockDir, name), os.O_CREATE|os.O_RDWR, 0o600)
	if err == nil {
		m.observedLockFiles.Store(name, struct{}{})
	}
	return f, err
}

func (m *Manager) acquireWorkspaceUse(ctx context.Context, dir string) (*os.File, error) {
	f, err := m.openWorkspaceUseLock(dir)
	if err != nil {
		return nil, err
	}
	if err := flock(ctx, f, syscall.LOCK_SH); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// cleanupTargetExists checks whether an unknown lock is needed for actual
// workspace/cache data. A sandbox may use another run's checkout, so any
// target in the lock set is sufficient, not necessarily every lock identity.
func cleanupTargetExists(root *os.Root, names []string) (bool, error) {
	for _, id := range names {
		id = safeID(id)
		if id == "" {
			continue
		}
		for _, target := range []string{id, filepath.Join(dependencyCacheDirectory, id)} {
			info, err := root.Lstat(target)
			if err == nil && info.IsDir() {
				return true, nil
			}
			if err != nil && !os.IsNotExist(err) {
				return false, err
			}
		}
	}
	return false, nil
}

// openCleanupLockRoot pins both the existing workspace root and the lock
// directory. Legacy/checkpoint workspaces still need missing flocks; however,
// late cleanup must not recreate a directory already swept by the owner.
// A Docker inventory supplies independent evidence for stale containers.
func (m *Manager) openCleanupLockRoot(knownContainer bool, names ...string) (*os.Root, bool, error) {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return nil, false, nil
	}
	root, err := os.OpenRoot(m.root)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer root.Close()
	canCreate := knownContainer
	if !canCreate {
		canCreate, err = cleanupTargetExists(root, names)
		if err != nil {
			return nil, false, err
		}
	}
	locks, err := root.OpenRoot(sandboxLockDir)
	if os.IsNotExist(err) {
		// Never resurrect an observed namespace after its owner unlinks it.
		// Only the first legacy cleanup or active acquisition may initialize it.
		if !canCreate || m.lockNamespaceSeen.Load() {
			return nil, false, nil
		}
		if err := root.Mkdir(sandboxLockDir, 0o700); err != nil && !os.IsExist(err) {
			if os.IsNotExist(err) {
				return nil, false, nil
			}
			return nil, false, err
		}
		locks, err = root.OpenRoot(sandboxLockDir)
	}
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	m.lockNamespaceSeen.Store(true)
	return locks, canCreate, nil
}

// openCleanupLock only creates an unknown identity when there is evidence of
// reclaimable data. A vanished previously observed lock signals teardown;
// recreating it could also split another process's flock across two inodes.
func (m *Manager) openCleanupLock(locks *os.Root, name string, canCreate bool) (*os.File, error) {
	f, err := locks.OpenFile(name, os.O_RDWR, 0)
	if os.IsNotExist(err) && canCreate {
		if _, observed := m.observedLockFiles.Load(name); !observed {
			f, err = locks.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
		}
	}
	if err == nil {
		m.observedLockFiles.Store(name, struct{}{})
	}
	return f, err
}

func (m *Manager) tryHoldWorkspaceUse(dir string) (release func(), held bool, err error) {
	return m.tryHoldWorkspaceUseForTarget(dir, false)
}

func (m *Manager) tryHoldWorkspaceUseForTarget(dir string, knownContainer bool) (release func(), held bool, err error) {
	id := safeID(dir)
	if id == "" {
		return nil, false, fmt.Errorf("workspace usage lock: missing workspace identity")
	}
	locks, canCreate, err := m.openCleanupLockRoot(knownContainer, id)
	if err != nil || locks == nil {
		return nil, false, err
	}
	defer locks.Close()
	f, err := m.openCleanupLock(locks, ".workspace-use-"+id+".lock", canCreate)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { _ = unlockFile(f) }, true, nil
}

// tryHoldSandboxLocks acquires all same-host flock namespaces without waiting.
// Cleanup must keep these locks while deleting; checking workspaceInUse first
// would leave a window in which a fresh run could start in the same container.
// Sorting the keys prevents reverse-order deadlocks between parent/child runs.
func (m *Manager) tryHoldSandboxLocks(names ...string) (release func(), held bool, err error) {
	return m.tryHoldSandboxLocksForTarget(false, names...)
}

func (m *Manager) tryHoldSandboxLocksForTarget(knownContainer bool, names ...string) (release func(), held bool, err error) {
	unique := map[string]struct{}{}
	for _, name := range names {
		id := safeID(name)
		if id != "" {
			unique[id] = struct{}{}
		}
	}
	ids := make([]string, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil, false, fmt.Errorf("sandbox cleanup: missing lock identity")
	}
	locks, canCreate, err := m.openCleanupLockRoot(knownContainer, ids...)
	if err != nil || locks == nil {
		return nil, false, err
	}
	defer locks.Close()
	var files []*os.File
	release = func() {
		for i := len(files) - 1; i >= 0; i-- {
			_ = unlockFile(files[i])
		}
	}
	for _, id := range ids {
		f, err := m.openCleanupLock(locks, id+".lock", canCreate)
		if os.IsNotExist(err) {
			release()
			return nil, false, nil
		}
		if err != nil {
			release()
			return nil, false, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			release()
			if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
				return nil, false, nil
			}
			return nil, false, err
		}
		files = append(files, f)
	}
	return release, true, nil
}

// ReclaimDockerSandboxes removes sandbox containers left behind by runs that no
// longer own a workspace. It reads the live set from Docker instead of from an
// in-process map, which is the only way to reach containers inherited from an
// earlier process: a deploy restart drops every sandbox handle while the
// containers keep running.
func (m *Manager) ReclaimDockerSandboxes(ctx context.Context, liveRunIDs []string) (int, error) {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return 0, nil
	}
	found, err := dockerSandboxesUnder(ctx, m.root)
	if err != nil || len(found) == 0 {
		return 0, err
	}
	var removed int
	for container, workspace := range staleSandboxContainers(found, liveRunIDs) {
		// Child LOOP containers are named for the child but mount the parent
		// workspace. Both locks must stay held through docker rm -f: a probe
		// followed by unlock would let a new owner start before the delete.
		if !strings.HasPrefix(container, dockerSandboxPrefix) {
			continue
		}
		sandboxID := strings.TrimPrefix(container, dockerSandboxPrefix)
		release, held, err := m.tryHoldSandboxLocksForTarget(true, sandboxID, workspace)
		if err != nil {
			return removed, err
		}
		if !held {
			continue
		}
		useRelease, useHeld, err := m.tryHoldWorkspaceUseForTarget(workspace, true)
		if err != nil {
			release()
			return removed, err
		}
		if !useHeld {
			release()
			continue
		}
		func() {
			defer release()
			defer useRelease()
			removeDockerSandbox(ctx, container, tempDockerImageName(sandboxID))
		}()
		removed++
	}
	return removed, nil
}

// DockerImageCached reports whether the manager can start from a local tag.
func (m *Manager) DockerImageCached(ctx context.Context, dockerfile domain.DockerfileDefinition) bool {
	return m != nil && m.imageCache.isCached(ctx, dockerfile)
}

// ReclaimCachedDockerImages drops this manager's unused cache tags.
func (m *Manager) ReclaimCachedDockerImages(ctx context.Context, dockerfiles []domain.DockerfileDefinition) (int, error) {
	if m == nil || m.imageCache.prefix == "" || !dockerAvailable() {
		return 0, nil
	}
	keep := make(map[string]struct{}, len(dockerfiles))
	for _, dockerfile := range dockerfiles {
		if strings.TrimSpace(dockerfile.Content) == "" {
			continue
		}
		keep[m.imageCache.prefix+dockerImageDigest(effectiveIsolatedDockerfile(dockerfile))] = struct{}{}
	}
	return m.imageCache.reclaim(ctx, keep)
}

// staleSandboxContainers narrows container -> workspace pairs to those whose
// workspace no longer belongs to a run that is allowed to keep one.
func staleSandboxContainers(found map[string]string, liveRunIDs []string) map[string]string {
	keep := make(map[string]struct{}, len(liveRunIDs)*2)
	for _, runID := range liveRunIDs {
		if id := safeID(runID); id != "" {
			keep[id] = struct{}{}
			keep["persist-"+id] = struct{}{}
		}
	}
	stale := map[string]string{}
	for container, workspace := range found {
		if _, live := keep[workspace]; !live {
			stale[container] = workspace
		}
	}
	return stale
}

// ReclaimExcept deletes workspaces that do not belong to the given live run IDs.
// Waiting/running checkouts are kept so an approval or resume can continue.
func (m *Manager) ReclaimExcept(liveRunIDs []string) (int, error) {
	if m == nil || strings.TrimSpace(m.root) == "" {
		return 0, nil
	}
	keep := make(map[string]struct{}, len(liveRunIDs)*2)
	for _, runID := range liveRunIDs {
		id := safeID(runID)
		if id == "" {
			continue
		}
		keep[id] = struct{}{}
		keep["persist-"+id] = struct{}{}
	}
	return m.removeMatching(func(name string) bool {
		for prefix := range keep {
			if name == prefix || strings.HasPrefix(name, prefix+"-") {
				return false
			}
		}
		return true
	})
}

func (m *Manager) removeMatching(match func(name string) bool) (int, error) {
	return m.removeMatchingWith(match, RemoveWorkspaceTree)
}

// removeMatchingWith keeps a workspace lock across the real filesystem
// mutation; the callback also permits a deterministic cross-process lock test.
func (m *Manager) removeMatchingWith(match func(name string) bool, remove func(string) error) (int, error) {
	root, err := filepath.Abs(m.root)
	if err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	var first error
	var removed int
	for _, entry := range entries {
		name := entry.Name()
		if name == sandboxLockDir || strings.HasPrefix(name, ".") {
			continue
		}
		if !match(name) {
			continue
		}
		dir := filepath.Join(root, name)
		rel, relErr := filepath.Rel(root, dir)
		if relErr != nil || rel == "." || strings.HasPrefix(rel, "..") {
			continue
		}
		// A live Exec has this directory as cwd. Keep the flock while
		// removing it, so a new owner cannot start during the filesystem sweep.
		release, held, err := m.tryHoldSandboxLocks(name)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if !held {
			continue
		}
		useRelease, useHeld, err := m.tryHoldWorkspaceUse(name)
		if err != nil {
			release()
			if first == nil {
				first = err
			}
			continue
		}
		if !useHeld {
			release()
			continue
		}
		err = func() error {
			defer release()
			defer useRelease()
			return remove(dir)
		}()
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		removed++
	}
	return removed, first
}

type managedSandbox struct {
	Sandbox
	once          sync.Once
	slots         chan struct{}
	lock          *os.File
	useLock       *os.File
	ephemeral     bool
	workspace     string
	credentials   RunCredentials
	execMu        sync.Mutex
	credentialsMu sync.RWMutex
}

// Unwrap returns the underlying driver sandbox so wrappers remain transparent
// to runtime helpers such as browser provisioning and conversation CLI setup.
func (s *managedSandbox) Unwrap() Sandbox {
	if s == nil {
		return nil
	}
	return s.Sandbox
}

func (s *managedSandbox) Driver() string {
	if value, ok := s.Sandbox.(interface{ Driver() string }); ok {
		return value.Driver()
	}
	return ""
}

type isolationEnvSource interface {
	IsolationEnv() map[string]string
}

func sandboxIsolationEnv(sb Sandbox) map[string]string {
	if src, ok := sb.(isolationEnvSource); ok {
		return src.IsolationEnv()
	}
	return nil
}

func (s *managedSandbox) IsolationEnv() map[string]string {
	if src, ok := s.Sandbox.(isolationEnvSource); ok {
		return src.IsolationEnv()
	}
	return nil
}

func (s *processSandbox) IsolationEnv() map[string]string { return s.profile.Environment }

func (s *localSandbox) IsolationEnv() map[string]string { return s.environment }

func (s *dockerSandbox) IsolationEnv() map[string]string { return s.profile.Environment }

func (s *managedSandbox) Close(ctx context.Context) error {
	var err error
	s.once.Do(func() {
		err = s.Sandbox.Close(ctx)
		if s.ephemeral && s.workspace != "" {
			_ = RemoveWorkspaceTree(s.workspace)
		}
		_ = unlockFile(s.useLock)
		_ = unlockFile(s.lock)
	})
	return err
}

// Detach drops the workspace flock without docker rm. Deploy drain parks the
// run so the next worker can reuse the same bind-mounted container.
func (s *managedSandbox) Detach() error {
	s.once.Do(func() {
		_ = unlockFile(s.useLock)
		_ = unlockFile(s.lock)
	})
	return nil
}

func (s *managedSandbox) Recreate(ctx context.Context) error {
	if rec, ok := s.Sandbox.(interface{ Recreate(context.Context) error }); ok {
		return rec.Recreate(ctx)
	}
	return nil
}

func (s *managedSandbox) BindWorkspace(ctx context.Context) error {
	if bind, ok := s.Sandbox.(interface{ BindWorkspace(context.Context) error }); ok {
		return bind.BindWorkspace(ctx)
	}
	return s.Recreate(ctx)
}

// SetCredentials replaces the token snapshot used by later Exec calls.
// The workspace and container stay as they are.
func (s *managedSandbox) SetCredentials(credentials RunCredentials) {
	s.credentialsMu.Lock()
	defer s.credentialsMu.Unlock()
	s.credentials = credentials
}

// CredentialSnapshot returns the current credential snapshot. Read-only use:
// preparation code validating a node's declared credentials up front.
func (s *managedSandbox) CredentialSnapshot() RunCredentials {
	s.credentialsMu.RLock()
	defer s.credentialsMu.RUnlock()
	return s.credentials
}

// sandboxCredentialSnapshot lets runtime preparation code read a sandbox's
// credentials without widening the public Sandbox interface.
type sandboxCredentialSnapshot interface{ CredentialSnapshot() RunCredentials }

func (s *managedSandbox) Exec(ctx context.Context, command CommandSpec, sink EventSink) (string, error) {
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-s.slots }()
	s.credentialsMu.RLock()
	credentials := s.credentials
	s.credentialsMu.RUnlock()
	command, closeGit, err := prepareRunGitBinding(ctx, s.Sandbox, command, credentials)
	if err != nil {
		return "", err
	}
	defer closeGit()
	if credentials.GitHTTPCredentials != nil {
		credentials.GitHTTPHosts = runGitHosts(credentials)
	}
	// Binding refreshes workspace config and prepares Runner helpers before
	// parallel branches execute their commands.
	s.execMu.Lock()
	bound, err := bindCommand(ctx, s.Sandbox, s.workspace, command, credentials)
	s.execMu.Unlock()
	if err != nil {
		return "", err
	}
	cleanup, err := bindCommandGitSSH(ctx, s.Sandbox, s.workspace, &bound, credentials)
	if err != nil {
		return "", err
	}
	defer cleanup()
	defer scrubRunGitCredentials(ctx, s.Sandbox, s.workspace, bound, credentials)
	out, err := s.Sandbox.Exec(ctx, bound, runGitEventSink(sink, credentials))
	return redactRunGitSecrets(out, credentials), err
}

// createDriverSandbox builds the sandbox for profile.Driver. kind only names
// the caller in the unsupported-driver error.
func createDriverSandbox(ctx context.Context, kind, id, workspace string, profile domain.SandboxProfile, requirements SandboxRequirements, dockerfile domain.DockerfileDefinition) (Sandbox, error) {
	switch strings.TrimSpace(profile.Driver) {
	case "", "local":
		return &localSandbox{id: id, workspace: workspace, environment: profile.Environment}, nil
	case "seatbelt":
		return createSeatbelt(id, workspace, profile, requirements)
	case "bwrap":
		return createBwrap(id, workspace, profile, requirements)
	case "docker":
		return createDocker(ctx, id, workspace, profile, requirements, dockerfile)
	default:
		return nil, fmt.Errorf("unsupported %s driver %q", kind, profile.Driver)
	}
}
