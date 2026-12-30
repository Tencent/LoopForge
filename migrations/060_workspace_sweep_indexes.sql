-- Optional MySQL 8 / InnoDB indexes for installations with a large
-- proportion of already cleaned runs. No application startup dependency.
-- Review EXPLAIN, index size, write volume, backup and replication lag first.
-- Apply in a maintenance window. Online index builds still need temporary
-- space and brief metadata locks. Use a short session lock_wait_timeout.
-- Skip an existing visible BTREE with the same leading column. A name
-- collision with a different index stops the script for operator review.

SET @lf_sweep_ddl = IF(EXISTS (
    SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'runs'
      AND COLUMN_NAME = 'workspace_cleaned_at' AND SEQ_IN_INDEX = 1
      AND INDEX_TYPE = 'BTREE' AND SUB_PART IS NULL AND IS_VISIBLE = 'YES'
), 'DO 0', 'ALTER TABLE `runs` ADD INDEX `idx_runs_workspace_cleaned` (`workspace_cleaned_at`), ALGORITHM=INPLACE, LOCK=NONE');
PREPARE lf_sweep_index FROM @lf_sweep_ddl;
EXECUTE lf_sweep_index;
DEALLOCATE PREPARE lf_sweep_index;

SET @lf_sweep_ddl = IF(EXISTS (
    SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'run_workspace_checkpoints'
      AND COLUMN_NAME = 'lease_until' AND SEQ_IN_INDEX = 1
      AND INDEX_TYPE = 'BTREE' AND SUB_PART IS NULL AND IS_VISIBLE = 'YES'
), 'DO 0', 'ALTER TABLE `run_workspace_checkpoints` ADD INDEX `idx_workspace_lease_until` (`lease_until`), ALGORITHM=INPLACE, LOCK=NONE');
PREPARE lf_sweep_index FROM @lf_sweep_ddl;
EXECUTE lf_sweep_index;
DEALLOCATE PREPARE lf_sweep_index;

SET @lf_sweep_ddl = IF(EXISTS (
    SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'runs'
      AND COLUMN_NAME = 'admission_state' AND SEQ_IN_INDEX = 1
      AND INDEX_TYPE = 'BTREE' AND SUB_PART IS NULL AND IS_VISIBLE = 'YES'
), 'DO 0', 'ALTER TABLE `runs` ADD INDEX `idx_runs_admission_state` (`admission_state`), ALGORITHM=INPLACE, LOCK=NONE');
PREPARE lf_sweep_index FROM @lf_sweep_ddl;
EXECUTE lf_sweep_index;
DEALLOCATE PREPARE lf_sweep_index;
