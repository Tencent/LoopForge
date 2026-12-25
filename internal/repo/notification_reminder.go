package repo

import (
	"fmt"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"gorm.io/gorm"
)

// Use the original node diagnostic rather than the clipped timeline message.
func notificationDiagnostic(node *domain.NodeRun, message string, lang locale.Language) (string, bool) {
	if node == nil || node.Error == "" {
		node = &domain.NodeRun{Error: message}
	}
	if summary := node.NotificationCheckFailure(lang); summary != "" {
		return summary, true
	}
	return node.Error, false
}

// Older follow-ups copied the whole waiting message, including the error
// command. Rebuild those only after the sender has checked the current round.
// Do not mutate the outbox or re-send any previously delivered message.
func (r *NotificationsRepo) WaitingReminderText(run domain.Run, item domain.NotificationDelivery) string {
	if item.ContentSource == "template" && (strings.HasPrefix(item.Content, "### 待办提醒") || strings.HasPrefix(item.Content, "### Pending action")) {
		// Earlier compact reminders inferred failures from arbitrary words.
		// Keep their frozen identity, but re-evaluate the reason for this round.
		lang := locale.Language(run.ExecutionContext.Language)
		prefix := "\n\n" + lang.Text("原因：", "Reason: ")
		if head, _, ok := strings.Cut(item.Content, prefix); ok {
			return head + prefix + run.Nodes[item.NodeID].WaitingReminderReason(lang) + "\n\n" + domain.NotificationURLMarker
		}
	}
	return r.waitingReminderText(r.DB, run, item.NodeID)
}

// Freeze the same body for configured recipients and the originating chat.
// Only the platform URL is substituted by the sender.
func (r *NotificationsRepo) waitingReminderText(tx *gorm.DB, run domain.Run, nodeID string) string {
	lang := locale.Language(run.ExecutionContext.Language)
	wf := run.WorkflowSnapshot.LocalizedTemplate(lang)
	title := lang.Text("待办提醒", "Pending action")
	subject := lang.Text("LOOP：", "LOOP: ") + reminderLabel(wf.Name)
	if id := run.ExecutionContext.IssueID; id != "" {
		projectID := notificationRunProject(run)
		if issue, ok := r.issues.issueInTx(tx, id); ok && issue.ProjectID == projectID {
			subject = lang.Text("需求：", "Requirement: ") + reminderLabel(issue.Title)
			if p, ok := r.projects.projectInTx(tx, projectID); ok && p.Key != "" && issue.Number > 0 {
				title += fmt.Sprintf(" · %s-%d", reminderLabel(p.Key), issue.Number)
			}
		}
	}
	name := nodeID
	for _, step := range wf.Nodes {
		if step.ID == nodeID && step.Name != "" {
			name = step.Name
			break
		}
	}
	return strings.Join([]string{
		"### " + title,
		subject,
		lang.Text("当前节点：", "Step: ") + reminderLabel(name),
		lang.Text("等待时长：至少 1 小时", "Waiting for: at least 1 hour"),
		lang.Text("原因：", "Reason: ") + run.Nodes[nodeID].WaitingReminderReason(lang),
		domain.NotificationURLMarker,
	}, "\n\n")
}

var reminderPlainText = strings.NewReplacer(
	domain.NotificationURLMarker, "", "[", "［", "]", "］", "<", "＜", ">", "＞",
	"://", "：//", "`", "", "*", "", "@", "＠",
)

func reminderLabel(value string) string {
	text := reminderPlainText.Replace(domain.NotificationText(value, 240))
	return strings.Join(strings.Fields(text), " ")
}
