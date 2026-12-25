package tracker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
)

// codeupClient talks to the Aliyun Yunxiao Codeup central-station OpenAPI. It
// mirrors githubClient: the token is the project owner's per-host HTTPS Git
// credential for codeup.aliyun.com (the PAT doubles as the API token), and the
// repository is addressed by its URL-encoded full path orgId/group/repo.
type codeupClient struct {
	base, org, repoPath, token string
	http                       *http.Client
	repoID                     int // cached integer repository id resolved on first write/list
}

func (s *Service) codeupClient(project string) (*codeupClient, error) {
	org, repoPath, ok := domain.ParseCodeupProject(project)
	if !ok {
		return nil, fmt.Errorf("invalid Codeup repository")
	}
	var token string
	if s.projectAuth != nil {
		for _, repo := range s.projectAuth.Repositories() {
			if repo.Provider != domain.RepositoryProviderCodeup || repo.GongfengProjectID != project {
				continue
			}
			if p, found := s.projectAuth.Project(repo.ProjectID); found {
				token = s.codeupTokenForUser(p.OwnerID)
			}
			break
		}
	}
	base := s.codeupAPIBase
	if base == "" {
		base = domain.CodeupAPIBase
	}
	return &codeupClient{base: base, org: org, repoPath: repoPath, token: token, http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// codeupClientForRun authenticates as the run did: its push token when set,
// else the Owner of the run's project when that project binds the repository.
func (s *Service) codeupClientForRun(project, localProjectID, gitToken string) (*codeupClient, string, error) {
	c, err := s.codeupClient(project)
	if err != nil {
		return nil, "", err
	}
	if token := strings.TrimSpace(gitToken); token != "" {
		c.token = token
		return c, "本轮责任人的 Git Token", nil
	}
	local := strings.TrimSpace(localProjectID)
	if s.projectAuth == nil || local == "" {
		return c, "首个绑定该仓库的项目 Owner 的 Git Token", nil
	}
	for _, repo := range s.projectAuth.Repositories() {
		if repo.Provider != domain.RepositoryProviderCodeup || repo.GongfengProjectID != project || repo.ProjectID != local {
			continue
		}
		c.token = ""
		if p, found := s.projectAuth.Project(local); found {
			c.token = s.codeupTokenForUser(p.OwnerID)
		}
		return c, "项目 " + local + " Owner 的 Git Token", nil
	}
	return c, "首个绑定该仓库的项目 Owner 的 Git Token", nil
}

func (s *Service) codeupTokenForUser(userID int64) string {
	if credentials, ok := s.projectAuth.(GitHTTPCredentialStore); ok {
		if credential, ok := credentials.GitHTTPCredentialForHost(context.Background(), userID, domain.CodeupRepoHost); ok {
			return credential.Token
		}
	}
	return ""
}

func (c *codeupClient) request(method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return err
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		r.Header.Set("x-yunxiao-token", c.token)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("Codeup request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Codeup returned HTTP %d; check the project owner's Codeup token and repository permissions", res.StatusCode)
	}
	if output == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<20))
		return err
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(output)
}

func (c *codeupClient) repoPathEscape() string { return url.PathEscape(c.repoPath) }

// repositoryID resolves the integer repository id the create/list APIs require.
// The repositoryId path parameter accepts the URL-encoded full path, so no
// separate lookup table is needed; the result is cached for the client's life.
func (c *codeupClient) repositoryID() (int, error) {
	if c.repoID != 0 {
		return c.repoID, nil
	}
	var repo struct {
		ID int `json:"id"`
	}
	if err := c.request("GET", "/oapi/v1/codeup/organizations/"+c.org+"/repositories/"+c.repoPathEscape(), nil, &repo); err != nil {
		return 0, err
	}
	if repo.ID == 0 {
		return 0, fmt.Errorf("Codeup repository %s has no id", c.repoPath)
	}
	c.repoID = repo.ID
	return repo.ID, nil
}

