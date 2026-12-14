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
	"unicode/utf8"

	"agentflow/internal/domain"
)

// GitLab uses a fixed numeric project ID and project-local issue IID. No
// request-controlled hostname, namespace, token or filter is accepted.
type GitLabConnection struct {
	BaseURL   string
	ProjectID int64
	Token     string
	WriteBack bool
	project   string
}

func GitLabForProject(projectID string) (GitLabConnection, error) {
	var empty GitLabConnection
	g, err := trackerBinding[GitLabConnection]("AGENTFLOW_GITLAB_CONNECTIONS_FILE", projectID)
	if err != nil {
		return empty, err
	}
	g.project = projectID
	g.BaseURL = strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	if !validTrackerURL(g.BaseURL) || g.ProjectID <= 0 || strings.TrimSpace(g.Token) == "" {
		return empty, ErrTrackerConfig
	}
	return g, nil
}

type gitlabIssue struct {
	ID           int64           `json:"id"`
	IID          int64           `json:"iid"`
	ProjectID    int64           `json:"project_id"`
	Title        string          `json:"title"`
	Description  json.RawMessage `json:"description"`
	URL          string          `json:"web_url"`
	State        string          `json:"state"`
	Updated      time.Time       `json:"updated_at"`
	Confidential bool            `json:"confidential"`
}

func (g GitLabConnection) request(ctx context.Context, method, path, etag string, payload []byte, dst any) (http.Header, error) {
	endpoint := fmt.Sprintf("%s/api/v4/projects/%d/issues%s", g.BaseURL, g.ProjectID, path)
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrTrackerConfig
	}
	req.Header.Set("PRIVATE-TOKEN", g.Token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if etag != "" && !strings.HasPrefix(etag, "W/") {
		req.Header.Set("If-Match", etag)
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if method == http.MethodPut {
			return nil, ErrPushUnverified
		}
		return nil, ErrTrackerAccess
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 401, 403:
		return nil, ErrTrackerAuth
	case 404, 409, 412:
		return nil, ErrTrackerChanged
	case 429:
		return nil, ErrTrackerThrottle
	default:
		if method == http.MethodPut {
			if resp.StatusCode == 400 || resp.StatusCode == 422 {
				return nil, ErrPushRejected
			}
			return nil, ErrPushUnverified
		}
		return nil, ErrTrackerAccess
	}
	if dst != nil {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
		if err != nil || len(data) > 8<<20 || json.Unmarshal(data, dst) != nil {
			return nil, ErrTrackerAccess
		}
	}
	return resp.Header, nil
}

func (g GitLabConnection) decode(row gitlabIssue) (TrackerItem, error) {
	var empty TrackerItem
	var body string
	key := strconv.FormatInt(row.IID, 10)
	title := strings.TrimSpace(row.Title)
	u, err := url.Parse(row.URL)
	if err != nil || !validTrackerURL(row.URL) || !strings.HasPrefix(row.URL, g.BaseURL+"/") || !strings.HasSuffix(u.Path, "/issues/"+key) ||
		row.Confidential || row.ProjectID != g.ProjectID || row.ID <= 0 || row.IID <= 0 || title == "" || utf8.RuneCountInString(title) > 255 || row.Updated.IsZero() ||
		json.Unmarshal(row.Description, &body) != nil || len(body) > 256<<10 {
		return empty, ErrTrackerAccess
	}
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	id := "gitlab-" + trackerDigest(g.project, g.BaseURL, strconv.FormatInt(g.ProjectID, 10), strconv.FormatInt(row.ID, 10))[:32]
	stamp := row.Updated.UTC().Format(time.RFC3339Nano)
	hash := domain.TrackerBodyHash(title, body)
	ref := &domain.ExternalRef{Source: "gitlab", ExternalID: key, ExternalURL: row.URL, ExternalState: row.State, ExternalType: "issue", Imported: true, ProviderUpdatedAt: row.Updated.UTC(), SourceContentHash: hash, SyncedAt: time.Now().UTC()}
	issue := domain.Issue{ID: id, ProjectID: g.project, Title: title, Description: body, Source: "gitlab", Kind: "requirement", Status: "backlog", Priority: "medium", SkipDefaultRepository: true, SOPMode: domain.IssueSOPNone, AutomationState: "ignored", ExternalRef: ref}
	return TrackerItem{TrackerSelection{key, trackerDigest(id, key, stamp, hash, row.URL, row.State)}, title, row.State, stamp, row.URL, issue}, nil
}

