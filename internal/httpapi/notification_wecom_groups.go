package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/notification"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *notificationHandlers) verifyWeComGroup(c *gin.Context, bot domain.NotificationBot, id string) {
	if !notification.BotWorkersEnabled() {
		c.JSON(503, gin.H{"error": "机器人配置维护中，请稍后再试", "code": "bot_maintenance"})
		return
	}
	if !bot.Enabled {
		c.JSON(409, gin.H{"error": "请先启用此 Bot，再试发并绑定接收群"})
		return
	}
	if id == "" {
		c.JSON(400, gin.H{"error": "请选择接收群"})
		return
	}
	chats, err := h.service.Sessions(c.Request.Context(), bot)
	if err != nil {
		h.providerError(c, err)
		return
	}
	index := slices.IndexFunc(chats, func(chat domain.BotChat) bool { return chat.ID == id && chat.Type == "group" })
	if index < 0 {
		c.JSON(409, gin.H{"error": "接收群当前不可用，请在群中与 Bot 互动后刷新列表", "code": "target_unavailable"})
		return
	}
	target := chats[index]
	if !h.sendWeComTargetTest(c, bot, target) {
		return
	}
	now := time.Now().UTC()
	target.VerifiedAt = &now
	index = slices.IndexFunc(bot.GroupTargets, func(chat domain.BotChat) bool { return chat.ID == id })
	if index < 0 {
		bot.GroupTargets = append(bot.GroupTargets, target)
	} else {
		bot.GroupTargets[index] = target
	}
	bot.Health, bot.LastCheckedAt = "ready", &now
	h.saveWeComGroupTargets(c, bot)
}

func (h *notificationHandlers) removeWeComGroup(c *gin.Context) {
	bot, ok := h.find(c, true)
	if !ok {
		return
	}
	if !botBindingSameOrigin(c) {
		c.JSON(403, gin.H{"error": "请从平台页面操作"})
		return
	}
	if !notification.BotWorkersEnabled() {
		c.JSON(503, gin.H{"error": "机器人配置维护中，请稍后再试", "code": "bot_maintenance"})
		return
	}
	id := strings.TrimSpace(c.Query("targetId"))
	if bot.ChannelKind() != domain.BotChannelWeCom || id == "" {
		c.JSON(400, gin.H{"error": "请选择要解绑的企业微信接收群"})
		return
	}
	if !bot.HasWeComDeliveryTarget(id, "group") {
		c.JSON(404, gin.H{"error": "该接收群未绑定"})
		return
	}
	bot.GroupTargets = slices.DeleteFunc(bot.GroupTargets, func(chat domain.BotChat) bool { return chat.ID == id })
	if bot.Target != nil && bot.Target.ID == id && bot.Target.Type == "group" {
		bot.Target = nil
	}
	h.saveWeComGroupTargets(c, bot)
}

func (h *notificationHandlers) saveWeComGroupTargets(c *gin.Context, bot domain.NotificationBot) {
	if _, err := h.repo.SaveNotificationBotChecked(bot, "", &bot.ConfigVersion); err != nil {
		botSaveError(c, err)
		return
	}
	stored, err := h.repo.NotificationBot(bot.ID)
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(200, stored)
}
