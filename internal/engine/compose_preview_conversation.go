package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// Compose previews published from a conversation workspace. They reuse the
// SOP node's claim/deploy steps (claimComposePreview, completeComposePreview);
// what differs is where the pushed heads come from and that the deploy
// finishes in the background.

// composePreviewConversationTTL is how long an environment of a conversation
// without a requirement lives after its last deploy.
// ponytail: a constant; make it a deployment setting if teams need longer or
// shorter idle previews.
const composePreviewConversationTTL = 72 * time.Hour

// ConversationPreviewRequest asks to publish the previews of one conversation.
type ConversationPreviewRequest struct {
	ConversationID string
	ProjectID      string
	IssueID        string // the conversation's requirement; empty when unbound
	WorkspaceRunID string // the conversation's bound workspace run
	RequesterID    int64  // whose Git credentials push and fetch
	// Repositories are the project's registered repositories; agent clones
	// in the workspace are matched against them by remote.
	Repositories []domain.RepositoryContext
	// Branch, when set, deploys that pushed branch instead of guessing it,
	// in every repository without an entry in Branches.
	Branch string
	// Branches picks the pushed branch per repository id, for several
	// repositories that are each ambiguous.
	Branches map[string]string
	// Checkouts lists the workspace's git checkouts (on the machine that
	// holds it); only needed when the workspace has no bound repositories.
	Checkouts func(context.Context, domain.Run) ([]gitwork.Checkout, error)
}

// ConversationPreviewResult lists the environments claimed for deploying
// (they finish in the background), skipped repositories and failures.
type ConversationPreviewResult struct {
	Items   []domain.PreviewEnvironment `json:"items"`
	Skipped []string                    `json:"skipped,omitempty"`
	Errors  []string                    `json:"errors,omitempty"`
}

