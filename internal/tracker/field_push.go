package tracker

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
)

type fieldSnapshot struct {
	item            TrackerItem
	id, etag, scope string
	raw             json.RawMessage
	validateBody    func(string) error
}

func PreviewFields(ctx context.Context, conn FieldConnector, local domain.Issue, actorID int64) (PushPreview, error) {
	snapshot, err := conn.latest(ctx, local)
	if err != nil {
		return PushPreview{}, err
	}
	return planFieldUpdate(snapshot, local, actorID)
}

func planFieldUpdate(snapshot fieldSnapshot, local domain.Issue, actorID int64) (PushPreview, error) {
	var empty PushPreview
	if actorID <= 0 {
		return empty, ErrPushDisabled
	}
	item := snapshot.item
	remote := item.Issue
	ref := local.ExternalRef
	localHash := domain.TrackerBodyHash(local.Title, local.Description)
	remoteHash := remote.ExternalRef.SourceContentHash
	if remoteHash != ref.SourceContentHash && remoteHash != localHash {
		return empty, ErrPushConflict
	}
	if strings.TrimSpace(local.Title) == "" || local.Title != strings.TrimSpace(local.Title) || utf8.RuneCountInString(local.Title) > 255 || strings.ContainsAny(local.Title, "\n\r") ||
		local.Description != strings.TrimSpace(local.Description) || len(local.Description) > 256<<10 || strings.Contains(local.Description, "\r") || strings.Count(local.Description, "\n") > 8192 {
		return empty, ErrPushRejected
	}
	changes := []domain.IssueFieldChange{}
	if local.Title != remote.Title {
		changes = append(changes, domain.IssueFieldChange{Field: "title", Before: remote.Title, After: local.Title})
	}
	if local.Description != remote.Description {
		if snapshot.validateBody != nil {
			if err := snapshot.validateBody(local.Description); err != nil {
				return empty, err
			}
		}
		changes = append(changes, domain.IssueFieldChange{Field: "description", Before: remote.Description, After: local.Description})
	}
	revision := trackerDigest("push-v1", local.ProjectID, local.Source, snapshot.scope, strconv.FormatInt(actorID, 10), local.ID, localHash, ref.SourceContentHash, item.Revision, snapshot.etag, string(snapshot.raw))
	return PushPreview{Provider: local.Source, Key: item.Key, URL: item.URL, Revision: revision, Changes: changes, Unchanged: len(changes) == 0}, nil
}

// ApplyFields resolves the current remote document before reserving a short
// local lease. Never send the browser's patch or repeat an ambiguous PUT.
func ApplyFields(ctx context.Context, conn FieldConnector, local domain.Issue, actorID int64, revision string, reserve func() error) (domain.Issue, error) {
	var empty domain.Issue
	snapshot, err := conn.latest(ctx, local)
	if err != nil {
		return empty, err
	}
	plan, err := planFieldUpdate(snapshot, local, actorID)
	if err != nil {
		return empty, err
	}
	if plan.Unchanged {
		return snapshot.item.Issue, nil
	}
	if revision != plan.Revision || reserve == nil {
		return empty, ErrPushConflict
	}
	if err := reserve(); err != nil {
		return empty, err
	}
	if err := conn.put(ctx, snapshot, plan); err != nil {
		return empty, err
	}
	got, err := conn.latest(ctx, local)
	if err != nil || got.item.Issue.Title != local.Title || got.item.Issue.Description != local.Description || got.item.Issue.ExternalRef.ExternalRevisionTime().Before(snapshot.item.Issue.ExternalRef.ExternalRevisionTime()) {
		return empty, ErrPushUnverified
	}
	return got.item.Issue, nil
}
