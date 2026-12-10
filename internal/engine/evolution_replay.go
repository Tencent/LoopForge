package engine

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/procwatch"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// ValidateEvolutionReplay fails closed for workflows whose external effects
// cannot yet be isolated. Check the current definition, not just the historic
// snapshot: an operator may have added a script or delivery step since then.
func (e *Engine) ValidateEvolutionReplay(source domain.Run) error {
	wf, ok := e.repo.Workflow(source.WorkflowID)
	if !ok {
		return fmt.Errorf("workflow not found")
	}
	return e.validateEvolutionReplayDefinition(wf, source.RepositoryContexts(), source.ExecutionContext)
}

func (e *Engine) validateEvolutionReplayDefinition(wf domain.WorkflowDefinition, repositories []domain.RepositoryContext, execCtx ...domain.TelemetryContext) error {
	hasRepos := len(normalizeRepositories(repositories)) > 0
	isRemoteRunner := len(execCtx) > 0 && strings.EqualFold(strings.TrimSpace(execCtx[0].ExecutionMode), domain.ExecutionModeRunner)
	if hasRepos && isRemoteRunner {
		return fmt.Errorf("绑定代码仓库的进化回放仅支持云端沙箱离线快照执行，远程执行机器暂不支持")
	}
	for _, node := range wf.Nodes {
		if len(node.CredentialEnv) > 0 {
			return fmt.Errorf("进化回放不允许节点「%s」使用外部凭据", node.ID)
		}
		if node.Type == "approval" {
			continue
		}
		if node.Type != "agent" && node.Type != "" {
			return fmt.Errorf("进化回放暂不支持节点「%s」的 %s 类型（脚本、命令和子 LOOP 不在首版范围内）", node.ID, node.Type)
		}
		agent, ok := workflowAgent(e.repo, wf, node.AgentID)
		if !ok {
			return fmt.Errorf("agent %q not found", node.AgentID)
		}
		if len(agent.Hooks) > 0 {
			return fmt.Errorf("进化回放暂不支持角色「%s」的生命周期脚本", agent.ID)
		}
		for _, gate := range agent.Verification {
			if strings.EqualFold(gate.Mode, domain.VerificationModeMR) {
				return fmt.Errorf("进化回放暂不支持角色「%s」的 MR 验证", agent.ID)
			}
			if isCommandVerificationGate(gate) {
				if isRemoteRunner || !e.workflowSupportsIsolatedCommandGate(wf) {
					return fmt.Errorf("进化回放仅允许在云端非特权 Docker 沙箱中执行角色「%s」的命令验收门禁（回放时门禁命令会在 --network none 断网容器内隔离执行）", agent.ID)
				}
			}
		}
	}
	return nil
}

func isCommandVerificationGate(gate domain.VerificationGate) bool {
	mode := strings.ToLower(strings.TrimSpace(gate.Mode))
	if mode == "command" {
		return true
	}
	if mode == "" {
		for _, cmd := range gate.Commands {
			if strings.TrimSpace(cmd) != "" {
				return true
			}
		}
	}
	return false
}

func (e *Engine) workflowSupportsIsolatedCommandGate(wf domain.WorkflowDefinition) bool {
	if wf.SandboxSnapshot != nil {
		return wf.SandboxSnapshot.Profile.SupportsIsolatedCommandGate()
	}
	id := strings.TrimSpace(wf.SandboxProfileID)
	if id == "" {
		id = repo.DefaultSandboxProfileID
	}
	if e == nil || e.repo == nil {
		return false
	}
	profile, ok := e.repo.WorkflowSandbox(id)
	if !ok {
		return false
	}
	return profile.SupportsIsolatedCommandGate()
}

// Evolution replay runs execute a historical input with candidate asset
// bodies injected. The catalog is never touched: overrides live on the replay
// row and apply only while this run (and its child SOPs) resolves assets.