// StartConversationPreview finds the conversation workspace's pushed heads,
// claims their environments and deploys them in the background. A workspace
// with bound repositories (an SOP workspace the conversation borrowed) is
// committed and pushed first, as the SOP node does; agent-managed clones are
// deployed from the branch the agent already pushed. Nothing claimed is an
// error: PreviewEnvBusyError when every claim was refused, otherwise a
// readable reason.
func (e *Engine) StartConversationPreview(ctx context.Context, req ConversationPreviewRequest) (ConversationPreviewResult, error) {
	cfg := e.ComposePreview()
	runner, err := e.composePreviewRunner(cfg)
	if err != nil {
		return ConversationPreviewResult{}, err
	}
	run, ok := e.repo.RunState(req.WorkspaceRunID)
	if !ok || domain.TerminalRunStatus(run.Status) {
		return ConversationPreviewResult{}, errors.New("对话还没有可用的工作区，请先让助手打开工作区并提交、推送代码")
	}
	issueID := strings.TrimSpace(req.IssueID)
	if issueID == "" {
		issueID = strings.TrimSpace(run.ExecutionContext.IssueID)
	}
	projectID := req.ProjectID
	if projectID == "" {
		projectID = run.ExecutionContext.ProjectID
	}
	owner := composePreviewOwner{ProjectID: projectID, IssueID: issueID, ConversationID: req.ConversationID, RunID: run.ID, UserID: req.RequesterID}
	var targets []composePreviewTarget
	var out ConversationPreviewResult
	if bound := composePreviewRepositories(run); len(bound) > 0 {
		if !run.IsWorkspace() && (run.Status == "running" || run.Status == "queued") {
			return ConversationPreviewResult{}, errors.New("对话借用的 LOOP 正在执行，请等它的「部署预览环境」节点，或先暂停 LOOP")
		}
		identity := resolveGitIdentity(e.repo, req.RequesterID)
		// An empty message uses the push's default commit message rule.
		heads, err := e.PushConversationWorkspace(ctx, run.ID, req.RequesterID, identity.name, identity.email, "", "")
		if err != nil {
			return ConversationPreviewResult{}, fmt.Errorf("推送工作分支失败：%w", err)
		}
		for _, rc := range bound {
			head := ""
			for _, h := range heads {
				if h.RepositoryID == rc.RepositoryID {
					head = h.Head
				}
			}
			if strings.TrimSpace(head) == "" {
				out.Skipped = append(out.Skipped, e.skipComposePreview(owner, rc, "工作分支没有改动"))
				continue
			}
			targets = append(targets, composePreviewTarget{Repo: rc, Branch: writableWorkBranch(rc), SHA: head})
		}
	} else {
		targets, out.Skipped, err = e.conversationPushedTargets(ctx, owner, run, req)
		if err != nil {
			return ConversationPreviewResult{}, err
		}
	}
	composeFile := run.WorkflowSnapshot.Preview.ComposeFileOrDefault()
	var claims []composePreviewClaim
	busy := 0
	for _, t := range targets {
		claim, skip, err := e.claimComposePreview(ctx, owner, cfg, runner, t, composeFile)
		switch {
		case err != nil:
			if errors.As(err, new(PreviewEnvBusyError)) {
				busy++
			}
			out.Errors = append(out.Errors, fmt.Sprintf("%s：%v", t.Repo.Name, err))
		case skip != "":
			out.Skipped = append(out.Skipped, e.skipComposePreview(owner, t.Repo, skip))
		default:
			claims = append(claims, claim)
			out.Items = append(out.Items, claim.Env)
		}
	}
	if len(claims) == 0 {
		reasons := append(append([]string{}, out.Errors...), out.Skipped...)
		if len(reasons) == 0 {
			reasons = []string{"没有可部署的代码仓库"}
		}
		msg := "没有可发布的预览：" + strings.Join(reasons, "；")
		if busy > 0 && busy == len(out.Errors) {
			return out, PreviewEnvBusyError{Message: msg}
		}
		return out, errors.New(msg)
	}
	// The HTTP request or tool call returns now; a deploy takes minutes.
	// ponytail: repositories deploy in parallel on the one preview runner;
	// queue them if a runner cannot take several deploys at once.
	for _, claim := range claims {
		go func(claim composePreviewClaim) {
			if _, err := e.completeComposePreview(context.Background(), owner, cfg, runner, claim, composeFile); err != nil {
				log.Printf("conversation %s preview %s: %v", req.ConversationID, claim.Env.ID, err)
			}
		}(claim)
	}
	return out, nil
}

// PreviewBranchChoice lists the pushed branches a repository could be
// published from when the workspace does not settle it.
type PreviewBranchChoice struct {
	RepositoryID string   `json:"repositoryId"`
	Name         string   `json:"name"`
	Branches     []string `json:"branches"`
}

// PreviewBranchChoiceError asks the caller to pick a branch per repository
// (body.branches, or body.branch when there is one repository).
type PreviewBranchChoiceError struct{ Choices []PreviewBranchChoice }

func (e PreviewBranchChoiceError) Error() string {
	parts := make([]string, 0, len(e.Choices))
	for _, c := range e.Choices {
		parts = append(parts, fmt.Sprintf("%s：工作区对应多个已推送分支（%s）", c.Name, strings.Join(c.Branches, "、")))
	}
	return strings.Join(parts, "；") + "。请为每个仓库选择要发布的分支后重新发布（preview_envs_deploy 传 body.branches：{仓库 ID: 分支}；只有一个仓库时也可传 body.branch）"
}

