package tracker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
)

// Gitea 1.12 cannot filter pull requests by branch, so a lookup pages through
// the repository's pull requests, most recently updated first. Listing is
// slow on Gitea (it checks every listed pull request), so lookups stop early.
const (
	giteaPullPageSize = 50
	giteaPullPagesMax = 20
)

// Gitea checks in the background whether a pull request can be merged after
// it is opened or its branches move, and refuses to merge until the check
// finishes. A merge waits for the check up to giteaMergeableWait.
var (
	giteaMergeableWait = 30 * time.Second
	giteaMergeablePoll = time.Second
)

type giteaPullBranch struct {
	Ref    string `json:"ref"`
	Label  string `json:"label"`
	SHA    string `json:"sha"`
	RepoID int64  `json:"repo_id"`
}

type giteaPull struct {
	Number    int             `json:"number"`
	State     string          `json:"state"`
	Merged    bool            `json:"merged"`
	MergedAt  *time.Time      `json:"merged_at"`
	Mergeable bool            `json:"mergeable"`
	Head      giteaPullBranch `json:"head"`
	Base      giteaPullBranch `json:"base"`
}

func (p giteaPull) merged() bool { return p.Merged || p.MergedAt != nil }

func (p giteaPull) delivery(project string) domain.DeliveryMR {
	state := "opened"
	if p.merged() {
		state = "merged"
	} else if p.State == "closed" {
		state = "closed"
	}
	return domain.DeliveryMR{Project: project, IID: p.Number, URL: domain.GongfengMRURL(project, p.Number), State: state, GongfengState: state, TargetBranch: p.Base.Ref, HeadSHA: strings.TrimSpace(p.Head.SHA)}
}

func (p giteaPull) mergedAt() time.Time {
	if p.MergedAt == nil {
		return time.Time{}
	}
	return p.MergedAt.UTC()
}

// headBranch is the source branch of the pull request. Once a merged pull
// request's source branch is deleted, Gitea reports its internal
// refs/pull/<number>/head as head.ref and keeps the branch name in head.label.
func (p giteaPull) headBranch() string {
	ref := strings.TrimSpace(p.Head.Ref)
	if label := strings.TrimSpace(p.Head.Label); label != "" && ref == "refs/pull/"+strconv.Itoa(p.Number)+"/head" {
		return label
	}
	return ref
}

// GiteaMRProject names the "gitea:" MR project of an HTTPS repository when
// userID holds a Gitea credential for its host, so the platform can look up
// its pull requests as that user. "" means the repository cannot be queried.
func (s *Service) GiteaMRProject(cloneURL string, userID int64) string {
	project, host, ok := domain.GiteaMRProject(cloneURL)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, ok := s.giteaCredential(ctx, userID, host); !ok {
		return ""
	}
	return project
}

func (s *Service) giteaCredential(ctx context.Context, userID int64, host string) (domain.GitHTTPCredentialSecret, bool) {
	creds, _ := s.projectAuth.(GitHTTPCredentialStore)
	if creds == nil || userID <= 0 {
		return domain.GitHTTPCredentialSecret{}, false
	}
	cred, found := creds.GitHTTPCredentialForHost(ctx, userID, host)
	if !found || cred.Token == "" || cred.Platform != domain.GitPlatformGitea || cred.APIBase() == "" {
		return domain.GitHTTPCredentialSecret{}, false
	}
	return cred, true
}

// giteaHTTPSAddresses is the Git host trust lookup of the store, when it has one.
func (s *Service) giteaHTTPSAddresses() gitegress.HTTPSHostLookup {
	if store, ok := s.projectAuth.(interface {
		PlatformGitHTTPSAddresses(context.Context, string) ([]netip.Addr, error)
	}); ok {
		return store.PlatformGitHTTPSAddresses
	}
	return nil
}

