-- Optional for existing MySQL 8 / InnoDB deployments. Back up first and
-- plan for index-build space and brief metadata locks. Fresh installations
-- already use status first. Leave custom, missing and corrected indexes alone.
SET @lf_lease_ddl = IF((
    SELECT COUNT(*) = 2 AND SUM(
        NON_UNIQUE = 1 AND INDEX_TYPE = 'BTREE' AND IS_VISIBLE = 'YES'
        AND SUB_PART IS NULL AND COLLATION = 'A' AND INDEX_COMMENT = ''
        AND ((SEQ_IN_INDEX = 1 AND COLUMN_NAME = 'lease_until')
          OR (SEQ_IN_INDEX = 2 AND COLUMN_NAME = 'status'))
    ) = 2
    FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'runner_tasks'
      AND INDEX_NAME = 'idx_runner_tasks_lease'
), 'ALTER TABLE `runner_tasks` DROP INDEX `idx_runner_tasks_lease`, ADD INDEX `idx_runner_tasks_lease` (`status`, `lease_until`), ALGORITHM=INPLACE, LOCK=NONE', 'DO 0');
PREPARE lf_lease_index FROM @lf_lease_ddl;
EXECUTE lf_lease_index;
DEALLOCATE PREPARE lf_lease_index;