// conversationPushedTargets maps the agent's clones in the workspace to the
// project's repositories by remote and picks the branch to publish for each:
// req.Branch when given; else the branch each clone has checked out, when it
// is not the default branch and the remote tip equals the checked-out
// commit; only when the clones sit on the default branch or a detached HEAD,
// a remote branch whose tip is a local branch head. The default branch (the
// remote HEAD, else the registered one) is never picked by itself. Several
// candidates return PreviewBranchChoiceError. The caller holds the lease.
func (e *Engine) conversationPushedTargets(ctx context.Context, owner composePreviewOwner, run domain.Run, req ConversationPreviewRequest) ([]composePreviewTarget, []string, error) {
	if req.Checkouts == nil {
		return nil, nil, errors.New("无法读取工作区里的代码仓库")
	}
	checkouts, err := req.Checkouts(ctx, run)
	if err != nil {
		return nil, nil, fmt.Errorf("读取工作区里的代码仓库失败：%w", err)
	}
	var targets []composePreviewTarget
	var skipped []string
	var choices []PreviewBranchChoice
	for _, rc := range req.Repositories {
		clones := checkoutsFor(checkouts, rc.CloneURL)
		if len(clones) == 0 {
			continue
		}
		branches, defaultBranch, err := e.remoteBranchTips(ctx, owner.UserID, rc)
		if err != nil {
			return nil, nil, fmt.Errorf("%s：读取远端分支失败：%w", rc.Name, err)
		}
		branch := strings.TrimSpace(req.Branches[rc.RepositoryID])
		if branch == "" {
			branch = strings.TrimSpace(req.Branch)
		}
		if branch != "" {
			if branches[branch] == "" {
				skipped = append(skipped, e.skipComposePreview(owner, rc, "远端没有分支 "+branch))
			} else {
				targets = append(targets, composePreviewTarget{Repo: rc, Branch: branch, SHA: branches[branch]})
			}
			continue
		}
		// The remote HEAD is the default branch; the registered values
		// are only a fallback (registration defaults them to main).
		excluded := map[string]bool{defaultBranch: true}
		if defaultBranch == "" {
			excluded = map[string]bool{rc.DefaultBranch: true, rc.BaseBranch: true}
		}
		picked, unpushed := pickCheckedOutBranches(clones, branches, excluded)
		if len(picked) == 0 && len(unpushed) > 0 {
			skipped = append(skipped, e.skipComposePreview(owner, rc, "当前分支 "+strings.Join(unpushed, "、")+" 的最新提交还没推送到远端，请先推送"))
			continue
		}
		if len(picked) == 0 {
			picked = pickPushedHeads(clones, branches, excluded)
		}
		switch len(picked) {
		case 0:
			skipped = append(skipped, e.skipComposePreview(owner, rc, "没有已推送的工作分支：请先提交并推送到远端（本地最新提交需与远端分支一致）"))
		case 1:
			targets = append(targets, composePreviewTarget{Repo: rc, Branch: picked[0], SHA: branches[picked[0]]})
		default:
			choices = append(choices, PreviewBranchChoice{RepositoryID: rc.RepositoryID, Name: rc.Name, Branches: picked})
		}
	}
	if len(choices) > 0 {
		return nil, nil, PreviewBranchChoiceError{Choices: choices}
	}
	if len(targets) == 0 && len(skipped) == 0 {
		return nil, nil, errors.New("工作区里没有本项目登记的代码仓库：请先克隆项目仓库，提交并推送工作分支")
	}
	return targets, skipped, nil
}

// pickCheckedOutBranches returns the non-default branches the clones have
// checked out whose remote tip is the checked-out commit, and those whose
// remote tip differs (not pushed, or no remote branch yet).
func pickCheckedOutBranches(clones []gitwork.Checkout, tips map[string]string, excluded map[string]bool) (picked, unpushed []string) {
	for _, clone := range clones {
		branch := strings.TrimSpace(clone.HeadBranch)
		if branch == "" || excluded[branch] || clone.HeadCommit == "" {
			continue
		}
		if tips[branch] == clone.HeadCommit {
			picked = append(picked, branch)
		} else {
			unpushed = append(unpushed, branch)
		}
	}
	slices.Sort(picked)
	slices.Sort(unpushed)
	return slices.Compact(picked), slices.Compact(unpushed)
}

// pickPushedHeads returns the non-default remote branches whose tip is a
// local branch head of one of the clones.
func pickPushedHeads(clones []gitwork.Checkout, tips map[string]string, excluded map[string]bool) []string {
	heads := map[string]bool{}
	for _, clone := range clones {
		for _, head := range clone.Heads {
			heads[head] = true
		}
	}
	var picked []string
	for branch, sha := range tips {
		if heads[sha] && !excluded[branch] {
			picked = append(picked, branch)
		}
	}
	slices.Sort(picked)
	return picked
}

