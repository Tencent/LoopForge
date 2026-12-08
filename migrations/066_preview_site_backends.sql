-- 066（上游 052）: run_previews.site_backends 列（多前端仓库预览的各站点后端）。
-- Optional additive DDL. Startup adds the column if it is missing.
-- NULL leaves existing previews on their current backend default.
SET @preview_site_backends_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='run_previews') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='run_previews' AND column_name='site_backends') = 0,
 'ALTER TABLE run_previews ADD COLUMN site_backends LONGTEXT NULL',
 'SELECT 1');
PREPARE preview_site_backends_stmt FROM @preview_site_backends_ddl;
EXECUTE preview_site_backends_stmt;
DEALLOCATE PREPARE preview_site_backends_stmt;