func (g GitLabConnection) read(ctx context.Context, key string) (fieldSnapshot, error) {
	var empty fieldSnapshot
	if !trackerNumber.MatchString(key) {
		return empty, ErrTrackerQuery
	}
	var row gitlabIssue
	hdr, err := g.request(ctx, http.MethodGet, "/"+key, "", nil, &row)
	if err != nil {
		return empty, err
	}
	item, err := g.decode(row)
	if err != nil {
		return empty, err
	}
	if item.Key != key {
		return empty, ErrTrackerChanged
	}
	return fieldSnapshot{item: item, id: key, scope: "gitlab", validateBody: validateGitLabBody, etag: hdr.Get("ETag"), raw: row.Description}, nil
}

func (g GitLabConnection) Search(ctx context.Context, keys []string, cursor string) (TrackerPage, error) {
	page := TrackerPage{ProjectKey: strconv.FormatInt(g.ProjectID, 10), Items: []TrackerItem{}}
	if len(keys) > 25 || len(keys) > 0 && cursor != "" {
		return page, ErrTrackerQuery
	}
	if len(keys) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		for _, key := range keys {
			item, err := g.read(ctx, strings.TrimPrefix(key, "#"))
			if err != nil {
				return TrackerPage{}, err
			}
			page.Items = append(page.Items, item.item)
		}
		return page, nil
	}
	if cursor == "" {
		cursor = "1"
	}
	n, err := strconv.Atoi(cursor)
	if err != nil || n <= 0 || n > 100000 || cursor != strconv.Itoa(n) {
		return page, ErrTrackerQuery
	}
	var rows []gitlabIssue
	hdr, err := g.request(ctx, http.MethodGet, "?scope=all&state=all&confidential=false&order_by=updated_at&sort=desc&per_page=25&page="+cursor, "", nil, &rows)
	if err != nil {
		return page, err
	}
	if rows == nil || len(rows) > 25 {
		return page, ErrTrackerAccess
	}
	seen := map[int64]bool{}
	for _, row := range rows {
		if row.Confidential {
			continue
		}
		if seen[row.IID] {
			return TrackerPage{}, ErrTrackerAccess
		}
		seen[row.IID] = true
		item, err := g.decode(row)
		if err != nil {
			return TrackerPage{}, err
		}
		page.Items = append(page.Items, item)
	}
	if hdr.Get("X-Next-Page") == strconv.Itoa(n+1) && n < 100000 {
		page.Next = strconv.Itoa(n + 1)
	}
	return page, nil
}

func (g GitLabConnection) latest(ctx context.Context, local domain.Issue) (fieldSnapshot, error) {
	var empty fieldSnapshot
	if !g.WriteBack {
		return empty, ErrPushDisabled
	}
	ref := local.ExternalRef
	if local.Source != "gitlab" || local.ProjectID != g.project || ref == nil || ref.Source != "gitlab" || !ref.Imported || ref.SourceContentHash == "" {
		return empty, ErrPushConflict
	}
	snap, err := g.read(ctx, ref.ExternalID)
	if err != nil {
		return empty, err
	}
	if snap.item.Issue.ID != local.ID || snap.item.URL != ref.ExternalURL || snap.item.Issue.ExternalRef.ProviderUpdatedAt.Before(ref.ProviderUpdatedAt) {
		return empty, ErrPushConflict
	}
	return snap, nil
}

// GitLab can run quick actions contained in descriptions. Reject command
// lines so field edits cannot silently change state or assignees.
func validateGitLabBody(body string) error {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "/") {
			return ErrPushRejected
		}
	}
	return nil
}

func (g GitLabConnection) put(ctx context.Context, snapshot fieldSnapshot, plan PushPreview) error {
	fields := map[string]string{}
	for _, change := range plan.Changes {
		if change.Field != "title" && change.Field != "description" {
			return ErrPushRejected
		}
		fields[change.Field] = change.After
	}
	payload, err := json.Marshal(fields)
	if err != nil {
		return ErrPushRejected
	}
	_, err = g.request(ctx, http.MethodPut, "/"+snapshot.id, snapshot.etag, payload, nil)
	return err
}
