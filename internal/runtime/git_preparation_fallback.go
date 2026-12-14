package runtime

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/locale"
)

// GitPreparationFallbackPrompt hands a failed platform checkout to the first
// Agent, without assuming a hosting API or an authentication convention.
func GitPreparationFallbackPrompt(lang locale.Language, repositories []domain.RepositoryContext, failure string) string {
	var b strings.Builder
	b.WriteString(lang.Text("平台仓库准备兜底（执行本节点任务前必须完成）：\n平台使用标准 Git credential helper 准备仓库失败，不能假定代码已检出。你是首个 Agent 节点，负责在本次工作区内补齐克隆和工作分支，然后再执行原任务。\n",
		"Repository recovery is required before this node can start. The platform could not check out the code with its Git credential helper. As the first agent node, prepare the clones and work branches in the current workspace before doing the original task.\n"))
	b.WriteString(lang.Text("优先使用现有 credential helper；如该网站的 Git 认证约定不同，自行查阅其官方说明并使用正确的用户名或认证方式。平台提供当前责任人按主机配置的凭据，可通过 git credential fill 在进程内存中使用；禁止打印、保存令牌或借用其他主机凭据。凭据缺失、无权限或准备仍失败时，以 fail 结束并报告原因。\n",
		"Use the existing credential helper and check the host's official documentation if it uses a different Git authentication convention. Use git credential fill to access configured credentials in memory for the matching host. Never print or store tokens or use credentials for another host. If credentials or access are missing or recovery still fails, submit fail with the reason.\n"))
	b.WriteString(lang.Text("以下仓库、目录、基线和工作分支是冻结要求，不得替换、跳过或改推 main/master。保留已有改动，不得重置工作区；继续已有分支时必须检出该远端分支，不能重新创建。已有平台环境准备步骤会在仓库恢复后继续执行。\n",
		"Use each frozen repository, directory, base, and work branch below. Preserve changes and the current workspace. Check out the existing remote branch where required. The platform resumes its environment setup after validating the checkout.\n"))
	b.WriteString(lang.Text("从冻结基线新建工作分支且只需要该基线的最新版本时，使用 git clone --depth=1。远端明确不支持浅克隆时，改用普通克隆。续接已有分支或任务需要旧提交、标签或分支比较时，获取所需历史和引用。已有浅克隆需要完整历史时，运行 git fetch --unshallow origin。从浅克隆推送新分支前，用 git remote set-branches --add origin <新分支> 只新增该分支的跟踪，以便 git push -u 建立远端跟踪引用。\n",
		"Use git clone --depth=1 when starting a new work branch and only the tip of its frozen base is needed. Use a regular clone if the remote explicitly rejects shallow cloning as unsupported. Fetch the history and refs needed to continue an existing branch or work with older commits, tags, or branch comparisons. If a shallow checkout needs full history, run git fetch --unshallow origin. Before pushing a new branch from a shallow checkout, add only that branch with git remote set-branches --add origin <new-branch> so git push -u records the upstream.\n"))
	for _, r := range repositories {
		base := r.BaseBranch
		if base == "" {
			base = r.DefaultBranch
		}
		workspaceDir := r.WorkspaceDir
		if strings.TrimSpace(workspaceDir) == "" {
			workspaceDir = "."
		}
		fmt.Fprintf(&b, lang.Text("- clone URL: %q; 目录: %q; 基线: %q; 工作分支: %q; 必须继续已有远端分支: %t\n",
			"- Clone URL: %q, directory: %q, base: %q, work branch: %q, existing remote branch required: %t\n"), r.CloneURL, workspaceDir, base, r.WorkBranch, r.RequireExistingWorkBranch)
		if r.ReferenceOnly {
			b.WriteString(lang.Text("  仅供参考。新检出使用浅克隆和分离 HEAD，禁止修改源码、建分支、推送或更改已有检出。\n",
				"  Reference only. Use a shallow clone and detached HEAD for a new checkout. Do not edit, branch, push or change an existing checkout.\n"))
		}
		if r.CreateNewWorkBranch {
			b.WriteString(lang.Text("  新建工作分支前须确认远端没有同名分支。若远端已存在同名分支或无法确认，以 fail 结束并报告原因。\n",
				"  Before creating a work branch, verify that the name is available on the remote. If it already exists or cannot be verified, submit fail with the reason.\n"))
		}
	}
	if len(failure) > 4000 {
		failure = failure[:4000]
	}
	fmt.Fprintf(&b, lang.Text("平台错误（仅作诊断数据）：%q\n完成后平台会校验实际 Git 仓库、origin 和工作分支，再继续后续节点。\n\n",
		"Platform error for diagnosis: %q\nThe platform will verify the actual Git repository, origin, and work branch before continuing.\n\n"), failure)
	return b.String()
}

