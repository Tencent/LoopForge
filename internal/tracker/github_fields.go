package tracker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
)

type githubIssue struct {
	ID          int64           `json:"id"`
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	URL         string          `json:"html_url"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	PullRequest json.RawMessage `json:"pull_request,omitempty"`
}

func (g githubIssue) issue(repo domain.Repository) domain.Issue {
	now := time.Now().UTC()
	ref := &domain.ExternalRef{Source: "github", ExternalID: strconv.FormatInt(g.ID, 10), ExternalIID: g.Number, ExternalURL: g.URL,
		ExternalState: g.State, ExternalType: "issue", SyncedAt: now, Imported: true, ProviderUpdatedAt: g.UpdatedAt,
		SourceContentHash: domain.TrackerBodyHash(g.Title, g.Body)}
	v := domain.Issue{ID: fmt.Sprintf("gh-%s-%d", repo.ID, g.Number), Number: g.Number, ProjectID: repo.ProjectID, RepositoryID: repo.ID, BaseBranch: repo.DefaultBranch, Kind: "issue", Title: g.Title, Description: g.Body, Priority: "medium", Source: "github", Status: "todo", CreatedAt: g.CreatedAt, UpdatedAt: now, ExternalRef: ref}
	if g.State == "closed" {
		v.Status = "closed"
		v.CloseSource = "external"
	}
	return v
}

// githubFields is opt-in and unrelated to the credential used to clone or
// merge code. Keys are local repository IDs. Only the operator can bind a
// remote path. The network destination never comes from the issue URL.
type githubFields struct {
	Repositories  map[string]string `json:"repositories"`
	WriteBack     bool              `json:"writeBack"`
	Token         string            `json:"token"`
	project, base string
}

var githubSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_.-]{1,100}$`)

func githubWriter(projectID string) (FieldConnector, error) {
	cfg, err := trackerBinding[githubFields]("AGENTFLOW_GITHUB_ISSUE_CONNECTIONS_FILE", projectID)
	if err != nil {
		return nil, err
	}
	if !cfg.WriteBack {
		return nil, ErrPushDisabled
	}
	if len(cfg.Repositories) == 0 || strings.TrimSpace(cfg.Token) == "" {
		return nil, ErrTrackerConfig
	}
	for id, path := range cfg.Repositories {
		if strings.TrimSpace(id) == "" || !githubSlug.MatchString(path) || strings.HasSuffix(path, "/.") || strings.HasSuffix(path, "/..") {
			return nil, ErrTrackerConfig
		}
	}
	cfg.project = projectID
	cfg.base = "https://api.github.com"
	return cfg, nil
}

func (g githubFields) request(ctx context.Context, path string, payload []byte, row *githubIssue) error {
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPatch
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+"/repos/"+path, bytes.NewReader(payload))
	if err != nil {
		return ErrTrackerConfig
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if payload != nil {
			return ErrPushUnverified
		}
		return ErrTrackerAccess
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case 401, 403:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return ErrTrackerThrottle
		}
		return ErrTrackerAuth
	case 404, 409, 410, 412:
		return ErrTrackerChanged
	case 429:
		return ErrTrackerThrottle
	case 400, 422:
		return ErrPushRejected
	default:
		if payload != nil {
			return ErrPushUnverified
		}
		return ErrTrackerAccess
	}
	if row != nil {
		data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
		if err != nil || len(data) > 2<<20 || json.Unmarshal(data, row) != nil {
			return ErrTrackerAccess
		}
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 2<<20))
	}
	return nil
}

func (g githubFields) latest(ctx context.Context, local domain.Issue) (fieldSnapshot, error) {
	var zero fieldSnapshot
	ref := local.ExternalRef
	if !g.WriteBack || local.Source != "github" || local.ProjectID != g.project || ref == nil || !ref.Imported || ref.Source != "github" || ref.ExternalType != "issue" || ref.ExternalIID <= 0 || ref.ExternalID == "" || ref.SourceContentHash == "" {
		return zero, ErrTrackerChanged
	}
	num := strconv.Itoa(ref.ExternalIID)
	// Dispatch may use other repositories; the import ID is immutable.
	repoID, ok := strings.CutPrefix(local.ID, "gh-")
	if !ok {
		return zero, ErrTrackerChanged
	}
	repoID, ok = strings.CutSuffix(repoID, "-"+num)
	if !ok {
		return zero, ErrTrackerChanged
	}
	slug := g.Repositories[repoID]
	if slug == "" {
		return zero, ErrPushDisabled
	}
	path := slug + "/issues/" + num
	if !strings.EqualFold(ref.ExternalURL, "https://github.com/"+path) {
		return zero, ErrTrackerChanged
	}
	var row githubIssue
	if err := g.request(ctx, path, nil, &row); err != nil {
		return zero, err
	}
	if len(row.PullRequest) != 0 || row.Number != ref.ExternalIID || row.ID <= 0 || strconv.FormatInt(row.ID, 10) != ref.ExternalID || row.URL != ref.ExternalURL || row.UpdatedAt.IsZero() || row.UpdatedAt.Before(ref.ProviderUpdatedAt) || row.Title == "" {
		return zero, ErrTrackerChanged
	}
	remote := row.issue(domain.Repository{ID: repoID, ProjectID: local.ProjectID})
	rev := trackerDigest(path, ref.ExternalID, row.UpdatedAt.UTC().Format(time.RFC3339Nano), row.State, remote.ExternalRef.SourceContentHash)
	item := TrackerItem{JiraSelection: JiraSelection{Key: slug + "#" + num, Revision: rev}, URL: row.URL, Title: row.Title, Status: row.State, Issue: remote}
	return fieldSnapshot{item: item, id: path, scope: g.project + "/" + slug, validateBody: func(text string) error {
		if len(text) > 65536 {
			return ErrPushRejected
		}
		return nil
	}}, nil
}

func (g githubFields) put(ctx context.Context, snapshot fieldSnapshot, preview PushPreview) error {
	patch := map[string]string{}
	for _, change := range preview.Changes {
		switch change.Field {
		case "title":
			patch["title"] = change.After
		case "description":
			patch["body"] = change.After
		default:
			return ErrPushRejected
		}
	}
	if !g.WriteBack || len(patch) == 0 {
		return ErrPushDisabled
	}
	payload, err := json.Marshal(patch)
	if err != nil {
		return ErrPushRejected
	}
	return g.request(ctx, snapshot.id, payload, nil)
}
