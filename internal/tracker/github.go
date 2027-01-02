package tracker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
)

type githubClient struct {
	base, path, token string
	http              *http.Client
}

func (s *Service) githubClient(project string) (*githubClient, error) {
	path := strings.TrimPrefix(project, "github:")
	info, ok := domain.ParseRepositoryURL("https://github.com/" + path)
	if !ok || info.Project != project {
		return nil, fmt.Errorf("invalid GitHub repository")
	}
	var token string
	if auth := s.projectAuthStore(); auth != nil {
		for _, repo := range auth.Repositories() {
			if repo.Provider != "github" || repo.GongfengProjectID != project {
				continue
			}
			if p, found := auth.Project(repo.ProjectID); found {
				token = s.githubTokenForUser(p.OwnerID)
			}
			break
		}
	}
	base := s.githubAPIBase
	if base == "" {
		base = "https://api.github.com"
	}
	return &githubClient{base: base, path: path, token: token, http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// githubClientForRun authenticates as the run did: its push token when set,
// else the Owner of the run's project when that project binds the repository.
// It also names the identity it chose. Issue imports pass the importing
// project and no token.
func (s *Service) githubClientForRun(project, localProjectID, gitToken string) (*githubClient, string, error) {
	g, err := s.githubClient(project)
	if err != nil {
		return nil, "", err
	}
	if token := strings.TrimSpace(gitToken); token != "" {
		g.token = token
		return g, "本轮责任人的 Git Token", nil
	}
	local := strings.TrimSpace(localProjectID)
	auth := s.projectAuthStore()
	if auth == nil || local == "" {
		return g, "首个绑定该仓库的项目 Owner 的 Git Token", nil
	}
	for _, repo := range auth.Repositories() {
		if repo.Provider != "github" || repo.GongfengProjectID != project || repo.ProjectID != local {
			continue
		}
		g.token = ""
		if p, found := auth.Project(local); found {
			g.token = s.githubTokenForUser(p.OwnerID)
		}
		return g, "项目 " + local + " Owner 的 Git Token", nil
	}
	return g, "首个绑定该仓库的项目 Owner 的 Git Token", nil
}

func (s *Service) githubTokenForUser(userID int64) string {
	if credentials, ok := s.projectAuthStore().(GitHTTPCredentialStore); ok {
		if credential, ok := credentials.GitHTTPCredentialForHost(context.Background(), userID, "github.com"); ok {
			return credential.Token
		}
	}
	return ""
}

func (g *githubClient) request(method, suffix string, input, output any) error {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequest(method, g.base+"/repos/"+g.path+suffix, body)
	if err != nil {
		return err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	r.Header.Set("Content-Type", "application/json")
	if g.token != "" {
		r.Header.Set("Authorization", "Bearer "+g.token)
	}
	res, err := g.http.Do(r)
	if err != nil {
		return fmt.Errorf("GitHub request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("GitHub returned HTTP %d; check the project owner's Git token and repository permissions", res.StatusCode)
	}
	if output == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<20))
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(output)
}

type githubPull struct {
	Number   int        `json:"number"`
	URL      string     `json:"html_url"`
	State    string     `json:"state"`
	Merged   bool       `json:"merged"`
	MergedAt *time.Time `json:"merged_at"`
	Head     struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// merged reports whether GitHub considers the pull request merged; either
// flag is enough because list responses may omit "merged".
func (p githubPull) merged() bool { return p.Merged || p.MergedAt != nil }

// ref is the "#N" reference returned to delivery callers.
func (p githubPull) ref() string { return "#" + strconv.Itoa(p.Number) }

func (p githubPull) delivery(project string) domain.DeliveryMR {
	state := "opened"
	if p.merged() {
		state = "merged"
	} else if p.State == "closed" {
		state = "closed"
	}
	return domain.DeliveryMR{Project: project, IID: p.Number, URL: domain.GongfengMRURL(project, p.Number), State: state, GongfengState: state, TargetBranch: p.Base.Ref}
}

// mergedAt is GitHub's merged_at, never the poll time; zero until merged.
func (p githubPull) mergedAt() time.Time {
	if p.MergedAt == nil {
		return time.Time{}
	}
	return p.MergedAt.UTC()
}

func (g *githubClient) findPull(branch, target string) (githubPull, bool, error) {
	list, err := g.listPulls(branch, target)
	if err != nil {
		return githubPull{}, false, err
	}
	var historical githubPull
	found := false
	for _, p := range list {
		if p.Head.Ref != branch || (target != "" && p.Base.Ref != target) {
			continue
		}
		if p.State == "open" {
			return p, true, nil
		}
		// A comment can make an old merged PR the most recently updated
		// result for a reused branch. Prefer its current open PR, retaining
		// the newest historical result only when no open match exists.
		if !found {
			historical, found = p, true
		}
	}
	return historical, found, nil
}

// listPulls returns the pulls from branch (and into target when set), most
// recently updated first.
func (g *githubClient) listPulls(branch, target string) ([]githubPull, error) {
	q := url.Values{"state": {"all"}, "head": {strings.Split(g.path, "/")[0] + ":" + branch}, "per_page": {"100"}, "sort": {"updated"}, "direction": {"desc"}}
	if target != "" {
		q.Set("base", target)
	}
	var list []githubPull
	if err := g.request("GET", "/pulls?"+q.Encode(), nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func githubPullsInto(pulls []githubPull, project, branch, target string) []domain.DeliveryMR {
	var out []domain.DeliveryMR
	for _, p := range pulls {
		if p.Head.Ref != branch || p.Base.Ref != target {
			continue
		}
		mr := p.delivery(project)
		mr.HeadSHA = strings.TrimSpace(p.Head.SHA)
		out = append(out, mr)
	}
	return out
}

func (s *Service) githubFindBranch(project, branch string) (domain.DeliveryMR, bool, error) {
	g, err := s.githubClient(project)
	if err != nil {
		return domain.DeliveryMR{}, false, err
	}
	p, ok, err := g.findPull(branch, "")
	if err != nil || !ok {
		return domain.DeliveryMR{}, ok, err
	}
	return p.delivery(project), true, nil
}

func (s *Service) githubMergeBranch(project, branch, target, title, description string) (string, error) {
	if branch == "" {
		return "", fmt.Errorf("source branch is required")
	}
	if branch == target {
		return "", nil
	}
	g, err := s.githubClient(project)
	if err != nil {
		return "", err
	}
	p, found, err := g.findPull(branch, target)
	if err != nil {
		return "", err
	}
	if found && p.merged() {
		return p.ref(), nil
	}
	if !found || p.State == "closed" {
		if target == "" {
			return "", ErrNoOpenMR
		}
		if title == "" {
			title = "LoopForge: " + branch + " → " + target
		}
		if err := g.request("POST", "/pulls", map[string]any{"head": branch, "base": target, "title": title, "body": description}, &p); err != nil {
			return "", err
		}
	}
	var result struct {
		Merged bool `json:"merged"`
	}
	if err := g.request("PUT", "/pulls/"+strconv.Itoa(p.Number)+"/merge", map[string]any{"merge_method": "merge", "sha": p.Head.SHA}, &result); err != nil {
		return "", err
	}
	if !result.Merged {
		return "", fmt.Errorf("GitHub did not merge pull request #%d", p.Number)
	}
	return p.ref(), nil
}

// pullGitHubIssues imports into repo.ProjectID as that project's Owner, like
// Gongfeng imports use the project's own binding. Borrowing the token of
// whichever project bound the same repository first would import private
// issues for projects whose Owner has no access, and break the import of
// projects whose Owner does.
func (s *Service) pullGitHubIssues(store IssueStoreAdapter, repo domain.Repository) (int, error) {
	g, _, err := s.githubClientForRun(repo.GongfengProjectID, repo.ProjectID, "")
	if err != nil {
		return 0, err
	}
	count := 0
	for page := 1; page <= 100; page++ {
		var list []struct {
			ID          int64           `json:"id"`
			Number      int             `json:"number"`
			Title       string          `json:"title"`
			Body        string          `json:"body"`
			State       string          `json:"state"`
			URL         string          `json:"html_url"`
			CreatedAt   time.Time       `json:"created_at"`
			PullRequest json.RawMessage `json:"pull_request"`
		}
		if err := g.request("GET", "/issues?state=all&per_page=100&page="+strconv.Itoa(page), nil, &list); err != nil {
			return count, err
		}
		for _, item := range list {
			if len(item.PullRequest) > 0 {
				continue
			}
			existing, found := findGitHubIssue(store, repo, item.Number, item.ID)
			id := fmt.Sprintf("gh-%s-%d", repo.ID, item.Number)
			if found {
				id = existing.ID
			} else {
				id = githubIssueID(store, repo, item.Number, item.ID)
				if id == "" {
					log.Printf("sync github issue %s#%d: no free local ID", repo.ID, item.Number)
					continue
				}
			}
			issue := domain.Issue{ID: id, Number: item.Number, ProjectID: repo.ProjectID, RepositoryID: repo.ID, BaseBranch: repo.DefaultBranch, Kind: "issue", Title: item.Title, Description: item.Body, Priority: "medium", Source: "github", Status: gongfengStateToStatus(item.State), CreatedAt: item.CreatedAt, UpdatedAt: time.Now().UTC(), ExternalRef: &domain.ExternalRef{Source: "github", ExternalID: strconv.FormatInt(item.ID, 10), ExternalIID: item.Number, ExternalURL: item.URL, ExternalState: item.State, ExternalType: "issue", SyncedAt: time.Now().UTC()}}
			issue.ExternalRef.SourceContentHash = githubBodyHash(item.Body)
			if item.State == "open" {
				issue.Status = "todo"
			}
			if item.State == "closed" {
				issue.CloseSource = "external"
			}
			if found {
				applyExistingIssue(&issue, existing)
				if existing.Clarification.Status != "" || (existing.ExternalRef != nil && githubBodyHash(existing.Description) != existing.ExternalRef.SourceContentHash) {
					issue.Description = existing.Description
				}
			}
			if err := store.PutIssue(issue); err != nil {
				return count, err
			}
			count++
		}
		if len(list) < 100 {
			return count, nil
		}
	}
	return count, fmt.Errorf("GitHub import exceeded 100 pages; narrow the repository scope")
}

func githubBodyHash(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }

// findGitHubIssue matches only a record belonging to the repository's current
// project and remote. It uses scoped primary-key lookups for the deterministic
// IDs this importer can produce rather than loading every issue in the store.
func findGitHubIssue(store IssueStoreAdapter, repo domain.Repository, number int, remoteID int64) (domain.Issue, bool) {
	for _, id := range githubIssueCandidates(repo, number, remoteID) {
		issue, ok := store.Issue(id)
		if !ok || issue.Source != "github" || !sameGitHubRepo(issue, repo, number, remoteID) {
			continue
		}
		return issue, true
	}
	return domain.Issue{}, false
}

func githubIssueCandidates(repo domain.Repository, number int, remoteID int64) []string {
	projectID := strings.TrimSpace(repo.ProjectID)
	repoID := strings.TrimSpace(repo.ID)
	candidates := []string{
		fmt.Sprintf("gh-%s-%d", repoID, number),
		fmt.Sprintf("gh-%s-%s-%d", projectID, repoID, number),
	}
	if remoteID > 0 {
		candidates = append(candidates,
			fmt.Sprintf("gh-%s-%s-%d", projectID, repoID, remoteID),
			fmt.Sprintf("gh-%s-%s-%d-%d", projectID, repoID, remoteID, number),
		)
	}
	return candidates
}

// githubIssueID keeps the historic repository-scoped ID when free and falls
// back to project-scoped variants when a rebound repository ID already belongs
// to another project.
func githubIssueID(store IssueStoreAdapter, repo domain.Repository, number int, remoteID int64) string {
	for _, id := range githubIssueCandidates(repo, number, remoteID) {
		if _, occupied := store.Issue(id); !occupied {
			return id
		}
	}
	return ""
}

func sameGitHubRepo(issue domain.Issue, repo domain.Repository, number int, remoteID int64) bool {
	if number <= 0 || strings.TrimSpace(repo.ID) == "" {
		return false
	}
	if strings.TrimSpace(issue.ProjectID) != strings.TrimSpace(repo.ProjectID) {
		return false
	}
	repoID := strings.TrimSpace(issue.RepositoryID)
	if repoID != "" && repoID != repo.ID {
		return false
	}
	issueNumber := 0
	if issue.ExternalRef != nil && issue.ExternalRef.ExternalIID > 0 {
		issueNumber = issue.ExternalRef.ExternalIID
	} else if issue.Number > 0 {
		issueNumber = issue.Number
	} else if i := strings.LastIndex(issue.ID, "-"); i >= 0 {
		issueNumber, _ = strconv.Atoi(issue.ID[i+1:])
	}
	if issueNumber != number {
		return false
	}
	issueRemoteID := githubIssueRemoteID(issue)
	if remoteID > 0 && issueRemoteID > 0 {
		return remoteID == issueRemoteID
	}
	want := githubRepoIdentity(repo)
	if issue.ExternalRef != nil {
		if fromURL := githubRepoPathFromURL(issue.ExternalRef.ExternalURL); fromURL != "" {
			if want != "" {
				return strings.EqualFold(fromURL, want)
			}
		}
	}
	if repoID != "" {
		return repoID == repo.ID
	}
	return false
}

func githubIssueRemoteID(issue domain.Issue) int64 {
	if issue.ExternalRef == nil {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimSpace(issue.ExternalRef.ExternalID), 10, 64)
	if id <= 0 {
		return 0
	}
	return id
}

func githubRepoIdentity(repo domain.Repository) string {
	if project := strings.TrimSpace(repo.GongfengProjectID); project != "" {
		if strings.HasPrefix(project, "github:") {
			return strings.Trim(strings.ToLower(strings.TrimPrefix(project, "github:")), "/")
		}
		if path := githubRepoPathFromURL(project); path != "" {
			return strings.ToLower(path)
		}
		return strings.Trim(strings.ToLower(project), "/")
	}
	if web := githubRepoPathFromURL(repo.WebURL); web != "" {
		return strings.ToLower(web)
	}
	if clone := githubRepoPathFromURL(repo.CloneURL); clone != "" {
		return strings.ToLower(clone)
	}
	return ""
}

func githubRepoPathFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
}

func (s *Service) refreshGitHubDelivery(store MRDeliveryStore, project string, number int) error {
	g, err := s.githubClient(project)
	if err != nil {
		return err
	}
	var p githubPull
	if err := g.request("GET", "/pulls/"+strconv.Itoa(number), nil, &p); err != nil {
		return err
	}
	d := p.delivery(project)
	return store.UpdateMRDeliveryState(project, number, d.GongfengState, d.TargetBranch, p.mergedAt(), time.Now().UTC())
}
