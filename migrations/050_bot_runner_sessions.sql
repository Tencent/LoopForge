-- Bot native sessions: additive location metadata for isolated Runner homes.
-- Safe to re-run. No login credentials or absolute machine paths are stored.
SET @bot_runner_id_ddl = IF((SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='bot_native_sessions' AND column_name='runner_id')=0,
 CONCAT('ALTER TABLE bot_native_sessions ADD COLUMN runner_id VARCHAR(191) NOT NULL DEFAULT ', QUOTE('')), 'SELECT 1');
PREPARE bot_runner_id_stmt FROM @bot_runner_id_ddl;
EXECUTE bot_runner_id_stmt;
DEALLOCATE PREPARE bot_runner_id_stmt;
SET @bot_runner_key_ddl = IF((SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='bot_native_sessions' AND column_name='runner_session_key')=0,
 CONCAT('ALTER TABLE bot_native_sessions ADD COLUMN runner_session_key VARCHAR(64) NOT NULL DEFAULT ', QUOTE('')), 'SELECT 1');
PREPARE bot_runner_key_stmt FROM @bot_runner_key_ddl;
EXECUTE bot_runner_key_stmt;
DEALLOCATE PREPARE bot_runner_key_stmt;

SET @bot_runner_lease_ddl = IF((SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='bot_native_sessions' AND column_name='lease_until_us')=0,
 'ALTER TABLE bot_native_sessions ADD COLUMN lease_until_us BIGINT NOT NULL DEFAULT 0', 'SELECT 1');
PREPARE bot_runner_lease_stmt FROM @bot_runner_lease_ddl;
EXECUTE bot_runner_lease_stmt;
DEALLOCATE PREPARE bot_runner_lease_stmt;

SET @bot_runner_home_index = IF((SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='bot_native_sessions' AND index_name='idx_bot_native_runner_home')=0,
 'CREATE INDEX idx_bot_native_runner_home ON bot_native_sessions (runner_id, runner_session_key)', 'SELECT 1');
PREPARE bot_runner_home_stmt FROM @bot_runner_home_index;
EXECUTE bot_runner_home_stmt;
DEALLOCATE PREPARE bot_runner_home_stmt;
