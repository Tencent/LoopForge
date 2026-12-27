-- New archive generations can place each part in the immutable object store.
SET @ddl=IF(EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='run_workspace_checkpoint_chunks')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='run_workspace_checkpoint_chunks' AND column_name='digest'),
 'ALTER TABLE run_workspace_checkpoint_chunks ADD COLUMN digest VARCHAR(64) NULL','SELECT 1');
PREPARE checkpoint_stmt FROM @ddl;
EXECUTE checkpoint_stmt;
DEALLOCATE PREPARE checkpoint_stmt;
SET @ddl=IF(EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='run_workspace_checkpoint_chunks')
 AND NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='run_workspace_checkpoint_chunks' AND column_name='object_token'),
 'ALTER TABLE run_workspace_checkpoint_chunks ADD COLUMN object_token VARCHAR(64) NULL','SELECT 1');
PREPARE checkpoint_stmt FROM @ddl;
EXECUTE checkpoint_stmt;
DEALLOCATE PREPARE checkpoint_stmt;

-- Optional pre-provisioning before startup on installations with restricted
-- DDL permissions. The platform also adds missing tables/columns at startup.
-- This does not move or delete any checkpoint data.
CREATE TABLE IF NOT EXISTS checkpoint_object_gc (
  token VARCHAR(64) NOT NULL PRIMARY KEY,
  run_id VARCHAR(64) NOT NULL,
  identity VARCHAR(96) NOT NULL,
  due DATETIME(3) NOT NULL,
  retired BOOLEAN NOT NULL,
  INDEX idx_checkpoint_gc_due (due)
);
