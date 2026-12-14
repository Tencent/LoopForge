-- Optional additive DDL for MySQL installations without GORM AutoMigrate.
-- Existing tasks continue to use the JSON fallback until their next write.
-- Keep the original task JSON for mixed-version readers and rollback.

SET @lf_ddl = IF(
 EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='runner_tasks')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='runner_tasks' AND column_name='run_id'),
 'ALTER TABLE runner_tasks ADD COLUMN run_id VARCHAR(64) NULL', 'SELECT 1');
PREPARE lf_stmt FROM @lf_ddl;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;

SET @lf_ddl = IF(
 EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='runner_tasks')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='runner_tasks' AND column_name='action'),
 'ALTER TABLE runner_tasks ADD COLUMN action VARCHAR(64) NULL', 'SELECT 1');
PREPARE lf_stmt FROM @lf_ddl;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;

SET @lf_ddl = IF(
 EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='runner_tasks')
 AND NOT EXISTS(SELECT 1 FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='runner_tasks' AND index_name='idx_runner_tasks_run_state'),
 'ALTER TABLE runner_tasks ADD INDEX idx_runner_tasks_run_state (run_id,status)', 'SELECT 1');
PREPARE lf_stmt FROM @lf_ddl;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;

SET @lf_ddl = IF(
 EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='issues')
 AND NOT EXISTS(SELECT 1 FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='issues' AND index_name='idx_issues_page'),
 'ALTER TABLE issues ADD INDEX idx_issues_page (project_id,updated_at,number,id)', 'SELECT 1');
PREPARE lf_stmt FROM @lf_ddl;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;
