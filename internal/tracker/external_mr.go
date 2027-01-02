package tracker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
)

// GitHTTPCredentialStore is implemented by a ProjectAuthStore that keeps
// users' per-host Git HTTP credentials.
type GitHTTPCredentialStore interface {
	GitHTTPCredentialForHost(ctx context.Context, userID int64, host string) (domain.GitHTTPCredentialSecret, bool)
}

type gitHTTPSAddressStore interface {
	PlatformGitHTTPSAddresses(ctx context.Context, target string) ([]netip.Addr, error)
}

func (s *Service) platformGitHTTPSLookup() gitegress.HTTPSHostLookup {
	if lookup, ok := s.projectAuth.(gitHTTPSAddressStore); ok {
		return lookup.PlatformGitHTTPSAddresses
	}
	return nil
}

// findExternalBranchMRsInto queries an HTTPS GitLab or GitHub Enterprise host
// for MRs/PRs from q.SourceBranch into q.TargetBranch using the responsible
// user's (or project owner's) configured Git HTTP credential for that host.
func (s *Service) findExternalBranchMRsInto(q domain.BranchMRQuery) ([]domain.DeliveryMR, error) {
	src, target := strings.TrimSpace(q.SourceBranch), strings.TrimSpace(q.TargetBranch)
	host, repoPath, ok := domain.ParseHTTPSRepositoryURL(q.RepositoryURL)
	if !ok {
		return nil, domain.ErrMRHostUnsupported
	}
	creds, _ := s.projectAuth.(GitHTTPCredentialStore)
	if creds == nil {
		return nil, domain.ErrMRHostUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var cred domain.GitHTTPCredentialSecret
	var found bool
	identity := ""
	if q.ResponsibleUserID > 0 {
		if c, ok := creds.GitHTTPCredentialForHost(ctx, q.ResponsibleUserID, host); ok && c.Token != "" {
			cred, found, identity = c, true, "本轮责任人的 Git 凭据"
		}
	}
	if !found {
		if local := strings.TrimSpace(q.ProjectID); local != "" && s.projectAuth != nil {
			if p, ok := s.projectAuth.Project(local); ok && p.OwnerID > 0 {
				if c, ok := creds.GitHTTPCredentialForHost(ctx, p.OwnerID, host); ok && c.Token != "" {
					cred, found, identity = c, true, "项目 "+local+" Owner 的 Git 凭据"
				}
			}
		}
	}
	if !found || cred.Token == "" || (cred.Platform != domain.GitPlatformGitLab && cred.Platform != domain.GitPlatformGitHub) {
		return nil, domain.ErrMRHostUnsupported
	}

	if cred.Platform == domain.GitPlatformGitLab {
		params := url.Values{
			"source_branch": {src},
			"target_branch": {target},
			"state":         {"all"},
			"per_page":      {"20"},
		}
		var list []struct {
			IID          int    `json:"iid"`
			WebURL       string `json:"web_url"`
			State        string `json:"state"`
			SourceBranch string `json:"source_branch"`
			TargetBranch string `json:"target_branch"`
			SHA          string `json:"sha"`
		}
		if err := s.gitHostGet(ctx, s.platformGitHTTPSLookup(), cred, "/projects/"+url.PathEscape(repoPath)+"/merge_requests?"+params.Encode(), &list); err != nil {
			return nil, fmt.Errorf("以%s查询 %s MR 失败：%w", identity, host, err)
		}
		projectKey := domain.MRProjectGitLab + host + "/" + repoPath
		var out []domain.DeliveryMR
		for _, item := range list {
			if s := strings.TrimSpace(item.SourceBranch); s != "" && !domain.SameGitBranch(s, src) {
				continue
			}
			if !domain.SameGitBranch(item.TargetBranch, target) {
				continue
			}
			rawState := item.State
			if rawState == "locked" {
				rawState = "opened"
			}
			state := normalizeMRState(rawState)
			u := strings.TrimSpace(item.WebURL)
			if u == "" {
				u = domain.GongfengMRURL(projectKey, item.IID)
			}
			out = append(out, domain.DeliveryMR{
				Project:       projectKey,
				IID:           item.IID,
				URL:           u,
				State:         state,
				GongfengState: state,
				TargetBranch:  item.TargetBranch,
				HeadSHA:       strings.TrimSpace(item.SHA),
			})
		}
		return out, nil
	}

	if strings.Count(repoPath, "/") != 1 {
		return nil, domain.ErrMRHostUnsupported
	}
	owner, _, _ := strings.Cut(repoPath, "/")
	params := url.Values{
		"state":     {"all"},
		"head":      {owner + ":" + src},
		"base":      {target},
		"per_page":  {"100"},
		"sort":      {"updated"},
		"direction": {"desc"},
	}
	var list []githubPull
	if err := s.gitHostGet(ctx, s.platformGitHTTPSLookup(), cred, "/repos/"+repoPath+"/pulls?"+params.Encode(), &list); err != nil {
		return nil, fmt.Errorf("以%s查询 %s PR 失败：%w", identity, host, err)
	}
	projectKey := domain.MRProjectGHE + host + "/" + repoPath
	if host == "github.com" {
		projectKey = "github:" + repoPath
	}
	return githubPullsInto(list, projectKey, src, target), nil
}

// refreshExternalDelivery refreshes a GitHub Enterprise PR or GitLab MR with
// the Git HTTP credential of the user who registered it. Without one the row
// is left as is: ok is false and there is no error.
func (s *Service) refreshExternalDelivery(store MRDeliveryStore, row domain.MRDeliveryState) (ok bool, err error) {
	platform, host, path, valid := domain.ExternalMRProject(row.MRProject)
	if strings.HasPrefix(row.MRProject, "github:") {
		info, ok := domain.ParseRepositoryURL("https://github.com/" + strings.TrimPrefix(row.MRProject, "github:"))
		if ok && info.Project == row.MRProject {
			platform, host, path, valid = domain.GitPlatformGitHub, "github.com", strings.TrimPrefix(row.MRProject, "github:"), true
		}
	}
	if !valid || row.MRIID <= 0 {
		return false, fmt.Errorf("invalid MR project %q", row.MRProject)
	}
	creds, _ := s.projectAuthStore().(GitHTTPCredentialStore)
	if creds == nil || row.RegisteredBy <= 0 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cred, found := creds.GitHTTPCredentialForHost(ctx, row.RegisteredBy, host)
	if !found || cred.Token == "" || cred.Platform != platform {
		return false, nil
	}
	var state, target string
	var mergedAt time.Time
	if platform == domain.GitPlatformGitLab {
		var mr struct {
			State        string     `json:"state"`
			TargetBranch string     `json:"target_branch"`
			MergedAt     *time.Time `json:"merged_at"`
		}
		if err := s.gitHostGet(ctx, store.PlatformGitHTTPSAddresses, cred, "/projects/"+url.PathEscape(path)+"/merge_requests/"+strconv.Itoa(row.MRIID), &mr); err != nil {
			return false, err
		}
		if mr.State == "locked" {
			mr.State = "opened"
		}
		state, target = normalizeMRState(mr.State), mr.TargetBranch
		if mr.MergedAt != nil && state == "merged" {
			mergedAt = mr.MergedAt.UTC()
		}
	} else {
		var p githubPull
		if err := s.gitHostGet(ctx, store.PlatformGitHTTPSAddresses, cred, "/repos/"+path+"/pulls/"+strconv.Itoa(row.MRIID), &p); err != nil {
			return false, err
		}
		d := p.delivery(row.MRProject)
		state, target, mergedAt = d.GongfengState, d.TargetBranch, p.mergedAt()
	}
	if state == "" {
		return false, fmt.Errorf("%s returned no state for %s!%d", host, row.MRProject, row.MRIID)
	}
	return true, store.UpdateMRDeliveryState(row.MRProject, row.MRIID, state, target, mergedAt, time.Now().UTC())
}

func (s *Service) gitHostGet(ctx context.Context, lookup gitegress.HTTPSHostLookup, cred domain.GitHTTPCredentialSecret, path string, out any) error {
	base, client := cred.APIBase(), gitegress.Client(lookup)
	if cred.Host == "github.com" && s.githubAPIBase != "" {
		base, client = s.githubAPIBase, http.DefaultClient
	}
	if s.gitHostAPIBase != "" {
		base, client = s.gitHostAPIBase, http.DefaultClient
	}
	if base == "" {
		return fmt.Errorf("%s has no API the platform can call", cred.Host)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set(cred.APIAuthHeader())
	if cred.Platform == domain.GitPlatformGitHub {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s request failed: %w", cred.Host, err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d; check the registering user's Git access token for this host", cred.Host, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}
