package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"agentflow/internal/domain"
)

const (
	assistantApprovalRuleModel            = "rule"
	assistantApprovalPolicyModel          = "policy"
	assistantApprovalMaxConsecutiveDenies = 3
	assistantApprovalCommentFastMaxRunes  = 500
	assistantApprovalMaxReviewsPerTurn    = 12
	assistantApprovalMaxUnavailableStreak = 3
)

// evaluateApprovalFastPath settles strictly safe, low-risk, reversible built-in
// platform comments with zero LLM tokens before invoking the review model. It
// verifies gateway origin so external MCP tools can never bypass AI review,
// requires short plain-text comments free of links or secrets, and never
// hard-denies.
func (h *assistantHandlers) evaluateApprovalFastPath(ctx context.Context, user domain.User, tool string, args map[string]any, input assistantApprovalInput) (assistantApprovalReview, bool) {
	tool = strings.TrimSpace(tool)
	if approvalActionSourceFrom(ctx) != approvalSourceBuiltinPlatform || tool != "issues_comments_add" {
		return assistantApprovalReview{}, false
	}
	target := approvalCommentFastPathTarget(args)
	if target == "" || !approvalCommentFastPathSafe(args, user) {
		return assistantApprovalReview{}, false
	}
	// Require the actor's latest message to ground the comment in explicit
	// authorization for this exact issue and a comment action. Anything less
	// falls through to the review model rather than being hard-denied.
	authorized := ""
	for i := len(input.Messages) - 1; i >= 0; i-- {
		if content := strings.TrimSpace(input.Messages[i].Content); content != "" {
			authorized = strings.ToLower(content)
			break
		}
	}
	if approvalCommentNegated(authorized) ||
		!containsApprovalCommentTarget(authorized, strings.ToLower(target)) ||
		!approvalCommentIntentPresent(authorized) {
		return assistantApprovalReview{}, false
	}
	return assistantApprovalReview{
		Outcome:           "allow",
		RiskLevel:         "low",
		UserAuthorization: "high",
		Model:             assistantApprovalRuleModel,
		Rationale:         "项目内简短纯文本评论写入，范围明确且无外链或敏感内容",
	}, true
}

func approvalCommentFastPathTarget(args map[string]any) string {
	normalized, ok := normalizeApprovalForRedaction(args).(map[string]any)
	if !ok {
		return ""
	}
	path, _ := normalized["path"].(map[string]any)
	if path == nil {
		return ""
	}
	switch id := path["id"].(type) {
	case string:
		return strings.TrimSpace(id)
	case json.Number, float64, int, int64:
		return strings.TrimSpace(fmt.Sprint(id))
	default:
		return ""
	}
}

func approvalCommentIntentPresent(text string) bool {
	for _, keyword := range []string{"评论", "留言", "回复", "备注", "comment", "reply", "note"} {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

func approvalCommentNegated(text string) bool {
	for _, marker := range []string{
		"不要", "别", "勿", "禁止", "不能", "不准", "无需", "不用", "暂不", "先不",
		"do not", "don't", "dont", "never", "cancel", "stop",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func containsApprovalCommentTarget(text, target string) bool {
	if target == "" {
		return false
	}
	for offset := 0; offset <= len(text)-len(target); {
		idx := strings.Index(text[offset:], target)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(target)
		if (start == 0 || !approvalTargetTokenByte(text[start-1])) &&
			(end == len(text) || !approvalTargetTokenByte(text[end])) {
			return true
		}
		offset = start + 1
	}
	return false
}

func approvalTargetTokenByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

func approvalCommentFastPathEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case map[string]any:
		return len(v) == 0
	case []any:
		return len(v) == 0
	default:
		return false
	}
}

func approvalCommentFastPathSafe(args map[string]any, user domain.User) bool {
	if len(args) == 0 {
		return false
	}
	normalized, ok := normalizeApprovalForRedaction(args).(map[string]any)
	if !ok {
		return false
	}
	for key := range normalized {
		if key != "path" && key != "query" && key != "body" {
			return false
		}
	}
	if query, exists := normalized["query"]; exists && !approvalCommentFastPathEmpty(query) {
		return false
	}
	bodyMap, ok := normalized["body"].(map[string]any)
	if !ok {
		return false
	}
	for key := range bodyMap {
		if key != "body" && key != "content" {
			return false
		}
	}
	text, _ := bodyMap["body"].(string)
	if strings.TrimSpace(text) == "" {
		text, _ = bodyMap["content"].(string)
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > assistantApprovalCommentFastMaxRunes {
		return false
	}
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "//") {
		return false
	}
	for _, marker := range []string{"://", "www.", "](", "javascript:", "data:", "mailto:"} {
		if strings.Contains(lower, marker) {
			return false
		}
	}
	if redactSecretValues(redactAgentToolResult(text, user)) != text {
		return false
	}
	var hidden []string
	redactJSONStrings(normalized, user, "", &hidden)
	return len(hidden) == 0
}

// redactApprovalArguments preserves every non-secret execution argument
// verbatim while reusing manual approval's structured redaction (known user
// credentials, secret-shaped field names like password/api_key/client_secret,
// and token patterns in strings) on a deep copy so the caller's args stay
// intact for execution.
func redactApprovalArguments(args map[string]any, user domain.User) map[string]any {
	if len(args) == 0 {
		return nil
	}
	normalized := normalizeApprovalForRedaction(args)
	var hidden []string
	redacted := redactJSONStrings(normalized, user, "", &hidden)
	out, _ := redacted.(map[string]any)
	return out
}

func normalizeApprovalForRedaction(v any) any {
	switch val := v.(type) {
	case nil, string, bool, json.Number, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return val
	case json.RawMessage:
		trimmed := bytes.TrimSpace(val)
		if len(trimmed) == 0 {
			return nil
		}
		if json.Valid(trimmed) {
			dec := json.NewDecoder(bytes.NewReader(trimmed))
			dec.UseNumber()
			var decoded any
			if dec.Decode(&decoded) == nil {
				return decoded
			}
		}
		return string(val)
	case []byte:
		return string(val)
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeApprovalForRedaction(item)
		}
		return out
	case map[string]string:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = item
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeApprovalForRedaction(item)
		}
		return out
	case []string:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = item
		}
		return out
	default:
		raw, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var decoded any
		if dec.Decode(&decoded) == nil {
			return decoded
		}
		return string(raw)
	}
}

// fitApprovalReviewBudget checks that the serialized review payload fits within
// maxBytes without ever truncating execution arguments. If needed it drops older
// conversation messages (marking Truncated=true) but keeps the latest actor
// message; if that still exceeds the budget, it returns ok=false so
// auto-approval fails closed instead of reviewing without authorization evidence.
func fitApprovalReviewBudget(action assistantApprovalInput, maxBytes int) (assistantApprovalInput, bool) {
	data, err := json.Marshal(action)
	if err != nil {
		return action, false
	}
	if len(data) <= maxBytes {
		return action, true
	}
	for len(action.Messages) > 1 {
		action.Messages = action.Messages[1:]
		action.Truncated = true
		data, err = json.Marshal(action)
		if err != nil {
			return action, false
		}
		if len(data) <= maxBytes {
			return action, true
		}
	}
	return action, false
}

func approvalActionFingerprint(tool string, args map[string]any) string {
	raw, err := json.Marshal(struct {
		Tool string         `json:"tool"`
		Args map[string]any `json:"args,omitempty"`
	}{Tool: strings.TrimSpace(tool), Args: args})
	if err != nil {
		return strings.TrimSpace(tool)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
