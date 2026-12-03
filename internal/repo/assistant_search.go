package repo

import (
	"context"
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
		}
		messages := "JSON_EXTRACT(payload, '$.messages')"
		if r.isPostgres() {
			messages = "payload->'messages'"
		}
		err := r.DB.WithContext(ctx).Table("assistant_sessions").
			Select("id, user_id, project_id, " + messages + " AS messages").
			Where("id IN ?", ids).Scan(&candidates).Error
		if err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			session := owners[candidate.ID]
			if session.UserID == candidate.UserID && session.ProjectID == candidate.ProjectID &&
				assistantMessagesContain(candidate.Messages, needle) {
				matches[candidate.ID] = true
			}
		}
	}
	return matches, nil
}

func assistantMessagesContain(raw []byte, needle string) bool {
	var messages []struct {
		Role    string
		Content string
	}
	if json.Unmarshal(raw, &messages) != nil {
		return false
	}
	for _, message := range messages {
		content := message.Content
		switch message.Role {
		case "assistant":
			var reply struct{ Message *string }
			if json.Unmarshal([]byte(content), &reply) == nil && reply.Message != nil {
				content = *reply.Message
			}
		case "user":
		default:
			continue
		}
		if strings.Contains(strings.ToLower(content), needle) {
			return true
		}
	}
	return false
}
