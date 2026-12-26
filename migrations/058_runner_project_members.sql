-- Optional additive DDL. AutoMigrate also creates this nullable column.
-- Existing project-wide shares stay in shared_project_ids. No backfill.
SET @runner_members_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='runners') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runners' AND column_name='shared_project_members') = 0,
 'ALTER TABLE runners ADD COLUMN shared_project_members JSON NULL', 'SELECT 1');
PREPARE runner_members_stmt FROM @runner_members_ddl;
EXECUTE runner_members_stmt;
DEALLOCATE PREPARE runner_members_stmt;
