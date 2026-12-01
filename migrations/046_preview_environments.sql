-- Compose preview environments: one isolated `docker compose` project per
-- requirement × repository on the dedicated preview runner
-- (docs/proposals/compose-preview-environments.md). id is the env id
-- pe-<10 hex>; issue_id is empty for runs and conversations without a
-- requirement. conversation_id is the conversation that last deployed it.
-- admin_password is plain text (sandbox previews only).
--
-- Apply manually (idempotent); startup AutoMigrate also creates this table.
-- PostgreSQL: migrations/postgres/046_preview_environments.sql.

CREATE TABLE IF NOT EXISTS preview_environments (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  project_id VARCHAR(64) NOT NULL DEFAULT '',
  issue_id VARCHAR(64) NOT NULL DEFAULT '',
  conversation_id VARCHAR(64) NOT NULL DEFAULT '',
  repository_id VARCHAR(64) NOT NULL DEFAULT '',
  runner_id VARCHAR(64) NOT NULL DEFAULT '',
  last_run_id VARCHAR(64) NOT NULL DEFAULT '',
  branch VARCHAR(255) NOT NULL DEFAULT '',
  sha VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT '',
  url VARCHAR(1024) NOT NULL DEFAULT '',
  admin_password VARCHAR(128) NOT NULL DEFAULT '',
  last_error TEXT NULL,
  claim_nonce VARCHAR(32) NOT NULL DEFAULT '',
  deployed_at DATETIME(3) NULL,
  destroyed_at DATETIME(3) NULL,
  created_at DATETIME(3) NULL,
  updated_at DATETIME(3) NULL,
  INDEX idx_preview_envs_issue (issue_id),
  INDEX idx_preview_envs_conversation (conversation_id),
  INDEX idx_preview_envs_run (last_run_id),
  INDEX idx_preview_envs_status (status)
) DEFAULT CHARSET=utf8mb4;

-- Databases that ran an earlier draft of this file have the table without
-- conversation_id; add the column and its index only when missing (MySQL 8
-- has no ADD COLUMN IF NOT EXISTS).
SET @lf_has_col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'preview_environments' AND COLUMN_NAME = 'conversation_id');
SET @lf_sql := IF(@lf_has_col = 0,
  'ALTER TABLE preview_environments ADD COLUMN conversation_id VARCHAR(64) NOT NULL DEFAULT '''' AFTER issue_id',
  'DO 0');
PREPARE lf_stmt FROM @lf_sql;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;
SET @lf_has_idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'preview_environments' AND INDEX_NAME = 'idx_preview_envs_conversation');
SET @lf_sql := IF(@lf_has_idx = 0,
  'CREATE INDEX idx_preview_envs_conversation ON preview_environments (conversation_id)',
  'DO 0');
PREPARE lf_stmt FROM @lf_sql;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;
