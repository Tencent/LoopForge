-- Runner events may contain an entire JSON observation. Legacy TEXT
-- truncates valid records above 65,535 bytes when using INSERT IGNORE.
-- Optional manual migration during maintenance. Back up first, stop writers
-- and allow space for a possible table rebuild. Safe to repeat. Does not
-- recover events already truncated. Leaves larger column types unchanged.
SET @loopforge_runner_event_ddl = (
  SELECT CONCAT(
    'ALTER TABLE `runner_task_events` MODIFY COLUMN `data` MEDIUMTEXT',
    ' CHARACTER SET ', CHARACTER_SET_NAME, ' COLLATE ', COLLATION_NAME,
    IF(IS_NULLABLE = 'YES', ' NULL', ' NOT NULL')
  )
  FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'runner_task_events'
    AND COLUMN_NAME = 'data'
    AND DATA_TYPE = 'text'
);
SET @loopforge_runner_event_ddl = COALESCE(@loopforge_runner_event_ddl, 'DO 0');
PREPARE loopforge_runner_event_stmt FROM @loopforge_runner_event_ddl;
EXECUTE loopforge_runner_event_stmt;
DEALLOCATE PREPARE loopforge_runner_event_stmt;
