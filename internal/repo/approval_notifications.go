package repo

import (
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// Restricted approval messages go to bound private chats instead of a shared
// notification destination. The delivery worker checks membership again.
func (r *NotificationsRepo) enqueueApprovalRecipients(tx *gorm.DB, item domain.NotificationDelivery, bot domain.NotificationBot, policy domain.ApprovalPolicy, seq int64, reminderAt time.Time) error {
	wecom := bot.ChannelKind() == domain.BotChannelWeCom
	if wecom && !bot.InteractionEnabled {
		return nil
	}
	project, err := r.projects.projectWithMembersInTx(tx, item.ProjectID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var eligible []int64
	for _, member := range project.Members {
		if project.MatchesApprover(policy, member.UserID) {
			eligible = append(eligible, member.UserID)
		}
	}
	if project.MatchesApprover(policy, project.OwnerID) {
		eligible = append(eligible, project.OwnerID)
	}
	if len(eligible) == 0 {
		return nil
	}
	var bindings []domain.BotUserBinding
	query := tx.Model(&domain.BotUserBinding{}).
		Select("bot_user_bindings.*").
		Joins("JOIN users ON users.id = bot_user_bindings.user_id AND users.disabled_at IS NULL").
		Where("bot_user_bindings.bot_id = ? AND bot_user_bindings.user_id IN ? AND bot_user_bindings.sender_id <> ''", bot.IdentityScope(), eligible).
		Order("bot_user_bindings.created_at DESC, bot_user_bindings.id")
	if !wecom {
		query = query.Where("bot_user_bindings.config_id = ? AND bot_user_bindings.target_verified_at IS NOT NULL", bot.ID)
	}
	if err := query.Find(&bindings).Error; err != nil {
		return err
	}
	item.Origin, item.TargetType = domain.NotificationOriginApproval, "single"
	seen := map[int64]bool{}
	for _, binding := range bindings {
		if seen[binding.UserID] {
			continue
		}
		seen[binding.UserID] = true
		item.ID = hexSHA256(fmt.Sprintf("approval:%s:%d:%s:%d", item.RunID, seq, bot.ID, binding.UserID))
		item.TargetID, item.TargetName, item.OriginUserID = binding.SenderID, "指定审批人（单聊）", binding.UserID
		if err := saveNotificationDelivery(tx, item, reminderAt); err != nil {
			return err
		}
	}
	return nil
}
