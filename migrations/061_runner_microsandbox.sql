-- Optional additive DDL for Microsandbox readiness (FR-004). Startup also adds
-- missing columns/tables via autoMigrateIncremental; both paths are idempotent.

SET @runner_online_seq_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='runners') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runners' AND column_name='online_seq') = 0,
 'ALTER TABLE runners ADD COLUMN online_seq BIGINT NOT NULL DEFAULT 0',
 'SELECT 1');
PREPARE runner_online_seq_stmt FROM @runner_online_seq_ddl;
EXECUTE runner_online_seq_stmt;
DEALLOCATE PREPARE runner_online_seq_stmt;

SET @runner_msb_table_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='runner_microsandbox') = 0,
 'CREATE TABLE runner_microsandbox (
   runner_id VARCHAR(64) PRIMARY KEY,
   ready BOOLEAN NOT NULL DEFAULT FALSE,
   doctor_ready BOOLEAN NOT NULL DEFAULT FALSE,
   docker_ready BOOLEAN NOT NULL DEFAULT FALSE,
   msb_version VARCHAR(64) NULL,
   docker_version VARCHAR(64) NULL,
   checked_at DATETIME(6) NULL,
   message VARCHAR(512) NOT NULL DEFAULT '''',
   online_seq BIGINT NOT NULL DEFAULT 0,
   updated_at DATETIME(6) NULL
 ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4',
 'SELECT 1');
PREPARE runner_msb_table_stmt FROM @runner_msb_table_ddl;
EXECUTE runner_msb_table_stmt;
DEALLOCATE PREPARE runner_msb_table_stmt;
