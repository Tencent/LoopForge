package repo

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"agentflow/internal/objectstore"
	"gorm.io/gorm"
)

func previewObjectID(sha string) string { return objectstore.Identity("previews", "", sha) }

func (r *PreviewsRepo) saveRemotePreview(s *objectstore.Store, sha string, data []byte) error {
	var existing previewBlobRow
	err := r.DB.Select("sha256").Where("sha256 = ?", sha).Take(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	token, err := stageObject(context.Background(), r.DB, s, previewObjectID(sha), sha, data)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	row := previewBlobRow{SHA256: sha, Size: int64(len(data)), Content: []byte{}, ObjectToken: token, Created: &now}
	err = r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return claimObject(tx, token)
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil
	}
	return err
}

// TransferPreview is an explicitly selected migration unit. Compare and
// swap the old token so a concurrent deletion cannot recreate a preview.
func (r *PreviewsRepo) TransferPreview(ctx context.Context, sha, action string, apply bool) (int64, error) {
	var row previewBlobRow
	db := r.DB.WithContext(ctx)
	if err := db.Where("sha256 = ?", sha).Take(&row).Error; err != nil {
		return 0, err
	}
	s, err := objectstore.Required()
	if err != nil {
		return 0, err
	}
	identity := previewObjectID(row.SHA256)
	var token string
	var data []byte
	switch action {
	case "verify":
		return row.Size, s.VerifyTo(ctx, identity, row.ObjectToken, row.Size, row.SHA256, io.Discard)
	case "migrate":
		if row.ObjectToken != "" || !s.Eligible(row.Size) {
			return 0, os.ErrInvalid
		}
		if int64(len(row.Content)) != row.Size || objectstore.Digest(row.Content) != row.SHA256 {
			return 0, objectstore.ErrIntegrity
		}
		if !apply {
			return row.Size, nil
		}
		token, err = stageObject(ctx, db, s, identity, row.SHA256, row.Content)
		data = []byte{}
	case "restore":
		if row.ObjectToken == "" {
			return 0, os.ErrInvalid
		}
		if !apply {
			return row.Size, nil
		}
		data, err = s.Bytes(ctx, identity, row.ObjectToken, row.Size, row.SHA256)
	default:
		return 0, os.ErrInvalid
	}
	if err != nil {
		return 0, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&previewBlobRow{}).Where("sha256 = ? AND object_token = ?", row.SHA256, row.ObjectToken).Updates(map[string]any{"content": data, "object_token": token})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if token != "" {
			return claimObject(tx, token)
		}
		return queueObject(tx, identity, row.ObjectToken)
	})
	return row.Size, err
}