// codeupChangeRequest is one merge request (变更) in a Codeup repository.
type codeupChangeRequest struct {
	LocalID         int    `json:"localId"`
	State           string `json:"state"`
	Status          string `json:"status"`
	DetailURL       string `json:"detailUrl"`
	WebURL          string `json:"webUrl"`
	SourceBranch    string `json:"sourceBranch"`
	TargetBranch    string `json:"targetBranch"`
	MergedRevision  string `json:"mergedRevision"`
	ProjectID       int    `json:"projectId"`
	SourceProjectID int    `json:"sourceProjectId"`
	TargetProjectID int    `json:"targetProjectId"`
	Title           string `json:"title"`
}

// codeupMRState maps the Codeup change-request status onto the platform's
// opened/merged/closed delivery vocabulary.
func codeupMRState(state string) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "UNDER_DEV", "UNDER_REVIEW", "TO_BE_MERGED":
		return "opened"
	case "MERGED":
		return "merged"
	case "CLOSED":
		return "closed"
	default:
		return ""
	}
}

// ref is the "!N" reference returned to delivery callers (localId is per-repo).
func (cr codeupChangeRequest) ref() string { return "!" + strconv.Itoa(cr.LocalID) }

func (cr codeupChangeRequest) webURL(project string) string {
	if u := strings.TrimSpace(cr.DetailURL); u != "" {
		return u
	}
	if u := strings.TrimSpace(cr.WebURL); u != "" {
		return u
	}
	return domain.GongfengMRURL(project, cr.LocalID)
}

// 列表用 state，详情用 status。mergedRevision 是合并提交，不能用作源分支提交。
func (cr codeupChangeRequest) delivery(project string) domain.DeliveryMR {
	state := codeupMRState(cr.State)
	if cr.State == "" {
		state = codeupMRState(cr.Status)
	}
	return domain.DeliveryMR{
		Project:       project,
		IID:           cr.LocalID,
		URL:           cr.webURL(project),
		State:         state,
		GongfengState: state,
		TargetBranch:  strings.TrimSpace(cr.TargetBranch),
	}
}

// listChangeRequests lists the repository's change requests, most recently
// updated first. The central-station list endpoint is organization-scoped and
// filters by projectIds/state only, so source/target branch matching is done by
// the caller. An empty state queries every status.
func (c *codeupClient) listChangeRequests(state string) ([]codeupChangeRequest, error) {
	id, err := c.repositoryID()
	if err != nil {
		return nil, err
	}
	var out []codeupChangeRequest
	for page := 1; page <= 20; page++ {
		q := url.Values{"projectIds": {strconv.Itoa(id)}, "perPage": {"100"}, "page": {strconv.Itoa(page)}, "orderBy": {"updated_at"}, "sort": {"desc"}}
		if state != "" {
			q.Set("state", state)
		}
		var list []codeupChangeRequest
		if err := c.request("GET", "/oapi/v1/codeup/organizations/"+c.org+"/changeRequests?"+q.Encode(), nil, &list); err != nil {
			return nil, err
		}
		// 组织级查询也会返回来自 fork 的请求。两个仓库都必须与本次任务相符。
		for _, cr := range list {
			if cr.LocalID > 0 && cr.SourceProjectID == id && cr.TargetProjectID == id {
				out = append(out, cr)
			}
		}
		if len(list) < 100 {
			break
		}
	}
	return out, nil
}

func (c *codeupClient) createChangeRequest(sourceBranch, targetBranch, title, description string) (codeupChangeRequest, error) {
	id, err := c.repositoryID()
	if err != nil {
		return codeupChangeRequest{}, err
	}
	body := map[string]any{
		"sourceBranch":    sourceBranch,
		"targetBranch":    targetBranch,
		"title":           title,
		"sourceProjectId": id,
		"targetProjectId": id,
	}
	if strings.TrimSpace(description) != "" {
		body["description"] = description
	}
	var cr codeupChangeRequest
	if err := c.request("POST", "/oapi/v1/codeup/organizations/"+c.org+"/repositories/"+c.repoPathEscape()+"/changeRequests", body, &cr); err != nil {
		return codeupChangeRequest{}, err
	}
	return cr, nil
}

