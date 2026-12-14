-- Optional additive DDL when platform-managed index creation is disabled.
-- Inspect running turns by workspace without reading chat transcripts.
SET @lf_ddl = IF(
 EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='assistant_generations' AND column_name='workspace_run_id')
 AND NOT EXISTS(SELECT 1 FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='assistant_generations' AND index_name='idx_assistant_workspace_run'),
 'ALTER TABLE assistant_generations ADD INDEX idx_assistant_workspace_run (workspace_run_id)', 'SELECT 1');
PREPARE lf_stmt FROM @lf_ddl;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;