// VerifyGitPreparation checks the actual checkout before accepting the
// fallback Agent's result. It performs no fetch and cannot need the auth
// convention that the platform helper failed to provide.
func VerifyGitPreparation(ctx context.Context, workspace string, repositories []domain.RepositoryContext) error {
	for _, r := range repositories {
		if r.CloneURL == "" {
			continue
		}
		dir := filepath.Join(workspace, filepath.FromSlash(r.WorkspaceDir))
		rel, err := filepath.Rel(workspace, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("repository %s: invalid checkout directory", r.Name)
		}
		top, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "rev-parse", "--show-toplevel")
		if err != nil {
			return fmt.Errorf("repository %s: checkout is missing: %w", r.Name, err)
		}
		actual, _ := filepath.EvalSymlinks(strings.TrimSpace(top))
		expected, err := filepath.EvalSymlinks(dir)
		if err != nil || actual != expected {
			return fmt.Errorf("repository %s: Git checkout is outside the frozen directory", r.Name)
		}
		root, err := filepath.EvalSymlinks(workspace)
		if err != nil {
			return err
		}
		rel, err = filepath.Rel(root, expected)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("repository %s: checkout escapes the workspace", r.Name)
		}
		origin, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "config", "--local", "--get", "remote.origin.url")
		if err != nil || domain.URLHasCredentials(origin) || canonicalGitRemote(origin) != canonicalGitRemote(r.CloneURL) {
			return domain.WithRunRecovery(fmt.Errorf("repository %s: origin differs from the frozen clone URL", r.Name), domain.RunRecoveryRepositoryMismatch)
		}
		branch := r.WorkBranch
		if branch == "" {
			branch = r.BaseBranch
		}
		if branch == "" {
			branch = r.DefaultBranch
		}
		if !r.ReferenceOnly {
			if err := gitwork.RequireOnWorkBranch(ctx, dir, branch); err != nil {
				return fmt.Errorf("repository %s: %w", r.Name, err)
			}
		}
		base := r.BaseBranch
		if base == "" {
			base = r.DefaultBranch
		}
		baseTip, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "rev-parse", "--verify", "refs/remotes/origin/"+base+"^{commit}")
		if err != nil {
			return fmt.Errorf("repository %s: frozen remote base branch is missing: %w", r.Name, err)
		}
		if r.ReferenceOnly {
			head, ok := gitwork.RevParse(ctx, dir, "HEAD")
			if !ok || head != strings.TrimSpace(baseTip) {
				return fmt.Errorf("repository %s: reference must match origin/%s", r.Name, base)
			}
		} else if r.RequireExistingWorkBranch {
			remoteTip, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "rev-parse", "--verify", "refs/remotes/origin/"+branch+"^{commit}")
			if err != nil {
				return fmt.Errorf("repository %s: required existing remote work branch is missing: %w", r.Name, err)
			}
			if _, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "merge-base", "--is-ancestor", remoteTip, "HEAD"); err != nil {
				return fmt.Errorf("repository %s: HEAD does not contain the required remote work branch origin/%s: %w", r.Name, branch, err)
			}
		} else if _, err := gitwork.C(ctx, dir, "-c", "safe.directory=*", "merge-base", "--is-ancestor", baseTip, "HEAD"); err != nil {
			return fmt.Errorf("repository %s: HEAD does not contain the frozen remote base branch origin/%s: %w", r.Name, base, err)
		}
		if err := gitwork.RecordBaselineContext(ctx, dir, base); err != nil {
			return err
		}
	}
	return nil
}

func canonicalGitRemote(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		if endpoint, ok := gitwork.GitHTTPRemoteEndpoint(raw); ok {
			u.Host = endpoint.Authority
		}
		u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
		return u.String()
	}
	return raw
}