// StartEvolutionReplay replays source's workflow from the nodes the candidate
// shapes. Every node that is neither a start node nor downstream of one, and
// that succeeded in the source run, is seeded as succeeded with the source
// outputs and artifacts; the engine mounts and restores those artifacts as
// usual, so the start nodes see the same inputs the source run produced and
// upstream randomness, human gates and tokens are not replayed. It returns the
// reused node ids (empty for a full replay).
func (e *Engine) StartEvolutionReplay(source domain.Run, repositories []domain.RepositoryContext, exec domain.TelemetryContext, startNodes map[string]bool) (domain.Run, []string, error) {
	if err := e.ValidateEvolutionReplay(source); err != nil {
		return domain.Run{}, nil, err
	}
	// The replay API always creates a replay, even if its caller omitted the
	// marker. Otherwise it could acquire business credentials and notifications.
	exec.Purpose = domain.RunPurposeEvolutionReplay
	if exec.Language == "" {
		exec.Language = source.ExecutionContext.Language
	}
	repositories = sanitizeReplayRepositories(repositories, exec.EvolutionReplayID)
	if len(repositories) > 0 && strings.TrimSpace(exec.ExecutionMode) == "" && !exec.ExecutionPinned && !e.cloudPoolRequired(exec.ProjectID) {
		// Control-plane cloud sandboxes perform credential-stripped offline
		// repository snapshots; pin cloud execution so users with a default
		// remote CLI runner can still replay repository-bound workflows safely.
		exec.ExecutionMode = domain.ExecutionModeCloud
		exec.ExecutionPinned = true
	}
	wf, ok := e.repo.Workflow(source.WorkflowID)
	if !ok {
		return domain.Run{}, nil, fmt.Errorf("workflow not found")
	}
	reuse := replayReusableNodes(wf, source, startNodes, len(repositories) > 0)
	var seed func(*domain.Run)
	if len(reuse) > 0 {
		seed = func(r *domain.Run) {
			if names := seedReplayFromSource(r, source, reuse); len(names) > 0 {
				e.event(r, "", "evolution.replay.reused", "进化回放沿用原运行 "+source.ID+" 中「"+strings.Join(names, "、")+"」的产出，从受影响的节点开始执行")
			}
		}
	}
	run, err := e.startWorkflowDefinitionSeeded(context.Background(), wf, source.Input, repositories, exec, false, seed)
	if err != nil {
		return domain.Run{}, nil, err
	}
	return run, sortedKeys(reuse), nil
}

// replayReusableNodes picks the nodes a replay may take from the source run.
// It returns nil (full replay) when no start node is in the workflow, or when
// a skipped node changed repository code: a fresh checkout would not have
// those changes and the start node would review or build on a different tree.
func replayReusableNodes(wf domain.WorkflowDefinition, source domain.Run, startNodes map[string]bool, hasRepositories bool) map[string]bool {
	affected := map[string]bool{}
	for _, node := range wf.Nodes {
		if startNodes[node.ID] {
			affected[node.ID] = true
			for id := range descendants(wf, node.ID) {
				affected[id] = true
			}
		}
	}
	if len(affected) == 0 {
		return nil
	}
	reuse := map[string]bool{}
	for _, node := range wf.Nodes {
		if affected[node.ID] {
			continue
		}
		if src := source.Nodes[node.ID]; src != nil && src.Status == "succeeded" {
			reuse[node.ID] = true
		}
	}
	if len(reuse) == 0 {
		return nil
	}
	if hasRepositories {
		for _, a := range source.Artifacts {
			if reuse[a.NodeID] && a.Name == "repository-patch" && strings.TrimSpace(a.Content) != "" {
				return nil
			}
		}
	}
	return reuse
}

