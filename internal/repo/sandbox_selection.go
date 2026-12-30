package repo

import (
	"database/sql"
	"errors"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"

	"gorm.io/gorm"
)

const (
	// SandboxUnavailableWorkflowMessage is the non-leaking LOOP reference error.
	SandboxUnavailableWorkflowMessage = "所选运行沙箱不可用，请重新选择或选择由 Agent 选择"
	// SandboxUnavailableRepoMessage is the non-leaking repository reference error.
	SandboxUnavailableRepoMessage = "所选首选沙箱不可用，请重新选择或选择跟随 LOOP 的设置"
	// SandboxShareConfirmMessage asks confirmation before sharing a private sandbox.
	SandboxShareConfirmMessage = "共享 LOOP 绑定私有沙箱需确认后一并共享"
	// SandboxShareDeniedMessage is the exact user-facing text required when a
	// confirmed share lacks sandbox sharing permission.
	SandboxShareDeniedMessage = "你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。"
)

// PutWorkflowWithSandboxSharing validates the final sandbox reference inside a
// transaction and optionally shares a confirmed private sandbox atomically
// with the LOOP save. It never backfills DefaultSandboxProfileID for a missing
// or blank fixed sandboxProfileId.
func (r *CatalogRepo) PutWorkflowWithSandboxSharing(v domain.WorkflowDefinition, confirmShareSandbox bool, canShareSandbox func(domain.SandboxProfile) bool) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		catalog := *r
		catalog.deps = &deps{DB: tx}
		catalog.notifications = &NotificationsRepo{deps: catalog.deps}

		if v.AutoSelectSandbox {
			v.SandboxProfileID = ""
		} else {
			projectID := strings.TrimSpace(v.ProjectID)
			if old, ok := catalog.storedWorkflow(v.ID); ok && projectID == "" {
				projectID = old.ProjectID
			}
			id := strings.TrimSpace(v.SandboxProfileID)
			profile, ok, err := catalog.sandboxForUpdate(id)
			if err != nil {
				return err
			}
			if id == "" || !ok || !domain.CatalogVisible(profile.ProjectID, profile.Shared, projectID) {
				return apperr.New(apperr.Invalid, SandboxUnavailableWorkflowMessage).
					With("code", domain.SandboxReferenceUnavailableCode)
			}
			v.SandboxProfileID = id
			if v.Shared && !profile.Shared {
				if !confirmShareSandbox {
					return apperr.New(apperr.Conflict, SandboxShareConfirmMessage).
						With("code", domain.SandboxShareConfirmationRequiredCode)
				}
				if profile.ProjectID != projectID || canShareSandbox == nil || !canShareSandbox(profile) {
					return apperr.New(apperr.Forbidden, SandboxShareDeniedMessage)
				}
				profile.Shared = true
				if err := catalog.PutSandbox(profile); err != nil {
					return err
				}
			}
		}
		if err := catalog.ValidateWorkflowSharing(v); err != nil {
			return apperr.New(apperr.Invalid, err.Error()).With("code", domain.SandboxReferenceUnavailableCode)
		}
		return catalog.putWorkflow(v, false)
	}, r.deps.sandboxTxOptions()...)
}

// PutSandboxWithGuard validates and writes a sandbox save inside one
// transaction that first locks the sandbox row on MySQL (FOR UPDATE) and then
// re-reads its stored profile. Every reference-dependent check must run inside
// guard through txCatalog (bound to the transaction handle) so unshare, driver
// switch and impact rules serialize with PutWorkflowWithSandboxSharing on the
// same sandbox row lock. A lock or guard error aborts the transaction without
// writing.
func (r *CatalogRepo) PutSandboxWithGuard(v domain.SandboxProfile, guard func(txCatalog *CatalogRepo, existing domain.SandboxProfile, exists bool) error) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		catalog := *r
		catalog.deps = &deps{DB: tx}
		existing, exists, err := catalog.sandboxForUpdate(v.ID)
		if err != nil {
			return err
		}
		if err := guard(&catalog, existing, exists); err != nil {
			return err
		}
		return catalog.PutSandbox(v)
	}, r.deps.sandboxTxOptions()...)
}

// sandboxTxOptions uses READ COMMITTED on MySQL so plain SELECTs issued after
// waiting on a sandbox row lock observe commits that landed before lock release
// (such as a concurrent unshare), instead of a REPEATABLE READ snapshot fixed
// by earlier reads in the same transaction. SQLite serializes writers on its
// single test connection already.
func (d *deps) sandboxTxOptions() []*sql.TxOptions {
	if d.isMySQL() {
		return []*sql.TxOptions{{Isolation: sql.LevelReadCommitted}}
	}
	return nil
}

// PutRepositoryWithSandboxCheck re-validates the final PreferredSandboxID of
// the repository inside a transaction before persisting it. It never writes
// sandbox sharing state.
func (r *CatalogRepo) PutRepositoryWithSandboxCheck(v domain.Repository) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		catalog := *r
		catalog.deps = &deps{DB: tx}
		catalog.projects = &ProjectsRepo{deps: catalog.deps}
		id := strings.TrimSpace(v.PreferredSandboxID)
		v.PreferredSandboxID = id
		if id != "" {
			profile, ok, err := catalog.sandboxForUpdate(id)
			if err != nil {
				return err
			}
			if !ok || !domain.RepositoryPreferredSandboxAllowed(profile, v.ProjectID) {
				return apperr.New(apperr.Invalid, SandboxUnavailableRepoMessage).
					With("code", domain.SandboxReferenceUnavailableCode)
			}
		}
		return catalog.PutRepository(v)
	}, r.deps.sandboxTxOptions()...)
}

// sandboxForUpdate locks the sandbox row on MySQL before reading it on r's DB
// handle so validation and a subsequent share/write serialize with concurrent
// unshare or delete transactions. Callers run inside a READ COMMITTED
// transaction (sandboxTxOptions) so the plain re-read sees every commit up to
// the lock. Lock acquisition failures are returned to abort the transaction
// (never treated as an absent row); missing rows still fall back to r.Sandbox
// for the reserved default profile.
func (r *CatalogRepo) sandboxForUpdate(id string) (domain.SandboxProfile, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.SandboxProfile{}, false, nil
	}
	if r.isMySQL() {
		var lockedID string
		if err := r.locking(r.DB.Table("sandboxes")).Select("id").Where("id = ?", id).Take(&lockedID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				profile, ok := r.Sandbox(id)
				return profile, ok, nil
			}
			return domain.SandboxProfile{}, false, err
		}
	}
	profile, ok := r.Sandbox(id)
	return profile, ok, nil
}
