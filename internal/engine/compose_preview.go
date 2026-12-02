package engine

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/previewenv"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

// Compose preview environments, control-plane side
// (docs/proposals/compose-preview-environments.md §7): the synthetic
// af-preview-deploy node deploys every changed repository of a run to the
// dedicated preview runner, and a sweep tears environments down once their
// requirement is finished.

const (
	composePreviewDeployTimeout   = 30 * time.Minute
	composePreviewTeardownTimeout = 10 * time.Minute
	// A teardown still destroying after this long is assumed lost and retried.
	composePreviewTeardownStale = 15 * time.Minute
	// A deploy still deploying after this long lost its deployer (restart,
	// crash) and may be claimed again by a deploy, the sweep or DELETE.
	composePreviewDeployStale   = composePreviewDeployTimeout + 10*time.Minute
	composePreviewSweepInterval = time.Minute
	// PreviewAdminUser is the application account the injected password belongs to.
	PreviewAdminUser = "preview"
)

// ComposePreviewConfig is the effective compose preview configuration:
// AGENTFLOW_COMPOSE_PREVIEW_* when any of them is set, otherwise the preview
// host a platform administrator chose on the 执行机器 page. The feature is off
// unless runner, URL template and secret are all present and valid.
type ComposePreviewConfig struct {
	RunnerID string
	BaseURL  string // contains {id}, e.g. http://{id}.10-0-0-1.sslip.io:8088
	Secret   []byte
	// Version changes whenever the runner must fetch the secret again.
	Version int64
	// PreviousSecret is the secret the last rotation replaced, within
	// previewenv.RotationGrace; tickets use it until the host has synced.
	PreviousSecret []byte
	Source         string // ComposePreviewSourceEnv or ComposePreviewSourceSettings
}

const (
	ComposePreviewSourceEnv      = "env"
	ComposePreviewSourceSettings = "settings"
)

func LoadComposePreviewConfig() ComposePreviewConfig {
	return ComposePreviewConfig{
		RunnerID: strings.TrimSpace(os.Getenv("AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID")),
		BaseURL:  strings.TrimSpace(os.Getenv("AGENTFLOW_COMPOSE_PREVIEW_BASE_URL")),
		Secret:   []byte(strings.TrimSpace(os.Getenv("AGENTFLOW_COMPOSE_PREVIEW_SECRET"))),
	}
}

// set reports whether any value was configured explicitly.
func (c ComposePreviewConfig) set() bool {
	return c.RunnerID != "" || c.BaseURL != "" || len(c.Secret) > 0
}

// envVersion is a stable version for environment configuration that every
// control-plane instance computes alike and that reveals nothing about the
// secret.
func envVersion(secret []byte) int64 {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("loopforge-preview-config-version"))
	return int64(binary.BigEndian.Uint32(mac.Sum(nil))) + 1
}

// Problem explains why compose previews are disabled; empty means enabled.
func (c ComposePreviewConfig) Problem() string {
	const off = "Compose 预览环境未启用："
	if !c.set() {
		return off + "请平台管理员在「执行机器」页把一台以 --preview-host 接入的执行机器设为预览主机（或配置 AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID、AGENTFLOW_COMPOSE_PREVIEW_BASE_URL、AGENTFLOW_COMPOSE_PREVIEW_SECRET）"
	}
	baseURL := "AGENTFLOW_COMPOSE_PREVIEW_BASE_URL"
	if c.Source == ComposePreviewSourceSettings {
		baseURL = "预览主机访问地址模板"
	}
	var missing []string
	if c.RunnerID == "" {
		missing = append(missing, "AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID")
	}
	if c.BaseURL == "" {
		missing = append(missing, baseURL)
	}
	if len(c.Secret) == 0 {
		missing = append(missing, "AGENTFLOW_COMPOSE_PREVIEW_SECRET")
	}
	if len(missing) > 0 {
		return off + "缺少 " + strings.Join(missing, "、")
	}
	if !strings.Contains(c.BaseURL, "{id}") {
		return off + baseURL + " 必须包含 {id}"
	}
	if u, err := url.Parse(c.URL("pe-0000000000")); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return off + baseURL + " 不是 http(s) 地址"
	}
	// Each environment needs its own host: the Caddy route and the
	// host-only gateway cookie are keyed by it.
	if c.Host("pe-aaaaaaaaaa") == c.Host("pe-bbbbbbbbbb") {
		return off + baseURL + " 的 {id} 必须在主机名里，例如 http://{id}.preview.example:8088"
	}
	if len(c.Secret) < previewenv.MinSecretLen {
		return fmt.Sprintf(off+"AGENTFLOW_COMPOSE_PREVIEW_SECRET 至少 %d 字节", previewenv.MinSecretLen)
	}
	return ""
}

