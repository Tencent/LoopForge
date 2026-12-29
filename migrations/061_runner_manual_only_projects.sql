-- Optional additive DDL. Startup adds the column if it is missing.
-- NULL preserves automatic eligibility for every existing share.
SET @runner_manual_only_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='runners') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runners' AND column_name='manual_only_project_ids') = 0,
 'ALTER TABLE runners ADD COLUMN manual_only_project_ids JSON NULL',
 'SELECT 1');
PREPARE runner_manual_only_stmt FROM @runner_manual_only_ddl;
EXECUTE runner_manual_only_stmt;
DEALLOCATE PREPARE runner_manual_only_stmt;