// seedReplayFromSource marks reused nodes succeeded with the source outputs
// and copies their artifacts; it returns the reused node names in order.
func seedReplayFromSource(r *domain.Run, source domain.Run, reuse map[string]bool) []string {
	now := time.Now().UTC()
	names := []string{}
	for _, node := range r.WorkflowSnapshot.Nodes {
		src := source.Nodes[node.ID]
		if !reuse[node.ID] || src == nil || r.Nodes[node.ID] == nil {
			continue
		}
		seeded := &domain.NodeRun{
			NodeID: node.ID, Status: "succeeded", Attempt: max(src.Attempt, 1),
			Output: src.Output, Provider: src.Provider, Model: src.Model,
			Activity:  "沿用原运行 " + source.ID + " 的产出",
			StartedAt: now, FinishedAt: now,
		}
		if src.GateResult != nil {
			gate := *src.GateResult
			seeded.GateResult = &gate
		}
		r.Nodes[node.ID] = seeded
		names = append(names, firstNonEmptyString(node.Name, node.ID))
	}
	for _, a := range source.Artifacts {
		if !reuse[a.NodeID] || r.Nodes[a.NodeID] == nil || r.Nodes[a.NodeID].Status != "succeeded" {
			continue
		}
		cloned := newArtifact(r.ID, a.NodeID, max(a.Attempt, 1), a.Name, a.Path, a.MediaType, []byte(a.Content))
		cloned.RepositoryDir = a.RepositoryDir
		r.Artifacts = append(r.Artifacts, cloned)
	}
	if strings.TrimSpace(r.HumanContext) == "" {
		r.HumanContext = source.HumanContext
	}
	return names
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func replayOverrides(st *repo.Store, run domain.Run) (domain.EvoAssetOverride, bool) {
	if st == nil || st.EvolutionRepo == nil || !run.ExecutionContext.IsEvolutionReplay() {
		return domain.EvoAssetOverride{}, false
	}
	return st.EvoReplayOverrides(run.ExecutionContext.EvolutionReplayID)
}

// applyReplayAgent swaps in the candidate prompt for a replay run or a
// business run in a trial's canary arm.
func applyReplayAgent(st *repo.Store, agent domain.AgentDefinition, run domain.Run) domain.AgentDefinition {
	if run.ExecutionContext.IsEvolutionReplay() {
		agent.PlatformMCP, agent.KnowledgeBase = false, false
		agent.MCPServers = nil
	}
	ov, ok := runAssetOverrides(st, run)
	if !ok {
		return agent
	}
	if prompt, found := ov.AgentPrompts[agent.ID]; found {
		agent.Prompt = prompt
	}
	return agent
}

// applyReplayAssets swaps candidate rule bodies into the bundle. Replay runs
// lose every external MCP and its files, including inline authenticated MCPs.
// Trial runs are real business runs and keep their ordinary capabilities.
func applyReplayAssets(st *repo.Store, bundle *domain.AgentAssetBundle, run domain.Run) {
	if bundle == nil {
		return
	}
	if run.ExecutionContext.IsEvolutionReplay() {
		bundle.MCPServers, bundle.MCPFiles = nil, nil
	}
	ov, ok := runAssetOverrides(st, run)
	if !ok {
		return
	}
	for i, rule := range bundle.Rules {
		if content, found := ov.RuleContents[rule.ID]; found {
			bundle.Rules[i].Content = content
		}
	}
}

func (e *Engine) resolveRunScriptMCPAssets(run domain.Run) domain.AgentAssetBundle {
	if run.ExecutionContext.IsEvolutionReplay() {
		return domain.AgentAssetBundle{}
	}
	return e.resolveScriptMCPAssets(run.ExecutionContext.ProjectID, run.ExecutionContext.ResponsibleUserID)
}

// recordRunAssetPins freezes which role prompts and rule bodies a run started
// with, so every run can answer "which asset version did you use". Version is
// the evolution version whose body matches; 0 means an unversioned edit.
func (e *Engine) recordRunAssetPins(run domain.Run) {
	if e == nil || e.repo == nil || e.repo.EvolutionRepo == nil {
		return
	}
	now := time.Now().UTC()
	seen := map[string]bool{}
	var pins []domain.RunAssetPin
	add := func(kind, id, content string) {
		key := kind + ":" + id
		if id == "" || seen[key] {
			return
		}
		seen[key] = true
		hash := domain.ContentHash(content)
		pin := domain.RunAssetPin{RunID: run.ID, AssetKind: kind, AssetID: id, Hash: hash, CreatedAt: now}
		if v, ok := e.repo.AssetVersionByHash(kind, id, hash); ok {
			pin.Version = v.Version
		}
		pins = append(pins, pin)
	}
	wf := run.WorkflowSnapshot
	ov, _ := runAssetOverrides(e.repo, run)
	ruleContent := func(rule domain.RuleDefinition) string {
		if candidate, overridden := ov.RuleContents[rule.ID]; overridden {
			return candidate
		}
		return rule.Content
	}
	for _, node := range wf.Nodes {
		if strings.TrimSpace(node.AgentID) == "" || node.Type == "script" || node.Type == "command" || node.Type == "approval" || node.Type == "sop" {
			continue
		}
		if nr := run.Nodes[node.ID]; run.ExecutionContext.IsEvolutionReplay() && nr != nil && nr.Status == "succeeded" {
			continue
		}
		agent, ok := workflowAgent(e.repo, wf, node.AgentID)
		if !ok || domain.IsPreviewBuildAgent(agent.ID) {
			continue
		}
		agent = applyReplayAgent(e.repo, agent, run)
		add(domain.EvoAssetAgent, agent.ID, agent.Prompt)
		for _, ruleID := range agent.Rules {
			if rule, found := e.repo.Rule(ruleID); found {
				add(domain.EvoAssetRule, rule.ID, ruleContent(rule))
			}
		}
	}
	for _, rule := range e.repo.Rules() {
		if rule.Global && ruleTargetsWorkflow(rule, run.WorkflowID) && (rule.ProjectID == run.ExecutionContext.ProjectID || rule.Shared) {
			add(domain.EvoAssetRule, rule.ID, ruleContent(rule))
		}
	}
	if err := e.repo.PutRunAssetPins(pins); err != nil {
		log.Printf("run asset pins %s: %v", run.ID, err)
	}
}

// sanitizeReplayRepositories enforces branch and integration isolation for any
// evolution replay run, even if started directly via StartWithExecutionContext.
func sanitizeReplayRepositories(repositories []domain.RepositoryContext, replayID string) []domain.RepositoryContext {
	normalized := normalizeRepositories(repositories)
	if len(normalized) == 0 {
		return nil
	}
	branchSuffix := strings.TrimSpace(replayID)
	if branchSuffix == "" {
		branchSuffix = "replay-" + workBranchNonce()
	}
	out := make([]domain.RepositoryContext, 0, len(normalized))
	for _, rc := range normalized {
		rc.WorkspaceDir = ""
		rc.IntegrateBranch = ""
		rc.AlignOnly = false
		rc.RequireExistingWorkBranch = false
		rc.CreateNewWorkBranch = false
		if rc.ReadOnly {
			rc.WorkBranch = ""
		} else if !strings.HasPrefix(strings.TrimSpace(rc.WorkBranch), "evo/") {
			rc.WorkBranch = "evo/" + branchSuffix
		}
		if strings.TrimSpace(rc.BaseBranch) == "" {
			rc.BaseBranch = rc.DefaultBranch
		}
		out = append(out, rc)
	}
	return out
}

func isGitCommitSHA(value string) bool {
	s := strings.TrimSpace(value)
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// prepareReplayRepositories checks out every bound repository as an isolated
// offline snapshot for an evolution replay run. Ephemeral Git credentials on
// ctx are used solely for the read-only clone/fetch step; every remote and
// credential artifact is stripped before returning so the replay agent can
// read, modify, and locally test code without any ability to push or query
// external Git hosts.
func prepareReplayRepositories(ctx context.Context, workspace string, repositories []domain.RepositoryContext) error {
	ctx = gitwork.WithWorkspaceCheckoutRoot(ctx, workspace)
	if err := runtime.RestoreLegacyWorkspaceAgentConfig(ctx, workspace, repositories); err != nil {
		return err
	}
	for _, rc := range repositories {
		dir := repositoryWorkspacePath(workspace, rc)
		if err := prepareReplayRepository(ctx, dir, rc); err != nil {
			return fmt.Errorf("repository %s: %w", rc.Name, err)
		}
	}
	return nil
}

func prepareReplayRepository(ctx context.Context, workspace string, repository domain.RepositoryContext) error {
	if strings.TrimSpace(repository.RepositoryID) == "" {
		return nil
	}
	ctx = withRepositoryGit(ctx, repository)
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return fmt.Errorf("create replay repository directory: %w", err)
	}
	// Resuming an already-prepared offline snapshot (e.g., process restart or
	// lease takeover): never attempt to contact any remote; just re-assert
	// remote stripping and branch checkout.
	if _, err := os.Stat(filepath.Join(workspace, ".git")); err == nil {
		if err := stripReplayRepositoryRemotes(ctx, workspace); err != nil {
			return err
		}
		if !repository.ReadOnly && strings.TrimSpace(repository.WorkBranch) != "" {
			if _, err := gitC(ctx, workspace, "checkout", "--quiet", strings.TrimSpace(repository.WorkBranch)); err != nil {
				if err := createWorkBranchFromBase(ctx, workspace, strings.TrimSpace(repository.WorkBranch)); err != nil {
					return err
				}
			}
		}
		return nil
	}

	localPath := strings.TrimSpace(repository.LocalPath)
	cloneURL := strings.TrimSpace(repository.CloneURL)
	localIsDir := false
	localIsGit := false
	if localPath != "" {
		info, err := os.Stat(localPath)
		if err != nil || !info.IsDir() {
			if cloneURL == "" {
				return fmt.Errorf("localPath is not a readable directory: %s", localPath)
			}
			localPath = ""
		} else {
			localIsDir = true
			if _, err := os.Stat(filepath.Join(localPath, ".git")); err == nil {
				localIsGit = true
			}
		}
	}
	if localIsDir && !localIsGit && cloneURL == "" {
		if err := prepareLocalSnapshotRepository(ctx, workspace, localPath, repository); err != nil {
			return err
		}
		if !repository.ReadOnly && strings.TrimSpace(repository.WorkBranch) != "" {
			if err := createWorkBranchFromBase(ctx, workspace, strings.TrimSpace(repository.WorkBranch)); err != nil {
				return err
			}
		}
		return stripReplayRepositoryRemotes(ctx, workspace)
	}

	remote := cloneURL
	if remote == "" {
		remote = localPath
	}
	if remote == "" {
		return fmt.Errorf("repository has neither localPath nor cloneUrl")
	}
	if err := gitwork.ValidateRemoteURL(remote, true); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	baseBranch := repositoryBaseBranch(repository)
	options := gitwork.CloneOptions{
		SingleBranch: true,
		Shallow:      false,
	}
	clone := func(branch string, useReference bool) error {
		if useReference {
			if cloned, err := cloneFromRepositoryCache(ctx, workspace, repository, branch, options); cloned || err != nil {
				return err
			}
		}
		args := []string{"--no-hardlinks", "--branch", branch}
		watch := cloneWatch(repository)
		if useReference && localIsGit && cloneURL != "" && localPath != cloneURL {
			args = append(args, "--reference", localPath, "--dissociate")
			watch.Stall = 0
		}
		args = append(args, "--", cloneRemoteForGit(ctx, remote), ".")
		if _, err := gitwork.WatchClone(ctx, workspace, watch, options, args...); err != nil {
			return fmt.Errorf("git clone: %w", err)
		}
		return nil
	}
	reset := resetCloneDestination
	if liveDockerSandbox(workspace) {
		reset = func(string) error { return nil }
	}
	if err := reset(workspace); err != nil {
		return err
	}
	if err := clone(baseBranch, true); err != nil {
		if procwatch.Stopped(err) || ctx.Err() != nil {
			return err
		}
		if gitwork.UsesSSH(ctx) && !localIsGit {
			return err
		}
		if clearErr := reset(workspace); clearErr != nil {
			return clearErr
		}
		if retryErr := clone(baseBranch, false); retryErr != nil {
			return retryErr
		}
	}
	if origin := strings.TrimSpace(cloneURL); origin != "" {
		if _, err := gitC(ctx, workspace, "remote", "set-url", "--", "origin", origin); err != nil {
			return fmt.Errorf("set origin url: %w", err)
		}
	}
	if _, ok := gitRevParse(ctx, workspace, "refs/remotes/origin/"+baseBranch); !ok {
		if err := gitwork.FetchBranch(ctx, workspace, baseBranch); err != nil {
			return fmt.Errorf("refresh base branch %s: %w", baseBranch, err)
		}
	}
	targetRef := "origin/" + baseBranch
	if baseCommit := strings.TrimSpace(repository.BaseCommit); isGitCommitSHA(baseCommit) {
		if _, ok := gitRevParse(ctx, workspace, baseCommit+"^{commit}"); !ok {
			_, _ = gitC(ctx, workspace, "fetch", "--depth=1", "origin", baseCommit)
		}
		if _, ok := gitRevParse(ctx, workspace, baseCommit+"^{commit}"); ok {
			targetRef = baseCommit
		}
	}
	if _, err := gitC(ctx, workspace, "checkout", "--force", "-B", "agentflow-base", targetRef); err != nil {
		return fmt.Errorf("checkout replay baseline %s: %w", targetRef, err)
	}
	if !repository.ReadOnly && strings.TrimSpace(repository.WorkBranch) != "" {
		if err := createWorkBranchFromBase(ctx, workspace, strings.TrimSpace(repository.WorkBranch)); err != nil {
			return err
		}
	}
	// Strip every remote and credential before recording the baseline so
	// RecordBaselineContext freezes HEAD (the exact BaseCommit) and no remote
	// URL or credential survives into the agent execution phase.
	if err := stripReplayRepositoryRemotes(ctx, workspace); err != nil {
		return err
	}
	return gitwork.RecordBaselineContext(ctx, workspace, "")
}

func stripReplayRepositoryRemotes(ctx context.Context, workspace string) error {
	if err := applyWorkspaceGitAuth(ctx, workspace); err != nil {
		return fmt.Errorf("scrub replay git auth: %w", err)
	}
	remotes, err := gitC(ctx, workspace, "remote")
	if err != nil {
		return fmt.Errorf("list replay git remotes: %w", err)
	}
	for _, line := range strings.Split(remotes, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		if _, err := gitC(ctx, workspace, "remote", "remove", name); err != nil {
			return fmt.Errorf("remove replay git remote %s: %w", name, err)
		}
	}
	_, _ = gitC(ctx, workspace, "config", "--local", "--unset-all", "credential.helper")
	_, _ = gitC(ctx, workspace, "config", "--local", "--unset-all", "http.extraheader")
	if _, err := gitC(ctx, workspace, "config", "--local", "user.name", "LoopForge Replay"); err != nil {
		return fmt.Errorf("set replay git user.name: %w", err)
	}
	if _, err := gitC(ctx, workspace, "config", "--local", "user.email", "replay@loopforge.local"); err != nil {
		return fmt.Errorf("set replay git user.email: %w", err)
	}
	remaining, err := gitC(ctx, workspace, "remote")
	if err != nil {
		return fmt.Errorf("verify replay git remotes removed: %w", err)
	}
	if strings.TrimSpace(remaining) != "" {
		return fmt.Errorf("replay repository still has remotes configured: %s", strings.TrimSpace(remaining))
	}
	return nil
}

func readRepositoryBaselineCommit(workspace string) string {
	if data, err := os.ReadFile(gitwork.BaselinePath(workspace)); err == nil {
		if sha := strings.TrimSpace(string(data)); isGitCommitSHA(sha) {
			return sha
		}
	}
	if sha, ok := gitRevParse(context.Background(), workspace, "HEAD"); ok && isGitCommitSHA(sha) {
		return sha
	}
	return ""
}

// recordRunRepositoryBaseCommits freezes each bound repository's checked-out
// baseline SHA onto the run record so later evolution replays reproduce the
// same commit rather than drifting with newer commits on BaseBranch.
func (e *Engine) recordRunRepositoryBaseCommits(runID, workspace string) {
	if e == nil || strings.TrimSpace(runID) == "" || strings.TrimSpace(workspace) == "" {
		return
	}
	e.updateRun(runID, func(r *domain.Run) {
		if r == nil || r.ExecutionContext.IsEvolutionReplay() {
			return
		}
		fill := func(rc *domain.RepositoryContext) {
			if rc == nil || strings.TrimSpace(rc.RepositoryID) == "" || strings.TrimSpace(rc.BaseCommit) != "" {
				return
			}
			if sha := readRepositoryBaselineCommit(repositoryWorkspacePath(workspace, *rc)); sha != "" {
				rc.BaseCommit = sha
			}
		}
		if len(r.Repositories) > 0 {
			for i := range r.Repositories {
				fill(&r.Repositories[i])
			}
			if strings.TrimSpace(r.Repository.BaseCommit) == "" && r.Repository.RepositoryID == r.Repositories[0].RepositoryID {
				r.Repository.BaseCommit = r.Repositories[0].BaseCommit
			}
			return
		}
		fill(&r.Repository)
	})
}
