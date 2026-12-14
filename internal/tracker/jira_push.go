package tracker

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"agentflow/internal/domain"
)

func (j JiraConnection) issueURL(id string) string {
	version := "3"
	if j.Mode == "dc" {
		version = "2"
	}
	return j.BaseURL + "/rest/api/" + version + "/issue/" + id
}

// Always read the issue resource directly. Search indexes may lag behind an
// edit. Resolve the public key to the stable numeric ID before any PUT.
func (j JiraConnection) latest(ctx context.Context, local domain.Issue) (fieldSnapshot, error) {
	var empty fieldSnapshot
	ref := local.ExternalRef
	if !j.WriteBack {
		return empty, ErrPushDisabled
	}
	if ref == nil || ref.Source != "jira" || local.Source != "jira" || !ref.Imported || local.ProjectID != j.projectID || local.ID == "" || !j.validKey(ref.ExternalID) || ref.ExternalURL != j.BaseURL+"/browse/"+ref.ExternalID || ref.SourceContentHash == "" {
		return empty, ErrPushConflict
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.issueURL(ref.ExternalID)+"?fields=project,summary,description,status,priority,issuetype,updated", nil)
	if err != nil {
		return empty, ErrTrackerConfig
	}
	resp, err := j.do(req)
	if err != nil {
		return empty, ErrTrackerAccess
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return empty, ErrTrackerAuth
	case http.StatusNotFound:
		return empty, ErrPushConflict
	case http.StatusTooManyRequests:
		return empty, ErrTrackerThrottle
	case http.StatusOK:
	default:
		return empty, ErrTrackerAccess
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	var row jiraIssueRow
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &row) != nil {
		return empty, ErrTrackerAccess
	}
	item, err := j.decodeRow(row)
	if err != nil {
		return empty, err
	}
	if item.Key != ref.ExternalID || item.Issue.ID != local.ID || item.Issue.ExternalRef.JiraUpdatedAt.Before(ref.JiraUpdatedAt) {
		return empty, ErrPushConflict
	}
	return fieldSnapshot{item: item, id: row.ID, etag: resp.Header.Get("ETag"), raw: row.Fields.Description, validateBody: jiraBodyPolicy(row.Fields.Description), scope: j.Mode}, nil
}

func jiraBodyPolicy(raw json.RawMessage) func(string) error {
	if simpleJiraBody(raw) {
		return nil
	}
	return func(string) error { return ErrPushFormat }
}

// Only simple text paragraphs can be replaced without silently discarding
// formatting, links, mentions, embedded objects or Jira extensions.
func simpleJiraBody(raw json.RawMessage) bool {
	var plain *string
	if json.Unmarshal(raw, &plain) == nil {
		return true
	}
	var doc struct {
		Type    string
		Version int
		Content []struct {
			Type    string
			Content []struct{ Type, Text string }
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&doc) != nil || doc.Type != "doc" || doc.Version != 1 {
		return false
	}
	for _, para := range doc.Content {
		if para.Type != "paragraph" {
			return false
		}
		for _, part := range para.Content {
			if part.Type != "text" {
				return false
			}
		}
	}
	return true
}

func jiraPlainText(mode, value string) any {
	if value == "" {
		return nil
	}
	if mode == "dc" {
		return value
	}
	paragraphs := make([]any, 0, strings.Count(value, "\n")+1)
	for _, line := range strings.Split(value, "\n") {
		para := map[string]any{"type": "paragraph"}
		if line != "" {
			para["content"] = []any{map[string]string{"type": "text", "text": line}}
		}
		paragraphs = append(paragraphs, para)
	}
	return map[string]any{"type": "doc", "version": 1, "content": paragraphs}
}

func (j JiraConnection) put(ctx context.Context, snapshot fieldSnapshot, plan PushPreview) error {
	fields := map[string]any{}
	for _, change := range plan.Changes {
		switch change.Field {
		case "title":
			fields["summary"] = change.After
		case "description":
			fields["description"] = jiraPlainText(j.Mode, change.After)
		}
	}
	payload, err := json.Marshal(map[string]any{"fields": fields})
	if err != nil {
		return ErrPushRejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, j.issueURL(snapshot.id), bytes.NewReader(payload))
	if err != nil {
		return ErrTrackerConfig
	}
	req.Header.Set("Content-Type", "application/json")
	if snapshot.etag != "" && !strings.HasPrefix(snapshot.etag, "W/") {
		req.Header.Set("If-Match", snapshot.etag)
	}
	resp, err := j.do(req)
	if err != nil {
		return ErrPushUnverified
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case 200, 204:
	case 401, 403:
		return ErrTrackerAuth
	case 404, 409, 412:
		return ErrPushConflict
	case 400, 422:
		return ErrPushRejected
	case 429:
		return ErrTrackerThrottle
	default:
		return ErrPushUnverified
	}
	return nil
}
