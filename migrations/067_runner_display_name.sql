-- 067（上游 053）: runners.display_name 列（执行机器所有者自定义名称）。
-- Optional additive DDL. Startup adds the column if it is missing.
-- NULL makes the name reported by the runner the default for existing rows.
SET @runner_display_name_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='runners') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runners' AND column_name='display_name') = 0,
 'ALTER TABLE runners ADD COLUMN display_name VARCHAR(120) NULL',
 'SELECT 1');
PREPARE runner_display_name_stmt FROM @runner_display_name_ddl;
EXECUTE runner_display_name_stmt;
DEALLOCATE PREPARE runner_display_name_stmt;
