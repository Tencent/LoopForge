package repo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ErrOIDCIdentityLinked reports that the provider identity already belongs to
// a different platform account. Linking must never silently re-point it.
var ErrOIDCIdentityLinked = errors.New("该企业账号已关联其他平台账号")

// Issuer and subject are case-sensitive, including on MySQL.
type oidcIdentityRow struct {
	Issuer    string    `gorm:"primaryKey;type:varbinary(512)"`
	Subject   string    `gorm:"primaryKey;type:varbinary(255)"`
	UserID    int64     `gorm:"not null;index:idx_oidc_identities_user"`
	// Nullable so a row inserted outside LinkOIDCIdentity (the upstream test
	// fixture does this) still satisfies the schema.
	LinkedAt *time.Time `gorm:"column:linked_at"`
	LinkedBy string     `gorm:"size:64;not null;default:''"`
}

func (oidcIdentityRow) TableName() string { return "oidc_identities" }

type OIDCLogin struct {
	State      string    `gorm:"primaryKey;size:64"`
	Browser    string    `gorm:"size:64;not null"`
	Nonce      string    `gorm:"size:64;not null"`
	Verifier   string    `gorm:"size:64;not null"`
	ReturnPath string    `gorm:"type:text;not null"`
	ExpiresAt  time.Time `gorm:"not null;index:idx_oidc_logins_expires"`
	// LinkUserID is set when this sign-in was started to attach an identity to
	// an existing account rather than to log in with one. The callback finishes
	// the link and does not issue a session from this flow.
	LinkUserID int64 `gorm:"not null;default:0"`
}

func (OIDCLogin) TableName() string { return "oidc_logins" }

// OIDCIdentity is the operator-facing view of a link.
type OIDCIdentity struct {
	Issuer   string    `json:"issuer"`
	Subject  string    `json:"subject"`
	LinkedAt time.Time `json:"linkedAt"`
	LinkedBy string    `json:"linkedBy"`
}

func (r *UsersRepo) UserByOIDCIdentity(ctx context.Context, issuer, subject string) (domain.User, error) {
	var identity oidcIdentityRow
	if err := r.DB.WithContext(ctx).Take(&identity, "issuer = ? AND subject = ?", issuer, subject).Error; err != nil {
		return domain.User{}, err
	}
	user, ok := r.User(identity.UserID)
	if !ok {
		return domain.User{}, gorm.ErrRecordNotFound
	}
	return user, nil
}

func (r *UsersRepo) CreateOIDCLogin(ctx context.Context, login OIDCLogin, now time.Time) error {
	db := r.DB.WithContext(ctx)
	if err := db.Where("expires_at <= ?", now).Delete(&OIDCLogin{}).Error; err != nil {
		return err
	}
	return db.Create(&login).Error
}

func (r *UsersRepo) ConsumeOIDCLogin(ctx context.Context, state, browser string, now time.Time) (OIDCLogin, error) {
	var login OIDCLogin
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.locking(tx).Take(&login, "state = ? AND browser = ? AND expires_at > ?", state, browser, now).Error; err != nil {
			return err
		}
		deleted := tx.Delete(&login)
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	return login, err
}

// LinkOIDCIdentity attaches a verified identity to an existing account.
//
// The identity comes from the provider, never from the caller, so the only
// thing a caller can choose is which account it lands on — and it has already
// proved control of that account with its password. Re-pointing an identity
// that is bound to a different account is refused instead of silently moved.
func (r *UsersRepo) LinkOIDCIdentity(ctx context.Context, issuer, subject string, userID int64, linkedBy string, now time.Time) error {
	if issuer == "" || subject == "" || userID <= 0 {
		return errors.New("identity and account are required")
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing oidcIdentityRow
		err := r.locking(tx).Take(&existing, "issuer = ? AND subject = ?", issuer, subject).Error
		switch {
		case err == nil && existing.UserID != userID:
			return ErrOIDCIdentityLinked
		case err == nil:
			// Already linked to this account: refresh provenance, keep it idempotent.
			return tx.Model(&oidcIdentityRow{}).
				Where("issuer = ? AND subject = ?", issuer, subject).
				Updates(map[string]any{"linked_at": now, "linked_by": linkedBy}).Error
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		err = tx.Create(&oidcIdentityRow{
			Issuer: issuer, Subject: subject, UserID: userID, LinkedAt: &now, LinkedBy: linkedBy,
		}).Error
		// Two concurrent links can both miss the row above; the primary key
		// then rejects one of them. MySQL says "Duplicate entry", SQLite says
		// "UNIQUE constraint failed", so match either and report the same
		// conflict the sequential path returns instead of a driver error.
		if err != nil {
			lowered := strings.ToLower(err.Error())
			if strings.Contains(lowered, "duplicate") || strings.Contains(lowered, "unique constraint") {
				return ErrOIDCIdentityLinked
			}
		}
		return err
	})
}

// ErrOIDCLoginTaken reports that the name the identity wants to claim already
// belongs to an account this identity is not linked to.
var ErrOIDCLoginTaken = errors.New("该企业账号的用户名已被占用")

