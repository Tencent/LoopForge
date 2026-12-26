package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func (h *notificationHandlers) deliverySummary(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	f := repo.DeliveryFilter{ProjectID: strings.TrimSpace(c.Query("projectId")), RunID: strings.TrimSpace(c.Query("runId")), BotID: strings.TrimSpace(c.Query("botId")), Status: strings.TrimSpace(c.Query("status"))}
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	if f.ProjectID == "" {
		c.JSON(400, gin.H{"error": "请指定项目"})
		return
	}
	if !h.access(c, f.ProjectID, false) {
		return
	}
	switch f.Status {
	case "", "pending", "sending", "sent", "failed", "send_unknown", "awaiting_authorization", "target_unavailable", "expired", "cancelled":
	default:
		c.JSON(400, gin.H{"error": "未知投递状态"})
		return
	}
	var err error
	if raw := c.Query("since"); raw != "" {
		f.Since, err = time.Parse(time.RFC3339, raw)
		if err != nil {
			c.JSON(400, gin.H{"error": "since 需要 RFC3339 时间"})
			return
		}
	}
	f.Limit, err = strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || f.Limit < 1 || f.Limit > 100 {
		c.JSON(400, gin.H{"error": "limit 必须在 1 到 100 之间"})
		return
	}
	f.Offset, err = strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || f.Offset < 0 {
		c.JSON(400, gin.H{"error": "offset 必须是非负整数"})
		return
	}
	rows, more, err := h.repo.NotificationDeliveryPage(c.Request.Context(), f)
	if err != nil {
		respond(c, err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		item := gin.H{"id": row.ID, "projectId": row.ProjectID, "botId": row.BotID, "runId": row.RunID, "nodeId": row.NodeID, "sourceType": row.SourceType, "eventType": row.EventType, "status": row.Status, "attempts": row.Attempts, "createdAt": row.CreatedAt, "targetType": row.TargetType}
		if row.SentAt != nil {
			item["sentAt"] = row.SentAt
		}
		if row.TargetType == "group" {
			item["targetName"] = row.TargetName
		}
		if reason := deliveryReason(row); reason != "" {
			item["reason"] = reason
		}
		items = append(items, item)
	}
	c.JSON(200, gin.H{"items": items, "offset": f.Offset, "limit": f.Limit, "hasMore": more})
}

// Never repeat provider error text, which can contain message bodies or tokens.
func deliveryReason(row domain.NotificationDelivery) string {
	switch row.Status {
	case "send_unknown":
		return "发送结果未知，请先核对接收会话"
	case "awaiting_authorization":
		return "等待授权"
	case "target_unavailable":
		return "接收目标不可用"
	case "expired":
		return "通知已过期"
	case "cancelled":
		return "通知已取消"
	case "pending":
		if row.Attempts > 0 {
			return "等待重试"
		}
	case "failed":
		if row.ReportState == "failed" {
			return "通知报告生成失败"
		}
		return "投递失败，请在通道管理中核对"
	case "sent":
		if row.ReceiptSource == "manual" {
			return "经人工确认收到"
		}
	}
	return ""
}