// mergeChangeRequest merges with a merge commit (no-fast-forward) and keeps the
// source branch, matching the Gongfeng/GitHub delivery convention.
func (c *codeupClient) mergeChangeRequest(localID int, message string) error {
	body := map[string]any{
		"mergeType":          "no-fast-forward",
		"removeSourceBranch": false,
	}
	if strings.TrimSpace(message) != "" {
		body["mergeMessage"] = message
	}
	return c.request("POST", c.changeRequestPath(localID)+"/merge", body, nil)
}

// Git 分支名区分大小写，优先选择仍可合并的请求。
func pickCodeupBranchMR(items []codeupChangeRequest, branch, target string) (codeupChangeRequest, bool) {
	var best codeupChangeRequest
	bestRank := 0
	for _, cr := range items {
		if cr.SourceBranch != branch || (target != "" && cr.TargetBranch != target) {
			continue
		}
		var rank int
		switch codeupMRState(cr.State) {
		case "opened":
			rank = 3
		case "merged":
			rank = 2
		case "closed":
			rank = 1
		default:
			continue
		}
		if rank > bestRank || (rank == bestRank && cr.LocalID > best.LocalID) {
			best, bestRank = cr, rank
		}
	}
	return best, bestRank > 0
}

func (c *codeupClient) changeRequestPath(localID int) string {
	return "/oapi/v1/codeup/organizations/" + c.org + "/repositories/" + c.repoPathEscape() + "/changeRequests/" + strconv.Itoa(localID)
}

// 版本列表同时包含目标分支和源分支，按源分支版本号取最后一次提交。
func (c *codeupClient) sourceHead(localID int) (string, error) {
	var patches []struct {
		Type     string `json:"relatedMergeItemType"`
		Version  int    `json:"versionNo"`
		CommitID string `json:"commitId"`
	}
	if err := c.request(http.MethodGet, c.changeRequestPath(localID)+"/diffs/patches", nil, &patches); err != nil {
		return "", err
	}
	version, head := -1, ""
	for _, patch := range patches {
		if patch.Type == "MERGE_SOURCE" && patch.Version > version {
			version, head = patch.Version, strings.TrimSpace(patch.CommitID)
		}
	}
	if head == "" {
		return "", fmt.Errorf("无法核验云效 MR !%d 的源提交", localID)
	}
	return head, nil
}

// 来源分支可在合并后继续推送。仅当目标已包含当前源分支时，才复用旧记录。
func (c *codeupClient) branchAlreadyMerged(source, target string) (bool, error) {
	query := url.Values{"from": {target}, "to": {source}, "sourceType": {"branch"}, "targetType": {"branch"}, "straight": {"false"}}
	path := "/oapi/v1/codeup/organizations/" + c.org + "/repositories/" + c.repoPathEscape() + "/compares?" + query.Encode()
	var comparison struct {
		Commits []struct{} `json:"commits"`
	}
	if err := c.request(http.MethodGet, path, nil, &comparison); err != nil {
		return false, err
	}
	if comparison.Commits == nil {
		return false, fmt.Errorf("无法核验云效分支 %s 到 %s 的提交差异", source, target)
	}
	return len(comparison.Commits) == 0, nil
}

func (s *Service) codeupFindBranch(project, branch string) (domain.DeliveryMR, bool, error) {
	c, err := s.codeupClient(project)
	if err != nil {
		return domain.DeliveryMR{}, false, err
	}
	list, err := c.listChangeRequests("")
	if err != nil {
		return domain.DeliveryMR{}, false, err
	}
	cr, ok := pickCodeupBranchMR(list, branch, "")
	if !ok {
		return domain.DeliveryMR{}, false, nil
	}
	return cr.delivery(project), true, nil
}

