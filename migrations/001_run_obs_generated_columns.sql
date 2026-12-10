-- Run detail filters and analytics read these MySQL generated columns.
-- Add only missing columns and indexes, including on partially upgraded
-- volumes. Adding a STORED column can rebuild the table on a large database.
SET @adapter_ddl = CONCAT_WS(', ',
  (SELECT IF(COUNT(*) = 0,
    'ADD COLUMN adapter VARCHAR(255) GENERATED ALWAYS AS (COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload, ''$.source.adapter'')), ''''), ''unknown'')) STORED', NULL)
   FROM information_schema.columns
   WHERE table_schema = DATABASE() AND table_name = 'run_telemetry' AND column_name = 'adapter'),
  (SELECT IF(COUNT(*) = 0, 'ADD KEY idx_run_telemetry_run_adapter (run_id, adapter)', NULL)
   FROM information_schema.statistics
   WHERE table_schema = DATABASE() AND table_name = 'run_telemetry' AND index_name = 'idx_run_telemetry_run_adapter')
);
SET @ddl = IF(@adapter_ddl = '', 'DO 0', CONCAT('ALTER TABLE run_telemetry ', @adapter_ddl));
PREPARE obs_stmt FROM @ddl;
EXECUTE obs_stmt;
DEALLOCATE PREPARE obs_stmt;

SET @level_ddl = CONCAT_WS(', ',
  (SELECT IF(COUNT(*) = 0,
    'ADD COLUMN level VARCHAR(32) GENERATED ALWAYS AS (COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(payload, ''$.level'')), ''''), ''info'')) STORED', NULL)
   FROM information_schema.columns
   WHERE table_schema = DATABASE() AND table_name = 'run_logs' AND column_name = 'level'),
  (SELECT IF(COUNT(*) = 0, 'ADD KEY idx_run_logs_run_level (run_id, level)', NULL)
   FROM information_schema.statistics
   WHERE table_schema = DATABASE() AND table_name = 'run_logs' AND index_name = 'idx_run_logs_run_level')
);
SET @ddl = IF(@level_ddl = '', 'DO 0', CONCAT('ALTER TABLE run_logs ', @level_ddl));
PREPARE obs_stmt FROM @ddl;
EXECUTE obs_stmt;
DEALLOCATE PREPARE obs_stmt;
