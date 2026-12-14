package repo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"

	"agentflow/internal/domain"
)

// MatchAssistantMessages searches transcripts only for sessions authorized by
// the caller. The response carries IDs without returning any message bodies.
func (r *AssistantRepo) MatchAssistantMessages(ctx context.Context, sessions []domain.AssistantSession, query string) (map[string]bool, error) {
	needle := strings.ToLower(strings.TrimSpace(query))
	matches := make(map[string]bool)
	if needle == "" {
		return matches, nil
	}
	for start := 0; start < len(sessions); start += 64 {
		owners := make(map[string]domain.AssistantSession)
		ids := make([]string, 0, 64)
		for _, session := range sessions[start:min(start+64, len(sessions))] {
			ids = append(ids, session.ID)
			owners[session.ID] = session
		}
		var candidates []struct {
			ID        string
			UserID    int64
			ProjectID string
			Messages  []byte
			RowCount  *int
		}
		err := r.DB.WithContext(ctx).Table("assistant_sessions").
			Select("id, user_id, project_id, JSON_EXTRACT(payload, '$.messages') AS messages, JSON_EXTRACT(payload, '$._messageRowsV2') AS row_count").
			Where("id IN ?", ids).Scan(&candidates).Error
		if err != nil {
			return nil, err
		}
		var split []string
		for _, candidate := range candidates {
			session := owners[candidate.ID]
			if session.UserID != candidate.UserID || session.ProjectID != candidate.ProjectID {
				continue
			}
			if candidate.RowCount != nil {
				split = append(split, candidate.ID)
				continue
			}
			if assistantMessagesContain(candidate.Messages, needle) {
				matches[candidate.ID] = true
			}
		}
		if len(split) > 0 {
			if err := r.matchTranscriptRows(ctx, split, owners, needle, matches); err != nil {
				return nil, err
			}
		}
	}
	return matches, nil
}

// Stream one message at a time, rechecking owner and project on this read.
// A session reassigned since the list was loaded cannot reveal a search hit.
func (r *AssistantRepo) matchTranscriptRows(ctx context.Context, ids []string, owners map[string]domain.AssistantSession, needle string, matches map[string]bool) error {
	rows, err := r.DB.WithContext(ctx).Table("assistant_sessions s").Select("s.id,s.user_id,COALESCE(s.project_id,''),m.payload,m.digest").
		Joins("JOIN assistant_messages m ON m.session_id=s.id AND m.position>=0 AND m.position<JSON_EXTRACT(s.payload,'$._messageRowsV2')").
		Where("s.id IN ?", ids).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, project string
		var user int64
		var payload, digest []byte
		if err := rows.Scan(&id, &user, &project, &payload, &digest); err != nil {
			return err
		}
		owner := owners[id]
		if owner.UserID != user || owner.ProjectID != project || matches[id] {
			continue
		}
		sum := sha256.Sum256(payload)
		if !bytes.Equal(sum[:], digest) {
			return errAssistantTranscript
		}
		var message searchableAssistantMessage
		if err := json.Unmarshal(payload, &message); err != nil {
			return err
		}
		if message.contains(needle) {
			matches[id] = true
		}
	}
	return rows.Err()
}

type searchableAssistantMessage struct{ Role, Content string }

func assistantMessagesContain(raw []byte, needle string) bool {
	var messages []searchableAssistantMessage
	if json.Unmarshal(raw, &messages) != nil {
		return false
	}
	for _, message := range messages {
		if message.contains(needle) {
			return true
		}
	}
	return false
}

func (message searchableAssistantMessage) contains(needle string) bool {
	content := message.Content
	switch message.Role {
	case "assistant":
		var reply struct{ Message *string }
		if json.Unmarshal([]byte(content), &reply) == nil && reply.Message != nil {
			content = *reply.Message
		}
	case "user":
	default:
		return false
	}
	return strings.Contains(strings.ToLower(content), needle)
}
