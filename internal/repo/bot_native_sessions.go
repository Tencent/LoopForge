package repo

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// botNativeSessionRow maps one Bot model turn to the native CLI session it
// ran in. It is written before the CLI starts, so every Bot-originated native
// log can later be located and cleaned without touching other sources that
// share the user's CLI home. One Bot conversation maps to many rows: one per
// interaction and per native session actually created.
type botNativeSessionRow struct {
	ID                 string    `gorm:"primaryKey;size:64"`
	ConfigID           string    `gorm:"size:191;index"`
	ProjectID          string    `gorm:"size:191"`
	UserID             int64     `gorm:"index"`
	ConversationID     string    `gorm:"size:64"`
	BotSessionID       string    `gorm:"size:64;index"`
	InteractionID      string    `gorm:"size:64;index"`
	Engine             string    `gorm:"size:32"`
	RequestedSessionID string    `gorm:"size:191"`
	NativeSessionID    string    `gorm:"size:191;index"`
	RunnerID           string    `gorm:"size:191;default:'';index:idx_bot_native_runner_home,priority:1"`
	RunnerSessionKey   string    `gorm:"size:64;default:'';index:idx_bot_native_runner_home,priority:2"`
	LeaseUntilUS       int64     `gorm:"not null;default:0"`
	StorageScope       string    `gorm:"size:64"`
	LogPath            string    `gorm:"size:512"`
	Status             string    `gorm:"size:16;index"`
	CleanupStatus      string    `gorm:"size:16"`
	CleanupDetail      string    `gorm:"size:255"`
	CreatedAt          time.Time `gorm:"index"`
	FinishedAt         *time.Time
	CleanedAt          *time.Time
}

func (botNativeSessionRow) TableName() string { return "bot_native_sessions" }

// BotNativeSession is the input for a new mapping.
type BotNativeSession struct {
	ConfigID, ProjectID, ConversationID, BotSessionID, InteractionID string
	UserID                                                           int64
	Engine, RequestedSessionID, StorageScope                         string
	RunnerID, RunnerSessionKey                                       string
}

// StartBotNativeSession records the mapping before the CLI process starts.
// A failure must stop the turn: an unmapped Bot log could not be cleaned.
func (r *AssistantRepo) StartBotNativeSession(in BotNativeSession) (string, error) {
	row := botNativeSessionRow{ID: "bns-" + randomHex(12), ConfigID: in.ConfigID, ProjectID: in.ProjectID, UserID: in.UserID, ConversationID: in.ConversationID, BotSessionID: in.BotSessionID, InteractionID: in.InteractionID, Engine: in.Engine, RequestedSessionID: in.RequestedSessionID, StorageScope: in.StorageScope, RunnerID: in.RunnerID, RunnerSessionKey: in.RunnerSessionKey, Status: "started", CreatedAt: time.Now().UTC()}
	if in.StorageScope == BotNativeScopeRunner {
		err := r.DB.Transaction(func(tx *gorm.DB) error {
			now, err := r.dbNowUS(tx)
			if err != nil {
				return err
			}
			row.LeaseUntilUS = now + botNativeLeaseTTL.Microseconds()
			return tx.Create(&row).Error
		})
		return row.ID, err
	}
	return row.ID, r.DB.Create(&row).Error
}