// URL is the preview origin of envID, without a trailing slash.
func (c ComposePreviewConfig) URL(envID string) string {
	return strings.TrimRight(strings.ReplaceAll(c.BaseURL, "{id}", envID), "/")
}

// Host is the URL host without port, used for the runner's Caddy route.
func (c ComposePreviewConfig) Host(envID string) string {
	u, err := url.Parse(c.URL(envID))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// TicketURL mints a one-time ticket and returns the URL that opens envID.
func (c ComposePreviewConfig) TicketURL(envID string, now time.Time) (string, error) {
	if problem := c.Problem(); problem != "" {
		return "", errors.New(problem)
	}
	ticket, err := previewenv.MintTicket(c.Secret, envID, now)
	if err != nil {
		return "", err
	}
	return c.URL(envID) + "/?" + previewenv.TicketParam + "=" + url.QueryEscape(ticket), nil
}

// SetComposePreview pins an explicit configuration (environment variables
// or tests); the zero value falls back to the platform preview host setting.
func (e *Engine) SetComposePreview(cfg ComposePreviewConfig) {
	if cfg.set() {
		if cfg.Source == "" {
			cfg.Source = ComposePreviewSourceEnv
		}
		if cfg.Version == 0 {
			cfg.Version = envVersion(cfg.Secret)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.composePreview = cfg
}

// ComposePreview is the single place the control plane reads the preview
// runner, URL template and secret from: explicit configuration first, then
// the preview host chosen on the 执行机器 page.
func (e *Engine) ComposePreview() ComposePreviewConfig {
	e.mu.Lock()
	cfg := e.composePreview
	e.mu.Unlock()
	if cfg.set() || e.repo == nil {
		return cfg
	}
	host, ok := e.repo.ComposePreviewHost()
	if !ok {
		return ComposePreviewConfig{}
	}
	cfg = ComposePreviewConfig{RunnerID: host.RunnerID, BaseURL: host.BaseURL, Secret: []byte(host.Secret), Version: host.Version, Source: ComposePreviewSourceSettings}
	if host.PreviousSecret != "" {
		cfg.PreviousSecret = []byte(host.PreviousSecret)
	}
	return cfg
}

// composePreviewRunner returns the configured preview runner or why it
// cannot take a compose preview task.
func (e *Engine) composePreviewRunner(cfg ComposePreviewConfig) (domain.Runner, error) {
	if problem := cfg.Problem(); problem != "" {
		return domain.Runner{}, errors.New(problem)
	}
	runner, ok := e.repo.Runner(cfg.RunnerID)
	if !ok {
		return domain.Runner{}, fmt.Errorf("预览执行机器 %s 未注册", cfg.RunnerID)
	}
	if reason := runner.ComposePreviewUnsupportedReason(); reason != "" {
		return domain.Runner{}, errors.New(reason)
	}
	if runner.Status != domain.RunnerStatusOnline {
		return domain.Runner{}, fmt.Errorf("预览执行机器 %s 当前不在线，请启动它后重试本节点", cfg.RunnerID)
	}
	return runner, nil
}

// executeComposePreviewNode runs the af-preview-deploy node: push every
// changed work branch, then deploy each repository that has a compose file.
func (e *Engine) executeComposePreviewNode(ctx context.Context, runID string, node domain.WorkflowNode, attempt, generation int) {
	fail := func(err error) {
		if ctx.Err() == nil {
			e.nodeFailedAt(runID, node, attempt, generation, err, false)
		}
	}
	run, ok := e.repo.RunState(runID)
	if !ok {
		return
	}
	cfg := e.ComposePreview()
	runner, err := e.composePreviewRunner(cfg)
	if err != nil {
		fail(err)
		return
	}
	var heads []domain.RunnerWorkBranchHead
	if len(composePreviewRepositories(run)) > 0 {
		if WorkspaceRunID(run) != run.ID {
			fail(errors.New("「部署预览环境」不能放在子 LOOP 里：子 LOOP 共享父任务的工作区，请把预览节点放到父 LOOP 中所有改代码节点之后"))
			return
		}
		identity := resolveGitIdentity(e.repo, run.ExecutionContext.ResponsibleUserID)
		// An empty message uses the push's default commit message rule.
		heads, err = e.PushConversationWorkspace(ctx, runID, run.ExecutionContext.ResponsibleUserID, identity.name, identity.email, "", "")
		if err != nil {
			fail(fmt.Errorf("推送工作分支失败：%w", err))
			return
		}
	}
	output, err := e.deployComposePreviews(ctx, run, node.ID, cfg, runner, heads)
	if err != nil {
		fail(err)
		return
	}
	e.updateRun(runID, func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if !shouldCommitNodeOutcome(*r, nr, generation, attempt, true) {
			return
		}
		nr.Output = output
		nr.Error = ""
		nr.Status = "succeeded"
		nr.FinishedAt = time.Now().UTC()
		e.event(r, node.ID, "node.succeeded", node.Name+" 已完成")
	})
}

func composePreviewRepositories(run domain.Run) []domain.RepositoryContext {
	var out []domain.RepositoryContext
	for _, rc := range run.RepositoryContexts() {
		if writableWorkBranch(rc) != "" && strings.TrimSpace(rc.CloneURL) != "" {
			out = append(out, rc)
		}
	}
	return out
}

// composePreviewOwner says on whose behalf environments are deployed: the
// requirement, conversation and run they belong to, and the user whose Git
// credentials fetch the code.
type composePreviewOwner struct {
	ProjectID      string
	IssueID        string
	ConversationID string // set for conversation deploys
	RunID          string // last_run_id and the run telemetry goes to
	NodeID         string // telemetry node; empty for conversations
	UserID         int64
}

// envID keys environments by requirement, then conversation, then run, so
// a conversation bound to a requirement shares the SOP's environment and URL.
func (o composePreviewOwner) envID(repositoryID string) string {
	key := strings.TrimSpace(o.IssueID)
	if key == "" {
		key = strings.TrimSpace(o.ConversationID)
	}
	if key == "" {
		key = o.RunID
	}
	return domain.PreviewEnvID(key, repositoryID)
}

// composePreviewTarget is one pushed work branch head to deploy.
type composePreviewTarget struct {
	Repo   domain.RepositoryContext
	Branch string
	SHA    string
}

// composePreviewClaim is an environment this attempt holds as deploying.
type composePreviewClaim struct {
	Env    domain.PreviewEnvironment
	Nonce  string
	Target composePreviewTarget
	// Move is set when the environment still lives on a previous preview
	// host and the claim was deferred: completeComposePreview tears it
	// down there and claims Move before deploying (conversation publishes,
	// which must not wait for a teardown inside the request).
	Move *domain.PreviewEnvironment
}

// deployComposePreviews deploys each pushed repository whose commit carries
// the compose file and returns the node output. Every repository is tried;
// any failure fails the node after the others were attempted.
// ponytail: repositories deploy one after another; run them in parallel if
// multi-repository previews become common.
func (e *Engine) deployComposePreviews(ctx context.Context, run domain.Run, nodeID string, cfg ComposePreviewConfig, runner domain.Runner, heads []domain.RunnerWorkBranchHead) (string, error) {
	owner := composePreviewOwner{ProjectID: run.ExecutionContext.ProjectID, IssueID: strings.TrimSpace(run.ExecutionContext.IssueID), RunID: run.ID, NodeID: nodeID, UserID: run.ExecutionContext.ResponsibleUserID}
	headByRepo := map[string]domain.RunnerWorkBranchHead{}
	for _, head := range heads {
		headByRepo[head.RepositoryID] = head
	}
	// Lines follow repository order, as before the shared deploy step.
	var lines, failures []string
	composeFile := run.WorkflowSnapshot.Preview.ComposeFileOrDefault()
	for _, rc := range composePreviewRepositories(run) {
		head, ok := headByRepo[rc.RepositoryID]
		if !ok || strings.TrimSpace(head.Head) == "" {
			lines = append(lines, e.skipComposePreview(owner, rc, "工作分支没有改动"))
			continue
		}
		deployed, failed := e.deployComposePreviewTargets(ctx, owner, cfg, runner, []composePreviewTarget{{Repo: rc, Branch: writableWorkBranch(rc), SHA: head.Head}}, composeFile)
		lines, failures = append(lines, deployed...), append(failures, failed...)
	}
	if len(failures) > 0 {
		return "", fmt.Errorf("Compose 预览部署失败：%s", strings.Join(failures, "；"))
	}
	if len(lines) == 0 {
		lines = append(lines, "- 没有可部署的代码仓库")
	}
	return "# 预览环境\n\n" + strings.Join(lines, "\n") + "\n", nil
}

func (e *Engine) skipComposePreview(owner composePreviewOwner, rc domain.RepositoryContext, reason string) string {
	e.observe(owner.RunID, owner.NodeID, domain.TelemetryEvent{Category: "preview", Name: "preview.env.skipped", Phase: "finish", Message: rc.Name + "：" + reason, Attributes: map[string]any{"repositoryId": rc.RepositoryID}})
	return fmt.Sprintf("- %s：已跳过，%s", rc.Name, reason)
}

// deployComposePreviewTargets deploys pushed heads one after another:
// claimComposePreview then completeComposePreview, the two steps the SOP
// node and conversation deploys share. It returns one line per deployed or
// skipped repository and one per failure.
func (e *Engine) deployComposePreviewTargets(ctx context.Context, owner composePreviewOwner, cfg ComposePreviewConfig, runner domain.Runner, targets []composePreviewTarget, composeFile string) (lines, failures []string) {
	for _, t := range targets {
		claim, skip, err := e.claimComposePreview(ctx, owner, cfg, runner, t, composeFile)
		switch {
		case err != nil:
			failures = append(failures, fmt.Sprintf("%s：%v", t.Repo.Name, err))
			continue
		case skip != "":
			lines = append(lines, e.skipComposePreview(owner, t.Repo, skip))
			continue
		}
		env, err := e.completeComposePreview(ctx, owner, cfg, runner, claim, composeFile)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s：%v", t.Repo.Name, err))
			continue
		}
		lines = append(lines, composePreviewLine(t.Repo.Name, env))
	}
	return lines, failures
}

// composePreviewLine describes a deployed environment. The admin password
// stays out of it: lines reach node output, events, upstream handoff and
// conversation tool results; project readers get it from the card.
func composePreviewLine(name string, env domain.PreviewEnvironment) string {
	return fmt.Sprintf("- %s：%s（%s，管理员账号 %s，密码见预览环境卡片）", name, env.URL, shortSHA(env.SHA), PreviewAdminUser)
}

// claimComposePreview checks that the pushed branch carries composeFile and
// claims the environment as deploying. A missing compose file is a skip
// reason, not an error. The env id, URL and admin password survive reruns
// of the same requirement (or conversation) and repository.
func (e *Engine) claimComposePreview(ctx context.Context, owner composePreviewOwner, cfg ComposePreviewConfig, runner domain.Runner, t composePreviewTarget, composeFile string) (composePreviewClaim, string, error) {
	found, err := e.composeFileAt(ctx, owner.UserID, t.Repo, t.Branch, composeFile)
	if err != nil {
		return composePreviewClaim{}, "", fmt.Errorf("读取 %s 失败：%w", composeFile, err)
	}
	if !found {
		return composePreviewClaim{}, "提交 " + shortSHA(t.SHA) + " 中没有 " + composeFile, nil
	}
	envID := owner.envID(t.Repo.RepositoryID)
	password, err := randomHex(12)
	if err != nil {
		return composePreviewClaim{}, "", err
	}
	// The nonce identifies this attempt: a later attempt of the same run
	// may take the claim over, and then this attempt's outcome is dropped.
	nonce, err := randomHex(16)
	if err != nil {
		return composePreviewClaim{}, "", err
	}
	want := domain.PreviewEnvironment{
		ID: envID, ProjectID: owner.ProjectID, IssueID: strings.TrimSpace(owner.IssueID), ConversationID: owner.ConversationID,
		RepositoryID: t.Repo.RepositoryID, RunnerID: runner.ID, LastRunID: owner.RunID, Branch: t.Branch,
		URL: cfg.URL(envID), AdminPassword: password,
	}
	var env domain.PreviewEnvironment
	var claimed bool
	if owner.ConversationID != "" {
		env, claimed, err = e.repo.ClaimPreviewEnvironmentDeploy(want, nonce, time.Now().Add(-composePreviewDeployStale))
		if errors.Is(err, repo.ErrPreviewEnvOnOtherRunner) {
			// Answer deploying now; the old host is cleaned in the background.
			shown := want
			shown.Status, shown.CreatedAt, shown.UpdatedAt = domain.PreviewEnvDeploying, env.CreatedAt, time.Now()
			shown.AdminPassword = env.AdminPassword
			return composePreviewClaim{Env: shown, Nonce: nonce, Target: t, Move: &want}, "", nil
		}
	} else {
		env, claimed, err = e.claimPreviewEnvironmentDeploy(ctx, want, nonce)
	}
	if err != nil {
		return composePreviewClaim{}, "", err
	}
	if !claimed {
		busy := "部署"
		if env.Status == domain.PreviewEnvDestroying {
			busy = "销毁"
		}
		retry := "稍后重试本节点"
		if owner.ConversationID != "" {
			retry = "完成后再发布"
		}
		return composePreviewClaim{}, "", PreviewEnvBusyError{Message: fmt.Sprintf("预览环境 %s 正在%s，%s", envID, busy, retry)}
	}
	return composePreviewClaim{Env: env, Nonce: nonce, Target: t}, "", nil
}

// PreviewEnvBusyError is a deploy refused because the environment is being
// deployed or torn down by another operation.
type PreviewEnvBusyError struct{ Message string }

func (e PreviewEnvBusyError) Error() string { return e.Message }

// completeComposePreview dispatches preview_deploy for a claimed environment
// and records the outcome while the claim still holds.
func (e *Engine) completeComposePreview(ctx context.Context, owner composePreviewOwner, cfg ComposePreviewConfig, runner domain.Runner, claim composePreviewClaim, composeFile string) (domain.PreviewEnvironment, error) {
	if claim.Move != nil {
		moved, err := e.movePreviewEnvironment(ctx, *claim.Move, claim.Nonce)
		if err != nil {
			return moved, err
		}
		claim.Env = moved
	}
	env, rc, sha := claim.Env, claim.Target.Repo, claim.Target.SHA
	envID := env.ID
	e.observe(owner.RunID, owner.NodeID, domain.TelemetryEvent{Category: "preview", Name: "preview.env.deploying", Phase: "start", Message: rc.Name + " → " + env.URL, Attributes: map[string]any{"envId": envID, "sha": sha, "runnerId": runner.ID}})
	useSSH := rc.Provider == domain.RepositoryProviderSSH || gitwork.IsSSHReference(rc.CloneURL)
	task := domain.RunnerTask{
		ID:          fmt.Sprintf("rt-%d-%s-deploy", time.Now().UnixNano(), envID),
		RunnerID:    runner.ID,
		Provider:    "terminal",
		Action:      domain.RunnerTaskActionPreviewDeploy,
		Workspace:   "preview/" + envID,
		Status:      domain.RunnerTaskQueued,
		MaxAttempts: 1,
		Invocation: &domain.RunnerInvocation{GitHTTPUserID: owner.UserID, Repositories: []domain.RunnerRepository{{
			RepositoryID: rc.RepositoryID, Name: rc.Name, CloneURL: rc.CloneURL, Ref: env.Branch, WorkBranch: env.Branch, UseSSH: useSSH,
		}}},
		Preview: &domain.RunnerPreviewSpec{
			EnvID:       envID,
			ComposeFile: composeFile,
			Host:        cfg.Host(envID),
			Env:         map[string]string{"LF_PREVIEW_ID": envID, "PREVIEW_ADMIN_PASSWORD": env.AdminPassword},
			Ref:         env.Branch,
			SHA:         sha,
		},
	}
	if useSSH {
		task.Invocation.GitSSHUserID = owner.UserID
	}
	final, err := e.runPreviewTask(ctx, task, composePreviewDeployTimeout)
	if err == nil {
		var result domain.RunnerPreviewResult
		if decodeErr := json.Unmarshal([]byte(final.Result), &result); decodeErr == nil && strings.TrimSpace(result.SHA) != "" {
			sha = strings.TrimSpace(result.SHA)
		}
		env.Status, env.SHA, env.LastError = domain.PreviewEnvReady, sha, ""
	} else {
		// Compose output and container logs may echo the injected
		// password; keep it out of last_error, node output and tools.
		err = errors.New(redactPreviewPassword(err.Error(), env.AdminPassword))
		env.Status, env.LastError = domain.PreviewEnvFailed, err.Error()
	}
	// Written even when the node context was cancelled while waiting, but
	// only while this attempt still holds the deploying claim.
	if ok, finishErr := e.repo.FinishPreviewEnvironmentDeploy(envID, claim.Nonce, env.Status, env.SHA, env.LastError); finishErr != nil {
		if err == nil {
			err = finishErr
		}
	} else if !ok {
		log.Printf("compose preview %s: deploy outcome of run %s dropped, the environment was claimed by another operation", envID, owner.RunID)
		if err == nil {
			retry := "请重试本节点"
			if owner.ConversationID != "" {
				retry = "请重新发布"
			}
			err = fmt.Errorf("预览环境 %s 在部署期间被其他操作接管，%s", envID, retry)
		}
	}
	e.observe(owner.RunID, owner.NodeID, domain.TelemetryEvent{Category: "preview", Name: "preview.env." + env.Status, Phase: "finish", Message: rc.Name + " → " + env.URL, Attributes: map[string]any{"envId": envID, "sha": env.SHA}})
	return env, err
}

// runPreviewTask queues a preview runner task and waits for it; a task that
// did not succeed is returned as an error carrying the runner's message.
func (e *Engine) runPreviewTask(ctx context.Context, task domain.RunnerTask, timeout time.Duration) (domain.RunnerTask, error) {
	if err := e.repo.PutRunnerTask(task); err != nil {
		return task, err
	}
	e.notifyRunnerDispatch(task.Provider)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	final, err := e.awaitRunnerTask(ctx, task.ID, nil)
	if err != nil {
		return final, fmt.Errorf("%s 未完成：%w", task.Action, err)
	}
	if final.Status != domain.RunnerTaskSuccess {
		msg := strings.TrimSpace(final.Error)
		if msg == "" {
			msg = task.Action + " " + final.Status
		}
		return final, errors.New(msg)
	}
	return final, nil
}

// composeFileAt reports whether the pushed branch of rc carries file.
// It fetches only the branch tip's trees into a scratch repository, so it
// works whether the run's checkout lives here or on an execution machine.
func (e *Engine) composeFileAt(ctx context.Context, userID int64, rc domain.RepositoryContext, branch, file string) (bool, error) {
	ctx = e.previewGitContext(ctx, userID, rc)
	dir, err := os.MkdirTemp("", "lf-compose-check-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if _, err := gitwork.C(ctx, dir, "init", "-q"); err != nil {
		return false, err
	}
	if _, err := gitwork.C(ctx, dir, "fetch", "-q", "--depth=1", "--filter=blob:none", rc.CloneURL, "refs/heads/"+branch); err != nil {
		return false, explainGitAuthFailure(err, true)
	}
	out, err := gitwork.C(ctx, dir, "ls-tree", "--name-only", "FETCH_HEAD", "--", file)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// previewGitContext carries userID's Git credentials for reading rc.
func (e *Engine) previewGitContext(ctx context.Context, userID int64, rc domain.RepositoryContext) context.Context {
	ctx = withRunGitCredentials(ctx, runtime.RunCredentials{GitHTTPCredentials: e.repo.GitHTTPCredentialSecrets(ctx, userID)})
	ctx = gitwork.WithSSHKeys(e.withSSHKnownHosts(ctx), e.repo.GitSSHKeysForRemotes(userID, sshRepositoryURLs([]domain.RepositoryContext{rc})))
	return withRepositoryGit(ctx, rc)
}

// redactPreviewPassword replaces password in text with ***.
func redactPreviewPassword(text, password string) string {
	if password == "" {
		return text
	}
	return strings.ReplaceAll(text, password, "***")
}

func randomHex(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func shortSHA(sha string) string {
	if sha = strings.TrimSpace(sha); len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// StartPreviewTeardown claims envID for teardown and tears it down in the
// background. It returns the environment as stored after the claim and
// whether this call started the teardown; deploys and teardowns still in
// progress are not claimed.
func (e *Engine) StartPreviewTeardown(envID string) (domain.PreviewEnvironment, bool, error) {
	nonce, err := randomHex(16)
	if err != nil {
		return domain.PreviewEnvironment{}, false, err
	}
	now := time.Now()
	env, claimed, err := e.repo.ClaimPreviewEnvironmentTeardown(envID, nonce, now.Add(-composePreviewTeardownStale), now.Add(-composePreviewDeployStale))
	if err != nil || !claimed {
		current, _ := e.repo.PreviewEnvironment(envID)
		return current, false, err
	}
	go func() { _ = e.teardownPreviewEnvironment(context.Background(), env, nonce) }()
	return env, true, nil
}

// teardownPreviewEnvironment dispatches preview_teardown for a claimed
// (destroying) environment. Failure leaves it destroying with last_error,
// which the next sweep or a manual retry claims again at once. It returns the
// teardown error, or the claim being lost meanwhile.
func (e *Engine) teardownPreviewEnvironment(ctx context.Context, env domain.PreviewEnvironment, nonce string) error {
	runnerID := env.RunnerID
	if runnerID == "" {
		runnerID = e.ComposePreview().RunnerID
	}
	runner, ok := e.repo.Runner(runnerID)
	var err error
	switch {
	case !ok:
		err = fmt.Errorf("预览执行机器 %s 未注册", runnerID)
	case runner.ComposePreviewUnsupportedReason() != "":
		err = errors.New(runner.ComposePreviewUnsupportedReason())
	default:
		_, err = e.runPreviewTask(ctx, domain.RunnerTask{
			ID:          fmt.Sprintf("rt-%d-%s-teardown", time.Now().UnixNano(), env.ID),
			RunnerID:    runner.ID,
			Provider:    "terminal",
			Action:      domain.RunnerTaskActionPreviewTeardown,
			Workspace:   "preview/" + env.ID,
			Status:      domain.RunnerTaskQueued,
			MaxAttempts: 1,
			Preview:     &domain.RunnerPreviewSpec{EnvID: env.ID},
		}, composePreviewTeardownTimeout)
	}
	lastError := ""
	if err != nil {
		lastError = "销毁失败：" + err.Error()
		log.Printf("compose preview teardown %s: %v", env.ID, err)
	}
	if ok, finishErr := e.repo.FinishPreviewEnvironmentTeardown(env.ID, nonce, err == nil, lastError); finishErr != nil {
		log.Printf("compose preview teardown %s: %v", env.ID, finishErr)
		if err == nil {
			err = finishErr
		}
	} else if !ok {
		log.Printf("compose preview teardown %s: outcome dropped, the environment left destroying meanwhile", env.ID)
		if err == nil {
			err = errors.New("销毁期间环境被其他操作接管")
		}
	}
	return err
}

// previewTeardownDue reports whether env's requirement has ended: the
// requirement is done/cancelled/closed or deleted, or its delivery MRs were
// all merged or closed. The MR rule is skipped while the environment's last
// run is still active, since a rerun of a reopened requirement can still
// carry the old MR state. Environments of a conversation without a
// requirement follow conversationPreviewDue; other environments without a
// requirement are only destroyed by hand. A failed lookup skips the
// environment this round.
func (e *Engine) previewTeardownDue(env domain.PreviewEnvironment) bool {
	if env.Status == domain.PreviewEnvDestroyed {
		return false
	}
	if env.IssueID == "" {
		return env.ConversationID != "" && e.conversationPreviewDue(env, time.Now())
	}
	exists, err := e.repo.IssueExists(env.IssueID)
	if err != nil {
		log.Printf("compose preview sweep %s: issue lookup: %v", env.ID, err)
		return false
	}
	if !exists {
		return true
	}
	issue, ok := e.repo.Issue(env.IssueID)
	if !ok {
		return false
	}
	switch issue.Status {
	case "done", "cancelled", "closed":
		return true
	}
	switch domain.AggregateDeliveryMRState(issue.DeliveryMRList()) {
	case "merged", "integrated", "closed":
	default:
		return false
	}
	if env.LastRunID != "" {
		run, err := e.repo.RunHeader(env.LastRunID)
		if err != nil {
			return false
		}
		if run.ID != "" && !domain.TerminalRunStatus(run.Status) {
			return false
		}
	}
	return true
}

// SweepPreviewTeardowns is the single place that reacts to a requirement
// ending, whichever path changed it (MR sync, tracker sync, manual edit):
// it claims every due environment and tears it down in the background.
func (e *Engine) SweepPreviewTeardowns() int {
	started := 0
	for _, env := range e.repo.LivePreviewEnvironments() {
		// A teardown that already started is retried whatever the
		// requirement's state, but the sweep waits the stale window after
		// the last attempt (a manual retry from the card goes at once).
		if env.Status == domain.PreviewEnvDestroying {
			if time.Since(env.UpdatedAt) < composePreviewTeardownStale {
				continue
			}
		} else if !e.previewTeardownDue(env) {
			continue
		}
		if _, ok, err := e.StartPreviewTeardown(env.ID); err != nil {
			log.Printf("compose preview sweep %s: %v", env.ID, err)
		} else if ok {
			started++
		}
	}
	return started
}

func (e *Engine) previewTeardownLoop(ctx context.Context) {
	ticker := time.NewTicker(composePreviewSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Not gated on a configured preview host: teardowns go to the
			// runner recorded on each environment and need no secret, so
			// environments are still reclaimed after the host was cleared.
			e.SweepPreviewTeardowns()
			if err := e.repo.ExpireComposePreviewPreviousSecret(time.Now()); err != nil {
				log.Printf("compose preview: expire rotated secret: %v", err)
			}
		}
	}
}
