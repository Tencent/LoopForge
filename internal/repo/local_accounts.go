package repo

import (
	"errors"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Local accounts are an optional identity adapter. User IDs, permissions and
// API tokens continue to use the upstream UsersRepo and TokensRepo.
type localAccountRow struct {
	UserID       int64  `gorm:"primaryKey;autoIncrement:false"`
	PasswordHash string `gorm:"size:128;not null"`
}

func (localAccountRow) TableName() string { return "local_accounts" }

// bcrypt only uses the first 72 bytes.
const (
	MinPasswordLength = 6
	MaxPasswordLength = 72
)

var errPasswordLength = fmt.Errorf("password must contain %d–%d bytes", MinPasswordLength, MaxPasswordLength)

func (r *UsersRepo) SetLocalPassword(userID int64, password string) error {
	if _, ok := r.User(userID); !ok {
		return errors.New("user not found")
	}
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return errPasswordLength
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return upsert(r.DB, "local_accounts", map[string]any{"user_id": userID, "password_hash": string(hash)})
}

var ErrLoginTaken = errors.New("login already exists")

func (r *UsersRepo) LocalAccountCount() (int64, error) {
	var n int64
	err := r.DB.Model(&localAccountRow{}).Count(&n).Error
	return n, err
}

// PlatformAccount is one user as listed under 平台管理 → 成员账号.
type PlatformAccount struct {
	UserID      int64  `json:"userId"`
	LoginName   string `json:"loginName"`
	ChineseName string `json:"chineseName,omitempty"`
	Admin       bool   `json:"admin"`
	// Password is false for users who sign in through GitHub or a gateway.
	Password        bool       `json:"password"`
	CodeBuddyAPIKey bool       `json:"codeBuddyApiKeyConfigured"`
	CreatedAt       *time.Time `json:"createdAt,omitempty"`
	// Disabled accounts cannot sign in; DisabledBy is the administrator.
	Disabled   bool       `json:"disabled"`
	DisabledAt *time.Time `json:"disabledAt,omitempty"`
	DisabledBy string     `json:"disabledBy,omitempty"`
}

// SetUserDisabled 停用 (disabled=true) or 启用 an account. Only the status
// columns change: the user's projects, credentials, password and history are
// kept, so 启用 restores access as it was. Re-disabling keeps the first time.
func (r *UsersRepo) SetUserDisabled(id int64, disabled bool, by string) (domain.User, error) {
	user, ok := r.User(id)
	if !ok {
		return domain.User{}, errors.New("user not found")
	}
	if disabled == user.Disabled() {
		return user, nil
	}
	if err := updateDisabled(r.DB, id, disabled, by); err != nil {
		return domain.User{}, err
	}
	user, _ = r.User(id)
	return user, nil
}

func updateDisabled(tx *gorm.DB, id int64, disabled bool, by string) error {
	now := time.Now().UTC()
	values := map[string]any{"disabled_at": nil, "disabled_by": "", "updated_at": now}
	if disabled {
		values["disabled_at"], values["disabled_by"] = now, by
	}
	return tx.Model(&userRow{}).Where("id = ?", id).Updates(values).Error
}

var (
	ErrDisableSelf     = errors.New("cannot disable your own account")
	ErrLastActiveAdmin = errors.New("cannot disable the last active platform administrator")
)

// SetPlatformAccountDisabled enforces the API safeguards. The recovery CLI
// deliberately keeps using SetUserDisabled without these restrictions.
func (r *UsersRepo) SetPlatformAccountDisabled(id int64, disabled bool, actorID int64, by string) error {
	return RetryDeadlock(func() error {
		return r.DB.Transaction(func(tx *gorm.DB) error {
			var target userRow
			if err := r.locking(tx).Where("id = ?", id).Take(&target).Error; err != nil {
				return err
			}
			if disabled && (id == actorID || target.LoginName == by) {
				return ErrDisableSelf
			}
			if disabled == (target.DisabledAt != nil && !target.DisabledAt.IsZero()) {
				return nil
			}
			if disabled && platformAccountAdmin(target.LoginName, target.PlatformRole) {
				if err := r.lockOtherActiveAdmin(tx, id); err != nil {
					return err
				}
			}
			return updateDisabled(tx, id, disabled, by)
		})
	})
}

// Lock only a surviving administrator by primary key. An unlocked directory
// read identifies candidates, but only the current locking read can authorize
// the change. RetryDeadlock covers two admins disabling each other.
func (r *UsersRepo) lockOtherActiveAdmin(tx *gorm.DB, id int64) error {
	var candidates []userRow
	if err := tx.Select("id", "login_name", "platform_role").
		Where("id <> ? AND disabled_at IS NULL", id).Order("id").Find(&candidates).Error; err != nil {
		return err
	}
	for _, u := range candidates {
		if !platformAccountAdmin(u.LoginName, u.PlatformRole) {
			continue
		}
		var current userRow
		err := r.locking(tx).Where("id = ? AND disabled_at IS NULL", u.ID).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if platformAccountAdmin(current.LoginName, current.PlatformRole) {
			return nil
		}
	}
	return ErrLastActiveAdmin
}

func platformAccountAdmin(login, role string) bool {
	return IsAllowlistedPlatformAdmin(login) || domain.IsPlatformAdmin(domain.User{PlatformRole: role})
}

// ListPlatformAccounts lists every user, oldest first.
func (r *UsersRepo) ListPlatformAccounts() ([]PlatformAccount, error) {
	return r.platformAccounts("")
}

func (r *UsersRepo) PlatformAccountsByLogin(login string) ([]PlatformAccount, error) {
	return r.platformAccounts(" WHERE "+r.loginNamePredicate(), login)
}

func (r *UsersRepo) PlatformAccountByID(id int64) (PlatformAccount, error) {
	accounts, err := r.platformAccounts(" WHERE u.id=?", id)
	if err != nil {
		return PlatformAccount{}, err
	}
	if len(accounts) == 0 {
		return PlatformAccount{}, gorm.ErrRecordNotFound
	}
	return accounts[0], nil
}

func (r *UsersRepo) platformAccounts(filter string, args ...any) ([]PlatformAccount, error) {
	var rows []struct {
		ID           int64
		LoginName    string
		ChineseName  string
		PlatformRole string
		CreatedAt    *time.Time
		DisabledAt   *time.Time
		DisabledBy   string
		HasPassword  bool
		HasKey       bool
	}
	err := r.DB.Raw(`SELECT u.id, u.login_name, u.chinese_name, u.platform_role, u.created_at,
		u.disabled_at, COALESCE(u.disabled_by, '') AS disabled_by,
		(l.user_id IS NOT NULL) AS has_password,
		(c.codebuddy_api_key IS NOT NULL AND c.codebuddy_api_key <> '') AS has_key
		FROM users u
		LEFT JOIN local_accounts l ON l.user_id = u.id
		LEFT JOIN user_configs c ON c.user_id = u.id`+filter+` ORDER BY u.id ASC`, args...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]PlatformAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, PlatformAccount{
			UserID: row.ID, LoginName: row.LoginName, ChineseName: row.ChineseName,
			Admin:    platformAccountAdmin(row.LoginName, row.PlatformRole),
			Password: row.HasPassword, CodeBuddyAPIKey: row.HasKey, CreatedAt: row.CreatedAt,
			Disabled: row.DisabledAt != nil && !row.DisabledAt.IsZero(), DisabledAt: row.DisabledAt, DisabledBy: row.DisabledBy,
		})
	}
	return out, nil
}

