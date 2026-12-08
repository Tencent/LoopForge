-- Optional additive DDL. Startup adds the column if it is missing.
-- NULL means the delivery reminds nobody; otherwise it holds the members its notification chose.
SET @notification_delivery_mentions_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.tables
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries') > 0
 AND (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='notification_deliveries' AND column_name='mentions') = 0,
 'ALTER TABLE notification_deliveries ADD COLUMN mentions TEXT NULL',
 'SELECT 1');
PREPARE notification_delivery_mentions_stmt FROM @notification_delivery_mentions_ddl;
EXECUTE notification_delivery_mentions_stmt;
DEALLOCATE PREPARE notification_delivery_mentions_stmt;
