package tracker

import (
	"context"
	"fmt"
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

type giteaPullBranch struct {
	Ref    string `json:"ref"`
	Label  string `json:"label"`
	SHA    string `json:"sha"`
	RepoID int64  `json:"repo_id"`
}

type giteaPull struct {
	Number   int             `json:"number"`
	State    string          `json:"state"`
	Merged   bool            `json:"merged"`
	MergedAt *time.Time      `json:"merged_at"`
	Head     giteaPullBranch `json:"head"`
	Base     giteaPullBranch `json:"base"`
}

func (p giteaPull) delivery(project string) domain.DeliveryMR {
	state := "opened"
	if p.Merged || p.MergedAt != nil {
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
