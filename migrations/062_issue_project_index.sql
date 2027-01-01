-- Optional for existing MySQL 8 / InnoDB deployments. Back up first and
-- plan for index-build space and brief metadata locks. Fresh installations
-- use project_id first. Leave missing, customized and corrected indexes alone.
SET @lf_issue_ddl = IF((
    SELECT COUNT(*) = 2 AND SUM(
        NON_UNIQUE = 1 AND INDEX_TYPE = 'BTREE' AND IS_VISIBLE = 'YES'
        AND SUB_PART IS NULL AND COLLATION = 'A' AND INDEX_COMMENT = ''
        AND ((SEQ_IN_INDEX = 1 AND COLUMN_NAME = 'status')
          OR (SEQ_IN_INDEX = 2 AND COLUMN_NAME = 'project_id'))
    ) = 2
    FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'issues'
      AND INDEX_NAME = 'idx_issues_project_status'
) AND EXISTS (
    SELECT 1 FROM information_schema.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'issues' AND ENGINE = 'InnoDB'
) AND NOT EXISTS (
    SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'issues'
      AND SEQ_IN_INDEX = 1 AND COLUMN_NAME = 'project_id'
      AND SUB_PART IS NULL AND INDEX_TYPE = 'BTREE' AND IS_VISIBLE = 'YES'
), 'ALTER TABLE `issues` DROP INDEX `idx_issues_project_status`, ADD INDEX `idx_issues_project_status` (`project_id`, `status`), ALGORITHM=INPLACE, LOCK=NONE', 'DO 0');
PREPARE lf_issue_index FROM @lf_issue_ddl;
EXECUTE lf_issue_index;
DEALLOCATE PREPARE lf_issue_index;
