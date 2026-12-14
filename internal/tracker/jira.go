package tracker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
)

var jiraProject = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,63}$")

// JiraConnection is read only from the operator's secret mount. Browser
// parameters never select a host, credentials, project key or arbitrary JQL.
type JiraConnection struct {
	BaseURL    string
	ProjectKey string
	Mode       string
	Email      string
	Token      string
	WriteBack  bool
	projectID  string
}

func JiraForProject(projectID string) (JiraConnection, error) {
	j, err := trackerBinding[JiraConnection]("AGENTFLOW_JIRA_CONNECTIONS_FILE", projectID)
	if err != nil {
		return JiraConnection{}, err
	}
	j.projectID = projectID
	j.BaseURL = strings.TrimRight(strings.TrimSpace(j.BaseURL), "/")
	if !validTrackerURL(j.BaseURL) || !jiraProject.MatchString(j.ProjectKey) || strings.TrimSpace(j.Token) == "" ||
		!(j.Mode == "cloud" && strings.TrimSpace(j.Email) != "" || j.Mode == "dc") {
		return JiraConnection{}, ErrTrackerConfig
	}
	return j, nil
}

type jiraResult struct {
	NextPageToken  string
	IsLast         bool
	StartAt, Total int
	Issues         []jiraIssueRow
}

type jiraIssueRow struct {
	ID, Key string
	Fields  struct {
		Summary, Updated            string
		Description                 json.RawMessage
		Status, IssueType, Priority struct{ Name string }
		Project                     struct{ Key string }
	}
}

// The updated field on Jira Server often has a numeric zone without a colon.
func jiraTimestamp(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, ErrTrackerAccess
}

// Jira Cloud uses Atlassian Document Format. Missing fields and malformed
// documents must never be interpreted as an explicit removal of the body.
func jiraDescription(raw json.RawMessage) (string, error) {
	var node any
	if json.Unmarshal(raw, &node) != nil {
		return "", ErrTrackerAccess
	}
	if node == nil {
		return "", nil
	}
	if text, ok := node.(string); ok {
		if len(text) > 256<<10 {
			return "", ErrTrackerAccess
		}
		return strings.TrimSpace(text), nil
	}
	doc, ok := node.(map[string]any)
	if !ok || doc["type"] != "doc" || doc["content"] == nil {
		return "", ErrTrackerAccess
	}
	var out strings.Builder
	if !jiraText(doc, &out, 0) || out.Len() > 256<<10 {
		return "", ErrTrackerAccess
	}
	return strings.TrimSpace(out.String()), nil
}

func jiraText(node any, out *strings.Builder, depth int) bool {
	if depth > 48 || out.Len() > 256<<10 {
		return false
	}
	n, ok := node.(map[string]any)
	if !ok {
		return false
	}
	attrs, _ := n["attrs"].(map[string]any)
	switch n["type"] {
	case "text":
		text, ok := n["text"].(string)
		if !ok {
			return false
		}
		out.WriteString(text)
	case "mention", "emoji", "status", "date", "inlineCard", "blockCard", "embedCard", "media", "mediaInline":
		label := ""
		for _, key := range []string{"text", "shortName", "alt", "timestamp", "url"} {
			label, _ = attrs[key].(string)
			if label != "" {
				break
			}
		}
		if label == "" {
			label = "[attachment]"
		}
		out.WriteString(label)
	case "listItem", "taskItem", "decisionItem":
		out.WriteString("• ")
	case "doc", "paragraph", "heading", "hardBreak", "codeBlock", "rule", "panel", "blockquote", "orderedList", "bulletList", "taskList", "decisionList", "table", "tableRow", "tableHeader", "tableCell", "mediaGroup", "mediaSingle", "expand", "nestedExpand", "layoutSection", "layoutColumn":
	default:
		return false
	}
	if content, exists := n["content"]; exists {
		parts, ok := content.([]any)
		if !ok {
			return false
		}
		for _, part := range parts {
			if !jiraText(part, out, depth+1) {
				return false
			}
		}
	}
	switch n["type"] {
	case "hardBreak", "paragraph", "heading", "codeBlock", "rule":
		out.WriteByte('\n')
	}
	return true
}

func (j JiraConnection) validKey(key string) bool {
	return strings.HasPrefix(key, j.ProjectKey+"-") && trackerNumber.MatchString(strings.TrimPrefix(key, j.ProjectKey+"-"))
}

