-- Startup also widens these columns when it finds them as TEXT.
-- The requirement composer and the run modal set no maxlength on their
-- textareas, and runs.input freezes the requirement (title + description), so
-- a pasted Chinese specification easily exceeds the 65,535 bytes a TEXT column
-- holds; dispatching it failed with "Data too long for column 'input'".
-- MODIFY keeps existing rows and only changes the type.
SET @runs_input_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runs' AND column_name='input' AND data_type='text') > 0,
 'ALTER TABLE runs MODIFY COLUMN input MEDIUMTEXT NULL',
 'SELECT 1');
PREPARE runs_input_stmt FROM @runs_input_ddl;
EXECUTE runs_input_stmt;
DEALLOCATE PREPARE runs_input_stmt;
SET @runs_human_context_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='runs' AND column_name='human_context' AND data_type='text') > 0,
 'ALTER TABLE runs MODIFY COLUMN human_context MEDIUMTEXT NULL',
 'SELECT 1');
PREPARE runs_human_context_stmt FROM @runs_human_context_ddl;
EXECUTE runs_human_context_stmt;
DEALLOCATE PREPARE runs_human_context_stmt;
