-- Optional additive DDL. Startup adds the column if it is missing.
-- Empty or NULL means the report uses its model's default reasoning effort.
SET @notification_delivery_report_effort_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries' AND column_name='report_effort') = 0,
 'ALTER TABLE notification_deliveries ADD COLUMN report_effort VARCHAR(32) NULL',
 'SELECT 1');
PREPARE notification_delivery_report_effort_stmt FROM @notification_delivery_report_effort_ddl;
EXECUTE notification_delivery_report_effort_stmt;
DEALLOCATE PREPARE notification_delivery_report_effort_stmt;