// giteaBranchPulls lists the pull requests of a gitea: project from
// sourceBranch, into targetBranch when it is set, as userID. Pull requests
// from forks are skipped: their head branch lives in another repository.
//
// Gitea allows one open pull request per head and base branch, and it moves
// that pull request's head with every push, so an open match is the answer.
// Without one, the most recently updated closed or merged matches are: a
// merge updates the pull request, so older ones cannot carry a newer push.
func (s *Service) giteaBranchPulls(project string, userID int64, sourceBranch, targetBranch string) ([]domain.DeliveryMR, error) {
	platform, host, path, ok := domain.ExternalMRProject(project)
	if !ok || platform != domain.GitPlatformGitea {
		return nil, fmt.Errorf("invalid Gitea project %q", project)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cred, ok := s.giteaCredential(ctx, userID, host)
	if !ok {
		return nil, fmt.Errorf("本轮责任人没有 %s 的 Gitea 访问令牌", host)
	}
	lookup := s.giteaHTTPSAddresses()
	for _, state := range []string{"open", "closed"} {
		pulls, err := s.giteaRecentBranchPulls(ctx, lookup, cred, project, path, state, sourceBranch, targetBranch)
		if err != nil || len(pulls) > 0 {
			return pulls, err
		}
	}
	return nil, nil
}

// giteaRecentBranchPulls pages through the pull requests in state until a
// page has matches, and returns that page's matches.
func (s *Service) giteaRecentBranchPulls(ctx context.Context, lookup gitegress.HTTPSHostLookup, cred domain.GitHTTPCredentialSecret, project, path, state, sourceBranch, targetBranch string) ([]domain.DeliveryMR, error) {
	firstPage := 0
	for page := 1; page <= giteaPullPagesMax; page++ {
		q := url.Values{"state": {state}, "sort": {"recentupdate"}, "limit": {strconv.Itoa(giteaPullPageSize)}, "page": {strconv.Itoa(page)}}
		var list []giteaPull
		if err := s.gitHostGet(ctx, lookup, cred, "/repos/"+path+"/pulls?"+q.Encode(), &list); err != nil {
			return nil, err
		}
		var out []domain.DeliveryMR
		for _, p := range list {
			if p.Number <= 0 || !domain.SameGitBranch(p.headBranch(), sourceBranch) || (targetBranch != "" && !domain.SameGitBranch(p.Base.Ref, targetBranch)) {
				continue
			}
			if p.Head.RepoID != 0 && p.Base.RepoID != 0 && p.Head.RepoID != p.Base.RepoID {
				continue
			}
			out = append(out, p.delivery(project))
		}
		if len(out) > 0 {
			return out, nil
		}
		// The server may cap the page size below the requested one; a page
		// shorter than the first is the last.
		if page == 1 {
			firstPage = len(list)
		}
		if len(list) == 0 || len(list) < firstPage {
			return nil, nil
		}
	}
	return nil, nil
}

// refreshGiteaDelivery reads one Gitea pull request with cred.
func (s *Service) refreshGiteaDelivery(ctx context.Context, lookup gitegress.HTTPSHostLookup, cred domain.GitHTTPCredentialSecret, project, path string, number int) (state, target string, mergedAt time.Time, err error) {
	var p giteaPull
	if err := s.gitHostGet(ctx, lookup, cred, "/repos/"+path+"/pulls/"+strconv.Itoa(number), &p); err != nil {
		return "", "", time.Time{}, err
	}
	d := p.delivery(project)
	return d.GongfengState, d.TargetBranch, p.mergedAt(), nil
}

// giteaMergeBranch merges the pull request of a gitea: project from
// sourceBranch into targetBranch as userID with a merge commit, opening it
// when none is open. The source branch is kept. It returns "" without a pull
// request when both branches point at the same commit.
func (s *Service) giteaMergeBranch(project string, userID int64, sourceBranch, targetBranch, title, description string) (string, error) {
	src, tgt := strings.TrimSpace(sourceBranch), strings.TrimSpace(targetBranch)
	if src == "" || tgt == "" {
		return "", errors.New("source and target branches are required")
	}
	if src == tgt {
		return "", nil
	}
	platform, host, path, ok := domain.ExternalMRProject(project)
	if !ok || platform != domain.GitPlatformGitea {
		return "", fmt.Errorf("invalid Gitea project %q", project)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cred, ok := s.giteaCredential(ctx, userID, host)
	if !ok {
		return "", fmt.Errorf("本轮责任人没有 %s 的 Gitea 访问令牌", host)
	}
	lookup := s.giteaHTTPSAddresses()
	title, description = mergeRequestText(src, tgt, title, description)
	// The caller pushed the work branch just before; Gitea updates the pull
	// request's head from it in the background.
	workTip := s.giteaBranchTip(ctx, lookup, cred, path, src)
	open, err := s.giteaRecentBranchPulls(ctx, lookup, cred, project, path, "open", src, tgt)
	if err != nil {
		return "", err
	}
	if len(open) == 0 {
		if workTip != "" && workTip == s.giteaBranchTip(ctx, lookup, cred, path, tgt) {
			return "", nil
		}
		var created giteaPull
		createErr := s.gitHostCall(ctx, lookup, cred, http.MethodPost, "/repos/"+path+"/pulls", map[string]any{"head": src, "base": tgt, "title": title, "body": description}, &created)
		if createErr == nil && created.Number > 0 {
			open = []domain.DeliveryMR{{IID: created.Number}}
		} else {
			// Another instance may have opened it first: Gitea allows one
			// open pull request per branch pair.
			if open, err = s.giteaRecentBranchPulls(ctx, lookup, cred, project, path, "open", src, tgt); err != nil {
				return "", err
			}
			if len(open) == 0 {
				if createErr == nil {
					createErr = errors.New("Gitea returned no pull request number")
				}
				return "", fmt.Errorf("create pull request %s → %s: %w", src, tgt, createErr)
			}
		}
	}
	number := open[0].IID
	ref := "#" + strconv.Itoa(number)
	pull, err := s.giteaMergeablePull(ctx, lookup, cred, path, number, workTip)
	if err != nil {
		return "", err
	}
	if pull.merged() {
		return ref, nil
	}
	// The work branch is kept for history even where the repository deletes
	// merged branches by default.
	merge := map[string]any{"Do": "merge", "MergeTitleField": title, "delete_branch_after_merge": false}
	if head := strings.TrimSpace(pull.Head.SHA); head != "" {
		// Newer Gitea refuses the merge when the source branch moved after
		// this read; earlier versions ignore the field.
		merge["head_commit_id"] = head
	}
	mergeErr := s.gitHostCall(ctx, lookup, cred, http.MethodPost, "/repos/"+path+"/pulls/"+strconv.Itoa(number)+"/merge", merge, nil)
	if mergeErr == nil {
		return ref, nil
	}
	// The merge may have landed although its answer was lost, or a repeated
	// request was refused because it had.
	var current giteaPull
	if err := s.gitHostGet(ctx, lookup, cred, "/repos/"+path+"/pulls/"+strconv.Itoa(number), &current); err == nil && current.merged() {
		return ref, nil
	}
	var status *gitHostStatusError
	if errors.As(mergeErr, &status) {
		switch status.Status {
		case http.StatusMethodNotAllowed:
			return "", fmt.Errorf("Gitea 拒绝合并 PR %s（HTTP 405）：可能有冲突、未满足分支保护或评审要求，或令牌账号没有合并权限", ref)
		case http.StatusConflict:
			return "", fmt.Errorf("Gitea 合并 PR %s 时遇到冲突或源分支已更新（HTTP 409）", ref)
		}
	}
	return "", fmt.Errorf("merge pull request %s: %w", ref, mergeErr)
}

// giteaMergeablePull reads pull request number until Gitea reports that it
// was merged, or that it can be merged at head when head is known, for up to
// giteaMergeableWait.
func (s *Service) giteaMergeablePull(ctx context.Context, lookup gitegress.HTTPSHostLookup, cred domain.GitHTTPCredentialSecret, path string, number int, head string) (giteaPull, error) {
	deadline := time.Now().Add(giteaMergeableWait)
	for {
		var p giteaPull
		if err := s.gitHostGet(ctx, lookup, cred, "/repos/"+path+"/pulls/"+strconv.Itoa(number), &p); err != nil {
			return giteaPull{}, err
		}
		current := head == "" || strings.TrimSpace(p.Head.SHA) == head
		switch {
		case p.merged() || (p.Mergeable && current && p.State != "closed"):
			return p, nil
		case p.State == "closed":
			return giteaPull{}, fmt.Errorf("Gitea PR #%d 已关闭，未合并", number)
		case !time.Now().Before(deadline) && !current:
			return giteaPull{}, fmt.Errorf("Gitea PR #%d 仍未更新到工作分支的最新提交 %s", number, head)
		case !time.Now().Before(deadline):
			return giteaPull{}, fmt.Errorf("Gitea 仍未确认 PR #%d 可以合并：可能有冲突、仍在检查，或标题标记为进行中", number)
		}
		select {
		case <-ctx.Done():
			return giteaPull{}, ctx.Err()
		case <-time.After(giteaMergeablePoll):
		}
	}
}

// giteaBranchTip is the commit branch points at, or "" when it cannot be
// read; callers then leave the decision to the pull request.
func (s *Service) giteaBranchTip(ctx context.Context, lookup gitegress.HTTPSHostLookup, cred domain.GitHTTPCredentialSecret, path, branch string) string {
	var out struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	segments := strings.Split(branch, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	if err := s.gitHostGet(ctx, lookup, cred, "/repos/"+path+"/branches/"+strings.Join(segments, "/"), &out); err != nil {
		return ""
	}
	return strings.TrimSpace(out.Commit.ID)
}