// FinishBotNativeSession stores the native session ID the CLI reported and the
// terminal state. When the CLI created a different session than the mapping
// already records, a new mapping row is added so both stay traceable.
func (r *AssistantRepo) FinishBotNativeSession(id, nativeSessionID, status string) (string, error) {
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var row botNativeSessionRow
		if err := r.locking(tx).First(&row, "id = ?", id).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if row.StorageScope == BotNativeScopeRunner {
			clock, err := r.dbNowUS(tx)
			if err != nil {
				return err
			}
			if row.Status != "started" || row.LeaseUntilUS <= clock || row.CleanupStatus != "" {
				return errBotNativeLeaseLost
			}
		}
		if row.NativeSessionID != "" && nativeSessionID != "" && row.NativeSessionID != nativeSessionID {
			if row.StorageScope == BotNativeScopeRunner {
				if err := tx.Model(&row).Updates(map[string]any{"status": status, "finished_at": now, "lease_until_us": 0}).Error; err != nil {
					return err
				}
			}
			extra := row
			extra.LeaseUntilUS = 0
			extra.ID, extra.NativeSessionID, extra.Status, extra.CreatedAt, extra.FinishedAt = "bns-"+randomHex(12), nativeSessionID, status, now, &now
			id = extra.ID
			return tx.Create(&extra).Error
		}
		updates := map[string]any{"status": status, "finished_at": now, "lease_until_us": 0}
		if nativeSessionID != "" {
			updates["native_session_id"] = nativeSessionID
		}
		return tx.Model(&botNativeSessionRow{}).Where("id = ?", id).Updates(updates).Error
	})
	return id, err
}

// BotNativeSessions lists mappings of one interaction (diagnostics, tests).
func (r *AssistantRepo) BotNativeSessions(interactionID string) ([]BotNativeSession, []string, error) {
	var rows []botNativeSessionRow
	if err := r.DB.Where("interaction_id = ?", interactionID).Order("created_at, id").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	out := make([]BotNativeSession, 0, len(rows))
	native := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, BotNativeSession{ConfigID: row.ConfigID, ProjectID: row.ProjectID, ConversationID: row.ConversationID, BotSessionID: row.BotSessionID, InteractionID: row.InteractionID, UserID: row.UserID, Engine: row.Engine, RequestedSessionID: row.RequestedSessionID, StorageScope: row.StorageScope, RunnerID: row.RunnerID, RunnerSessionKey: row.RunnerSessionKey})
		native = append(native, row.NativeSessionID+"|"+row.Status)
	}
	return out, native, nil
}

// BotNativeScopeRunner identifies a retained isolated transient home, never a
// Runner login directory or a Studio conversation.
const BotNativeScopeRunner = "runner-bot-transient"
const botNativeLeaseTTL = 2 * time.Minute

var errBotNativeLeaseLost = errors.New("Bot native session lease lost")

// BeginBotNativeLease fences a terminal retry against recovery and retention.
func (r *AssistantRepo) BeginBotNativeLease(id string) error {
	q := r.DB.Model(&botNativeSessionRow{}).Where("id = ? AND storage_scope = ? AND (cleanup_status = '' OR cleanup_status IS NULL)", id, BotNativeScopeRunner).
		Where("(status = 'started' AND lease_until_us > "+r.dbNowUSSQL()+") OR status IN ?", []string{"completed", "failed"}).
		Updates(map[string]any{"status": "started", "finished_at": nil, "lease_until_us": gorm.Expr("CASE WHEN lease_until_us >= ("+r.dbNowUSSQL()+" + ?) THEN lease_until_us + 1 ELSE ("+r.dbNowUSSQL()+" + ?) END", botNativeLeaseTTL.Microseconds(), botNativeLeaseTTL.Microseconds())})
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return errBotNativeLeaseLost
	}
	return nil
}

// RenewBotNativeLease uses the database clock so another API instance cannot
// reclaim live work because its own clock runs ahead.
func (r *AssistantRepo) RenewBotNativeLease(id string) error {
	q := r.DB.Model(&botNativeSessionRow{}).Where("id = ? AND storage_scope = ? AND status = 'started' AND lease_until_us > "+r.dbNowUSSQL(), id, BotNativeScopeRunner).
		UpdateColumn("lease_until_us", gorm.Expr("CASE WHEN lease_until_us >= ("+r.dbNowUSSQL()+" + ?) THEN lease_until_us + 1 ELSE ("+r.dbNowUSSQL()+" + ?) END", botNativeLeaseTTL.Microseconds(), botNativeLeaseTTL.Microseconds()))
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return errBotNativeLeaseLost
	}
	return nil
}
