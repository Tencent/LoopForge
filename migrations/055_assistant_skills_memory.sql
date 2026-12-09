-- Optional manual additive DDL; startup AutoMigrate also adds these columns.
-- Main Bot settings gain bound skills and cross-conversation memory:
--   - skills_json: JSON array of skill IDs bound to Main Bot
--   - memory_enabled: whether memory joins every turn and Main Bot may update it
--   - memory: what Main Bot remembers for the user
SET @assistant_skills_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='assistant_preferences' AND column_name='skills_json')=0,
 'ALTER TABLE assistant_preferences ADD COLUMN skills_json TEXT NULL',
 'SELECT 1');
PREPARE assistant_skills_stmt FROM @assistant_skills_ddl;
EXECUTE assistant_skills_stmt;
DEALLOCATE PREPARE assistant_skills_stmt;

SET @assistant_memory_enabled_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='assistant_preferences' AND column_name='memory_enabled')=0,
 'ALTER TABLE assistant_preferences ADD COLUMN memory_enabled TINYINT(1) NOT NULL DEFAULT 0',
 'SELECT 1');
PREPARE assistant_memory_enabled_stmt FROM @assistant_memory_enabled_ddl;
EXECUTE assistant_memory_enabled_stmt;
DEALLOCATE PREPARE assistant_memory_enabled_stmt;

SET @assistant_memory_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='assistant_preferences' AND column_name='memory')=0,
 'ALTER TABLE assistant_preferences ADD COLUMN memory TEXT NULL',
 'SELECT 1');
PREPARE assistant_memory_stmt FROM @assistant_memory_ddl;
EXECUTE assistant_memory_stmt;
DEALLOCATE PREPARE assistant_memory_stmt;
