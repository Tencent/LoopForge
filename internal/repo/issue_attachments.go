package repo

import (
	"errors"

	"agentflow/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	IssueAttachmentKindImage    = "image"
	IssueAttachmentKindMarkdown = "markdown"
	IssueAttachmentKindHTML     = "html"
	IssueAttachmentKindFile     = "file"
)

var (
	ErrIssueAttachmentCountLimit = errors.New("每条需求附件数量超出上限")
	ErrIssueAttachmentTotalLimit = errors.New("需求附件总大小超出上限")
)

type IssueAttachment struct {
	ID        string `gorm:"primaryKey;size:32" json:"id"`
	Name      string `gorm:"size:255" json:"name"`
	Kind      string `gorm:"size:16" json:"kind"`
	MediaType string `gorm:"size:128" json:"mediaType"`
	Size      int64  `json:"size"`
	Data      []byte `gorm:"type:mediumblob" json:"-"`
}

type issueAttachmentRow struct {
	IssueID         string `gorm:"primaryKey;size:64"`
	IssueAttachment `gorm:"embedded"`
	Position        int
}

func (issueAttachmentRow) TableName() string { return "issue_attachments" }

func (r *IssuesRepo) IssueAttachments(issueID string) ([]IssueAttachment, error) {
	var items []IssueAttachment
	err := r.DB.Model(&issueAttachmentRow{}).
		Select("id", "name", "kind", "media_type", "size").
		Where("issue_id = ?", issueID).
		Order("position").
		Find(&items).Error
	return items, err
}

func (r *IssuesRepo) IssueAttachment(issueID, attachmentID string) (IssueAttachment, error) {
	var row issueAttachmentRow
	err := r.DB.Where("issue_id = ? AND id = ?", issueID, attachmentID).Take(&row).Error
	return row.IssueAttachment, err
}

func (r *IssuesRepo) IssueAttachmentsWithData(issueID string) ([]IssueAttachment, error) {
	var rows []issueAttachmentRow
	err := r.DB.Where("issue_id = ?", issueID).Order("position").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]IssueAttachment, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.IssueAttachment)
	}
	return out, nil
}

func (r *IssuesRepo) IssueImagesWithData(issueID string) ([]IssueImage, error) {
	var rows []issueImageRow
	err := r.DB.Where("issue_id = ?", issueID).Order("position").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]IssueImage, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.IssueImage)
	}
	return out, nil
}

func (r *IssuesRepo) CreateIssueWithAssets(issue domain.Issue, images []IssueImage, attachments []IssueAttachment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	issue, err := r.prepareIssueForSave(issue, false, false, nil)
	if err != nil {
		return err
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		return createIssueWithAssets(tx, issue, images, attachments)
	})
}

func createIssueWithAssets(tx *gorm.DB, issue domain.Issue, images []IssueImage, attachments []IssueAttachment) error {
	if err := tx.Table("issues").Create(issueValues(issue)).Error; err != nil {
		return err
	}
	for position, image := range images {
		row := issueImageRow{IssueID: issue.ID, IssueImage: image, Position: position}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	for position, att := range attachments {
		if att.Size == 0 && len(att.Data) > 0 {
			att.Size = int64(len(att.Data))
		}
		row := issueAttachmentRow{IssueID: issue.ID, IssueAttachment: att, Position: position}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *IssuesRepo) AddIssueAttachments(issueID string, attachments []IssueAttachment, maxCount int, maxTotalBytes int64) ([]IssueAttachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var added []IssueAttachment
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockIssueAttachmentOwner(tx, issueID); err != nil {
			return err
		}
		var existing []issueAttachmentRow
		if err := tx.Select("id", "size", "position").Where("issue_id = ?", issueID).Order("position").Find(&existing).Error; err != nil {
			return err
		}
		if maxCount > 0 && len(existing)+len(attachments) > maxCount {
			return ErrIssueAttachmentCountLimit
		}
		var total int64
		nextPos := 0
		for _, row := range existing {
			total += row.Size
			if row.Position >= nextPos {
				nextPos = row.Position + 1
			}
		}
		for _, att := range attachments {
			sz := att.Size
			if sz == 0 && len(att.Data) > 0 {
				sz = int64(len(att.Data))
			}
			total += sz
			if maxTotalBytes > 0 && total > maxTotalBytes {
				return ErrIssueAttachmentTotalLimit
			}
		}
		added = make([]IssueAttachment, 0, len(attachments))
		for i, att := range attachments {
			if att.Size == 0 && len(att.Data) > 0 {
				att.Size = int64(len(att.Data))
			}
			row := issueAttachmentRow{IssueID: issueID, IssueAttachment: att, Position: nextPos + i}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			meta := att
			meta.Data = nil
			added = append(added, meta)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return added, nil
}

func (r *IssuesRepo) DeleteIssueAttachment(issueID, attachmentID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted bool
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockIssueAttachmentOwner(tx, issueID); err != nil {
			return err
		}
		res := tx.Where("issue_id = ? AND id = ?", issueID, attachmentID).Delete(&issueAttachmentRow{})
		deleted = res.RowsAffected > 0
		return res.Error
	})
	return deleted && err == nil, err
}

func (r *IssuesRepo) lockIssueAttachmentOwner(tx *gorm.DB, issueID string) error {
	var issue issueRow
	err := r.locking(tx.Select("id").Where("id = ?", issueID)).Take(&issue).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrIssueNotFound
	}
	return err
}

func copyIssueAttachmentsTx(tx *gorm.DB, previousID, nextID string) error {
	var attachments []issueAttachmentRow
	if err := tx.Where("issue_id = ?", previousID).Find(&attachments).Error; err != nil {
		return err
	}
	for _, att := range attachments {
		att.IssueID = nextID
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&att).Error; err != nil {
			return err
		}
	}
	return nil
}
