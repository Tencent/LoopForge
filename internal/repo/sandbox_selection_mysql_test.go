package repo

import (
	"os"
	"testing"
	"time"

	"agentflow/internal/domain"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestMySQLPutSandboxWithGuardLockErrorFailsClosed verifies that a lock
// acquisition failure (here an InnoDB row-lock wait timeout) aborts the
// transaction before guard and before PutSandbox, instead of being mistaken
// for "sandbox does not exist" and continuing unguarded.
func TestMySQLPutSandboxWithGuardLockErrorFailsClosed(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	base, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()

	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["innodb_lock_wait_timeout"] = "1"
	cfg.ParseTime = true
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{TranslateError: true, Logger: base.DB.Config.Logger})
	if err != nil {
		t.Fatal(err)
	}
	shortTimeoutStore := newStore(db)
	defer shortTimeoutStore.Close()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(8)

	id := "guard-lock-timeout-sb"
	_ = base.DB.Table("sandboxes").Where("id = ?", id).Delete(nil)
	defer base.DB.Table("sandboxes").Where("id = ?", id).Delete(nil)
	p := domain.SandboxProfile{ID: id, Name: id, ProjectID: "guard-lock-p", Driver: domain.SandboxDriverNative, Shared: true}
	if err := base.PutSandbox(p); err != nil {
		t.Fatal(err)
	}

	// Hold an explicit FOR UPDATE row lock from another connection and release
	// it shortly after the contender's 1s lock timeout fires but before any
	// second blocking upsert could simply rely on its own timeout.
	lockTx := base.DB.Begin()
	if lockTx.Error != nil {
		t.Fatal(lockTx.Error)
	}
	defer lockTx.Rollback()
	if err := lockTx.Exec("SELECT id FROM sandboxes WHERE id = ? FOR UPDATE", id).Error; err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		time.Sleep(1500 * time.Millisecond)
		lockTx.Rollback()
		close(released)
	}()
	defer func() { <-released }()

	update := p
	update.Shared = false
	guardCalled := false
	err = shortTimeoutStore.PutSandboxWithGuard(update, func(txCatalog *CatalogRepo, existing domain.SandboxProfile, exists bool) error {
		guardCalled = true
		return nil
	})
	if err == nil {
		t.Fatal("expected lock acquisition error, got nil")
	}
	if guardCalled {
		t.Fatal("guard ran despite sandbox lock acquisition failure")
	}
	got, ok := base.Sandbox(id)
	if !ok || !got.Shared {
		t.Fatalf("sandbox was modified on lock failure: %+v ok=%v", got, ok)
	}
}