func (s *Service) codeupMergeBranch(project, branch, target, title, description string) (string, error) {
	if branch == "" {
		return "", fmt.Errorf("source branch is required")
	}
	if branch == target {
		return "", nil
	}
	c, err := s.codeupClient(project)
	if err != nil {
		return "", err
	}
	list, err := c.listChangeRequests("opened")
	if err != nil {
		return "", err
	}
	cr, found := pickCodeupBranchMR(list, branch, target)
	if !found || codeupMRState(cr.State) != "opened" {
		if target == "" {
			return "", ErrNoOpenMR
		}
		history, err := c.listChangeRequests("merged")
		if err != nil {
			return "", err
		}
		if previous, ok := pickCodeupBranchMR(history, branch, target); ok && codeupMRState(previous.State) == "merged" {
			landed, err := c.branchAlreadyMerged(branch, target)
			if err != nil {
				return "", err
			}
			if landed {
				return previous.ref(), nil
			}
		}
		if strings.TrimSpace(title) == "" {
			title = "LoopForge: " + branch + " → " + target
		}
		cr, err = c.createChangeRequest(branch, target, title, description)
		if err != nil {
			return "", err
		}
	}
	if cr.LocalID <= 0 || cr.SourceProjectID != c.repoID || cr.TargetProjectID != c.repoID || cr.SourceBranch != branch || (target != "" && cr.TargetBranch != target) {
		return "", fmt.Errorf("云效返回的合并请求与当前仓库或分支不匹配")
	}
	if err := c.mergeChangeRequest(cr.LocalID, title); err != nil {
		return "", fmt.Errorf("merge MR !%d: %w", cr.LocalID, err)
	}
	return cr.ref(), nil
}

func (s *Service) codeupFindBranchMRsInto(q domain.BranchMRQuery) ([]domain.DeliveryMR, error) {
	project := strings.TrimSpace(q.RemoteProject)
	src, target := strings.TrimSpace(q.SourceBranch), strings.TrimSpace(q.TargetBranch)
	c, identity, err := s.codeupClientForRun(project, q.ProjectID, q.GitToken)
	if err != nil {
		return nil, err
	}
	list, err := c.listChangeRequests("")
	if err != nil {
		return nil, fmt.Errorf("以%s查询云效失败：%w", identity, err)
	}
	var out []domain.DeliveryMR
	hasOpen := false
	for _, cr := range list {
		if cr.SourceBranch != src || cr.TargetBranch != target {
			continue
		}
		mr := cr.delivery(project)
		if mr.State == "opened" {
			hasOpen = true
		}
		out = append(out, mr)
	}
	// 当前已有开放请求时，门禁不需要查询历史合并请求的所有版本。
	if !hasOpen {
		for i := range out {
			if out[i].State != "merged" {
				continue
			}
			out[i].HeadSHA, err = c.sourceHead(out[i].IID)
			if err != nil {
				return nil, fmt.Errorf("核验云效 MR !%d 失败：%w", out[i].IID, err)
			}
		}
	}
	return out, nil
}

// 直接按仓库和局部编号查询，避免每条历史记录都重新分页扫描整个组织。
func (s *Service) refreshCodeupDelivery(store MRDeliveryStore, project string, localID int) error {
	c, err := s.codeupClient(project)
	if err != nil {
		return err
	}
	var cr codeupChangeRequest
	if err := c.request(http.MethodGet, c.changeRequestPath(localID), nil, &cr); err != nil {
		return err
	}
	d := cr.delivery(project)
	if cr.LocalID != localID || d.GongfengState == "" || d.TargetBranch == "" {
		return fmt.Errorf("云效 MR !%d 的详情不完整或编号不匹配", localID)
	}
	// 详情没有合并时间。保留已有时间，不用更新时间或查询时间代替。
	return store.UpdateMRDeliveryState(project, localID, d.GongfengState, d.TargetBranch, time.Time{}, time.Now().UTC())
}