func (j JiraConnection) Search(ctx context.Context, keys []string, cursor string) (JiraPage, error) {
	var empty JiraPage
	if len(keys) > 25 || len(cursor) > 4096 || len(keys) > 0 && cursor != "" {
		return empty, ErrTrackerQuery
	}
	q := url.Values{"maxResults": {"25"}, "fields": {"project,summary,description,status,priority,issuetype,updated"}}
	jql := "project = \"" + j.ProjectKey + "\""
	if len(keys) > 0 {
		for _, key := range keys {
			if !j.validKey(key) {
				return empty, ErrTrackerQuery
			}
		}
		jql += " AND key IN (" + strings.Join(keys, ",") + ")"
	}
	q.Set("jql", jql+" ORDER BY updated DESC, key ASC")
	path := "/rest/api/3/search/jql"
	if j.Mode == "dc" {
		path = "/rest/api/2/search"
		if cursor != "" {
			n, e := strconv.Atoi(cursor)
			if e != nil || n < 0 || n > 1000000 {
				return empty, ErrTrackerQuery
			}
			q.Set("startAt", strconv.Itoa(n))
		}
	} else if cursor != "" {
		q.Set("nextPageToken", cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.BaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return empty, ErrTrackerConfig
	}
	resp, err := j.do(req)
	if err != nil {
		return empty, ErrTrackerAccess
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return empty, ErrTrackerAuth
	case 429:
		return empty, ErrTrackerThrottle
	case 200:
	default:
		return empty, ErrTrackerAccess
	}
	var result jiraResult
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if err != nil || len(data) > 8<<20 || json.Unmarshal(data, &result) != nil || result.Issues == nil || len(result.Issues) > 25 {
		return empty, ErrTrackerAccess
	}
	page := JiraPage{ProjectKey: j.ProjectKey, Items: []JiraItem{}}
	if j.Mode == "dc" {
		next := result.StartAt + len(result.Issues)
		if len(result.Issues) > 0 && next < result.Total {
			page.Next = strconv.Itoa(next)
		}
	} else if !result.IsLast {
		page.Next = result.NextPageToken
	}
	seen := map[string]bool{}
	for _, row := range result.Issues {
		if seen[row.ID] {
			return empty, ErrTrackerAccess
		}
		seen[row.ID] = true
		item, err := j.decodeRow(row)
		if err != nil {
			return empty, err
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// Resolve verifies the actual remote rows again. Never persist fields
// supplied by the preview client, even if it has project write access.
func (j JiraConnection) Resolve(ctx context.Context, selected []JiraSelection) ([]domain.Issue, error) {
	return ResolveSelection(ctx, j, selected)
}
func (j JiraConnection) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("Accept", "application/json")
	if j.Mode == "dc" {
		req.Header.Set("Authorization", "Bearer "+j.Token)
	} else {
		req.SetBasicAuth(j.Email, j.Token)
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(req)
}

func (j JiraConnection) decodeRow(row jiraIssueRow) (JiraItem, error) {
	f := row.Fields
	title := strings.TrimSpace(f.Summary)
	if f.Project.Key != j.ProjectKey || !j.validKey(row.Key) || !trackerNumber.MatchString(row.ID) || title == "" || utf8.RuneCountInString(title) > 255 {
		return JiraItem{}, ErrTrackerAccess
	}

	desc, err := jiraDescription(f.Description)
	if err != nil {
		return JiraItem{}, err
	}
	updated, err := jiraTimestamp(f.Updated)
	if err != nil {
		return JiraItem{}, err
	}
	id := "jira-" + trackerDigest(j.projectID, j.BaseURL, row.ID)[:32]
	priority := "medium"
	switch strings.ToLower(f.Priority.Name) {
	case "highest", "high":
		priority = "high"
	case "low", "lowest":
		priority = "low"
	}
	ref := &domain.ExternalRef{JiraUpdatedAt: updated, Source: "jira", ExternalID: row.Key, ExternalURL: j.BaseURL + "/browse/" + row.Key, ExternalState: f.Status.Name, ExternalType: f.IssueType.Name, Imported: true, SyncedAt: time.Now().UTC(), SourceContentHash: domain.TrackerBodyHash(title, desc)}
	issue := domain.Issue{ProjectID: j.projectID, ID: id, Title: title, Description: desc, Priority: priority, Source: "jira", ExternalRef: ref, Status: "backlog", Kind: "requirement", SkipDefaultRepository: true, SOPMode: domain.IssueSOPNone, AutomationState: "ignored"}
	rev := trackerDigest(id, row.Key, f.Updated, ref.SourceContentHash, ref.ExternalState, ref.ExternalType, priority)

	return JiraItem{JiraSelection{row.Key, rev}, title, f.Status.Name, f.Updated, ref.ExternalURL, issue}, nil
}
