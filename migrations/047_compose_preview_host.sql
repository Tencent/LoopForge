-- Compose preview host onboarding (docs/proposals/compose-preview-environments.md §9).
-- compose_preview_hosts holds the single platform preview host (id 'default'):
-- the runner chosen on the 执行机器 page, its URL template, the HMAC secret
-- shared with that runner, and a version that only grows. runners.preview_host
-- is the capability a runner started with --preview-host reports (JSON).
--
-- Apply manually (idempotent); startup AutoMigrate also creates both.
-- PostgreSQL: migrations/postgres/047_compose_preview_host.sql.

CREATE TABLE IF NOT EXISTS compose_preview_hosts (
  id VARCHAR(32) NOT NULL PRIMARY KEY,
  runner_id VARCHAR(64) NOT NULL DEFAULT '',
  base_url VARCHAR(1024) NOT NULL DEFAULT '',
  secret VARCHAR(128) NOT NULL DEFAULT '',
  version BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NULL,
  updated_at DATETIME(3) NULL
) DEFAULT CHARSET=utf8mb4;

SET @runners_preview_host_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runners' AND column_name='preview_host')=0,
 'ALTER TABLE runners ADD COLUMN preview_host JSON NULL',
 'SELECT 1');
PREPARE runners_preview_host_stmt FROM @runners_preview_host_ddl;
EXECUTE runners_preview_host_stmt;
DEALLOCATE PREPARE runners_preview_host_stmt;

-- Rotation grace: the secret a rotation replaced, kept until previous_until
-- (two minutes) so tickets can still be signed with it while the preview host
-- syncs the new one. Added separately so the script also upgrades a database
-- that ran an earlier copy of it.
SET @preview_prev_secret_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='compose_preview_hosts' AND column_name='previous_secret')=0,
 'ALTER TABLE compose_preview_hosts ADD COLUMN previous_secret VARCHAR(128) NOT NULL DEFAULT '''', ADD COLUMN previous_until DATETIME(3) NULL',
 'SELECT 1');
PREPARE preview_prev_secret_stmt FROM @preview_prev_secret_ddl;
EXECUTE preview_prev_secret_stmt;
DEALLOCATE PREPARE preview_prev_secret_stmt;
