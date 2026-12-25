-- Optional additive DDL; AutoMigrate also adds this nullable column.
SET @takeover_ddl = IF(
 EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='runs')
 AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='runs' AND column_name='workspace_takeover'),
 'ALTER TABLE runs ADD COLUMN workspace_takeover JSON NULL',
 'SELECT 1');
PREPARE takeover_stmt FROM @takeover_ddl;
EXECUTE takeover_stmt;
DEALLOCATE PREPARE takeover_stmt;
