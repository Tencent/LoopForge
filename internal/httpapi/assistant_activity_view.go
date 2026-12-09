package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"agentflow/internal/domain"
	"github.com/gin-gonic/gin"
)

func assistantActivityRef(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// The closed trace shows only the reply text. Keep the boundaries used by
// finalReply and enough dispatch metadata for the artifact panel to list agents.
func previewAssistantActivity(message *domain.AssistantMessage) {
	if message.Role != "assistant" || message.ActivityRef != "" || len(message.Activity) == 0 {
		return
	}
	raw, _ := json.Marshal(message.Activity)
	if len(raw) <= 8<<10 {
		return
	}
	preview := domain.CompactAssistantActivity(message.Activity, 0)
	// A trace made almost entirely of visible prose gains nothing from a
	// second request. Send it intact.
	projected, _ := json.Marshal(preview)
	if len(raw)-len(projected) < 4<<10 {
		return
	}
	message.ActivityRef = assistantActivityRef(raw)
	message.Activity = preview
}

// A slim trace can be echoed by both old-session metadata saves and new
// generations. Restore only the same stored row and revision before the
// normal transcript/permission checks. Never persist a client-supplied ref.
func restoreAssistantActivities(messages, stored []domain.AssistantMessage) bool {
	for i := range messages {
		message := &messages[i]
		if i < len(stored) && message.Role == "assistant" && stored[i].Role == "assistant" && stored[i].ActivityRef != "" {
			if message.ActivityRef != "" && message.ActivityRef != stored[i].ActivityRef {
				return false
			}
			if message.ActivityRef != "" || message.Content == stored[i].Content {
				message.ActivityRef, message.Activity = stored[i].ActivityRef, stored[i].Activity
			}
			continue
		}
		if message.ActivityRef == "" {
			continue
		}
		if i >= len(stored) || message.Role != "assistant" || stored[i].Role != "assistant" {
			return false
		}
		raw, _ := json.Marshal(stored[i].Activity)
		if message.ActivityRef != assistantActivityRef(raw) {
			return false
		}
		message.Activity = stored[i].Activity
		message.ActivityRef = ""
	}
	return true
}

func (h *assistantHandlers) sessionActivity(c *gin.Context, ownerID int64, sessionID string) {
	index, err := strconv.Atoi(c.Query("index"))
	if err != nil || index < 0 {
		c.JSON(404, gin.H{"error": "执行记录不存在"})
		return
	}
	message, ok := h.repo.AssistantActivityMessage(ownerID, sessionID, index)
	if !ok {
		c.JSON(404, gin.H{"error": "执行记录不存在"})
		return
	}
	ref := message.ActivityRef
	if ref == "" {
		raw, _ := json.Marshal(message.Activity)
		ref = assistantActivityRef(raw)
	}
	if ref != c.Query("ref") {
		c.JSON(409, gin.H{"error": "执行记录已更新，请重新打开会话"})
		return
	}
	c.Header("Cache-Control", "no-store")
	if value, paged := c.GetQuery("cursor"); paged {
		cursor, err := strconv.Atoi(value)
		if err != nil || cursor < 0 {
			c.JSON(400, gin.H{"error": "执行记录游标无效"})
			return
		}
		dispatch := c.Query("dispatch")
		if message.ActivityRef == "" {
			page := domain.AssistantActivityPage{Events: []domain.AssistantActivityEvent{}}
			if cursor == 0 {
				for _, event := range message.Activity {
					if event.BelongsToDispatch(dispatch) {
						page.Events = append(page.Events, event)
					}
				}
			}
			c.JSON(200, page)
			return
		}
		page, err := h.repo.AssistantActivityPage(sessionID, ref, cursor, dispatch)
		if err != nil {
			c.JSON(500, gin.H{"error": "无法读取执行记录"})
			return
		}
		if cursor == 0 && dispatch == "" && len(page.Events) == 0 {
			c.JSON(404, gin.H{"error": "执行记录不存在"})
			return
		}
		c.JSON(200, page)
		return
	}
	if message.ActivityRef == "" {
		c.JSON(200, message.Activity)
		return
	}
	// Older clients used this endpoint without a cursor and expect an array.
	var events []domain.AssistantActivityEvent
	for cursor := 0; ; {
		page, err := h.repo.AssistantActivityPage(sessionID, ref, cursor, "")
		if err != nil {
			c.JSON(500, gin.H{"error": "无法读取执行记录"})
			return
		}
		events = append(events, page.Events...)
		if page.Next == nil {
			break
		}
		cursor = *page.Next
	}
	if len(events) == 0 {
		c.JSON(404, gin.H{"error": "执行记录不存在"})
		return
	}
	c.JSON(200, events)
}
