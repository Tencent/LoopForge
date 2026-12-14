-- Optional additive DDL. Startup adds the column if it is missing.
-- NULL means the delivery was never retried by hand; otherwise it holds the
-- latest manual retry time, which restarts the 24h delivery validity window.
SET @notification_delivery_requeued_at_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries' AND column_name='requeued_at') = 0,
 'ALTER TABLE notification_deliveries ADD COLUMN requeued_at datetime(3) NULL',
 'SELECT 1');
PREPARE notification_delivery_requeued_at_stmt FROM @notification_delivery_requeued_at_ddl;
EXECUTE notification_delivery_requeued_at_stmt;
DEALLOCATE PREPARE notification_delivery_requeued_at_stmt;