// CreateLocalAccount registers a new password account; it never takes over an
// existing user row.
func (r *UsersRepo) CreateLocalAccount(login, password string, admin bool) (domain.User, error) {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return domain.User{}, errPasswordLength
	}
	if _, exists := r.UserByLoginName(login); exists {
		return domain.User{}, ErrLoginTaken
	}
	if err := r.PutUser(domain.User{LoginName: login, ChineseName: login}); err != nil {
		return domain.User{}, err
	}
	u, ok := r.UserByLoginName(login)
	if !ok {
		return domain.User{}, errors.New("could not read account")
	}
	if err := r.SetLocalPassword(u.ID, password); err != nil {
		return domain.User{}, err
	}
	if admin {
		if err := r.SetUserPlatformRole(u.ID, domain.PlatformRoleAdmin); err != nil {
			return domain.User{}, err
		}
	}
	return u, nil
}

// Always perform bcrypt work, including for unknown users, to avoid exposing
// the account list through response timing.
var dummyPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("unused-account-password"), bcrypt.DefaultCost)

func (r *UsersRepo) CheckLocalPassword(userID int64, password string) bool {
	var row localAccountRow
	err := r.DB.Where("user_id = ?", userID).First(&row).Error
	hash := []byte(row.PasswordHash)
	if err != nil {
		hash = dummyPasswordHash
	}
	valid := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
	return err == nil && valid
}