// OIDCLoginTakenError carries the name that blocked provisioning. The sign-in
// page needs it to pre-fill the password form, because the way forward is to
// sign in as that account and bind the identity to it by hand. It unwraps to
// ErrOIDCLoginTaken so callers can keep testing with errors.Is.
type OIDCLoginTakenError struct{ LoginName string }

func (e OIDCLoginTakenError) Error() string { return ErrOIDCLoginTaken.Error() }

func (OIDCLoginTakenError) Unwrap() error { return ErrOIDCLoginTaken }

// EnsureOIDCAccount resolves a verified identity to an account, provisioning
// one on first sign-in. It is the auto-enrolment path (the way new-api and
// mcphub behave): a first-time user does not have to create a password account
// and link it afterwards.
//
// The identity is the only key. A name from the provider is a hint used to
// label a new account; if that name already belongs to someone else the login
// is refused rather than attached, because silently handing one person's
// account to another is the one outcome that is never acceptable.
func (r *UsersRepo) EnsureOIDCAccount(ctx context.Context, issuer, subject, loginHint, displayHint string) (domain.User, error) {
	user, err := r.UserByOIDCIdentity(ctx, issuer, subject)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.User{}, err
	}
	login := normaliseOIDCLogin(loginHint)
	display := strings.TrimSpace(displayHint)
	if display == "" {
		display = login
	}
	var created domain.User
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Re-check under the transaction: two tabs finishing at once must
		// converge on one account, not create two.
		var existing oidcIdentityRow
		err := r.locking(tx).Take(&existing, "issuer = ? AND subject = ?", issuer, subject).Error
		if err == nil {
			created, _ = r.User(existing.UserID)
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if login == "" {
			// No usable name in the token: derive a stable one from the
			// subject so the account is still identifiable and reproducible.
			login = oidcSubjectLogin(subject)
		}
		var present int64
		if err := tx.Model(&userRow{}).Where("login_name = ?", login).Count(&present).Error; err != nil {
			return err
		}
		if present > 0 {
			return OIDCLoginTakenError{LoginName: login}
		}
		now := time.Now().UTC()
		// Not Create: userRow carries no auto-increment tag and GORM would
		// otherwise try to write an explicit id of 0.
		if err := tx.Exec("INSERT INTO users (login_name, chinese_name, created_at, updated_at) VALUES (?, ?, ?, ?)",
			login, display, now, now).Error; err != nil {
			lowered := strings.ToLower(err.Error())
			if strings.Contains(lowered, "duplicate") || strings.Contains(lowered, "unique constraint") {
				return OIDCLoginTakenError{LoginName: login}
			}
			return err
		}
		var row userRow
		if err := tx.Take(&row, "login_name = ?", login).Error; err != nil {
			return err
		}
		if err := tx.Create(&oidcIdentityRow{
			Issuer: issuer, Subject: subject, UserID: row.ID, LinkedAt: &now, LinkedBy: "oidc-auto",
		}).Error; err != nil {
			lowered := strings.ToLower(err.Error())
			if strings.Contains(lowered, "duplicate") || strings.Contains(lowered, "unique constraint") {
				return OIDCLoginTakenError{LoginName: login}
			}
			return err
		}
		created = domain.User{ID: row.ID, LoginName: row.LoginName, ChineseName: row.ChineseName, CreatedAt: now}
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	if created.ID == 0 {
		// The transaction found the identity after the first lookup missed it;
		// read the account back through the normal path.
		return r.UserByOIDCIdentity(ctx, issuer, subject)
	}
	return created, nil
}

// normaliseOIDCLogin maps a provider name onto the platform's login alphabet.
// Anything that cannot be represented is dropped rather than mangled, and the
// caller falls back to the subject-derived name.
func normaliseOIDCLogin(raw string) string {
	var b strings.Builder
	for _, c := range strings.TrimSpace(raw) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '.', c == '-':
			b.WriteRune(c)
		case c >= 'A' && c <= 'Z':
			b.WriteRune(c + ('a' - 'A'))
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.TrimLeft(b.String(), "_.-")
	if len(out) < 2 {
		return ""
	}
	return out
}

func oidcSubjectLogin(subject string) string {
	sum := sha256.Sum256([]byte(subject))
	return "oidc-" + hex.EncodeToString(sum[:])[:16]
}

// OIDCIdentitiesByUser lists the links an account can sign in with.
func (r *UsersRepo) OIDCIdentitiesByUser(ctx context.Context, userID int64) ([]OIDCIdentity, error) {
	var rows []oidcIdentityRow
	if err := r.DB.WithContext(ctx).
		Where("user_id = ?", userID).Order("linked_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OIDCIdentity, 0, len(rows))
	for _, row := range rows {
		identity := OIDCIdentity{Issuer: row.Issuer, Subject: row.Subject, LinkedBy: row.LinkedBy}
		if row.LinkedAt != nil {
			identity.LinkedAt = *row.LinkedAt
		}
		out = append(out, identity)
	}
	return out, nil
}

// DeleteOIDCIdentityByUser detaches every identity from an account so it falls
// back to password sign-in. The account itself and its data are untouched.
func (r *UsersRepo) DeleteOIDCIdentityByUser(ctx context.Context, userID int64) (int64, error) {
	result := r.DB.WithContext(ctx).Where("user_id = ?", userID).Delete(&oidcIdentityRow{})
	return result.RowsAffected, result.Error
}