// checkoutsFor returns the checkouts with a remote that is cloneURL.
func checkoutsFor(checkouts []gitwork.Checkout, cloneURL string) []gitwork.Checkout {
	host, path, ok := gitwork.RemoteRepository(cloneURL)
	var out []gitwork.Checkout
	for _, checkout := range checkouts {
		for _, remote := range checkout.Remotes {
			h, p, rok := gitwork.RemoteRepository(remote)
			if ok && rok && h == host && strings.EqualFold(p, path) || strings.TrimSpace(remote) == strings.TrimSpace(cloneURL) {
				out = append(out, checkout)
				break
			}
		}
	}
	return out
}

// remoteBranchTips lists rc's remote branches with their tips and the
// branch the remote HEAD points at (empty when the remote does not say),
// with userID's Git credentials.
func (e *Engine) remoteBranchTips(ctx context.Context, userID int64, rc domain.RepositoryContext) (map[string]string, string, error) {
	ctx = e.previewGitContext(ctx, userID, rc)
	dir, err := os.MkdirTemp("", "lf-preview-remote-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	// Only HEAD and branches: hosts can carry many refs/pull/* or similar.
	raw, err := gitwork.C(ctx, dir, "ls-remote", "--symref", rc.CloneURL, "HEAD", "refs/heads/*")
	if err != nil {
		return nil, "", explainGitAuthFailure(err, true)
	}
	tips, defaultBranch := parseRemoteBranchTips(raw)
	return tips, defaultBranch, nil
}

// parseRemoteBranchTips reads `git ls-remote --symref` output.
func parseRemoteBranchTips(raw string) (map[string]string, string) {
	tips, defaultBranch := map[string]string{}, ""
	for _, line := range strings.Split(raw, "\n") {
		left, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		if target, symref := strings.CutPrefix(left, "ref: "); symref {
			if ref == "HEAD" {
				defaultBranch, _ = strings.CutPrefix(target, "refs/heads/")
			}
			continue
		}
		if branch, isHead := strings.CutPrefix(ref, "refs/heads/"); isHead {
			tips[branch] = left
		}
	}
	return tips, defaultBranch
}

// TeardownConversationPreviews starts tearing down the environments a
// conversation without a requirement deployed; requirement environments are
// shared with SOP runs and follow the requirement. It returns how many
// teardowns started.
func (e *Engine) TeardownConversationPreviews(conversationID string) int {
	started := 0
	for _, env := range e.repo.PreviewEnvironmentsByConversation(conversationID, "") {
		if env.IssueID != "" || env.Status == domain.PreviewEnvDestroyed {
			continue
		}
		if _, ok, err := e.StartPreviewTeardown(env.ID); err != nil {
			log.Printf("conversation %s preview teardown %s: %v", conversationID, env.ID, err)
		} else if ok {
			started++
		}
	}
	return started
}

// conversationPreviewDue reports whether an environment of a conversation
// without a requirement should go: the conversation was deleted or archived,
// or its last deploy is older than composePreviewConversationTTL.
// ponytail: the sweep looks each conversation up by primary key, once per
// environment per minute; batch these lookups with the issue lookups if
// conversation previews grow into the hundreds.
func (e *Engine) conversationPreviewDue(env domain.PreviewEnvironment, now time.Time) bool {
	exists, archived, err := e.repo.AssistantSessionPresence(env.ConversationID)
	if err != nil {
		log.Printf("compose preview sweep %s: conversation lookup: %v", env.ID, err)
		return false
	}
	if !exists || archived {
		return true
	}
	last := env.DeployedAt
	if last.IsZero() {
		last = env.UpdatedAt
	}
	return env.Status != domain.PreviewEnvDeploying && now.Sub(last) > composePreviewConversationTTL
}
