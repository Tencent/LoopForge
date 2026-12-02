-- PostgreSQL counterpart of ../048_enterprise_im_channels.sql (upstream 036,
-- docs/proposals/enterprise-im.md §5.4). Apply manually in the Bot
-- maintenance window, after stopping every old replica and starting the new
-- version once with AGENTFLOW_BOT_WORKERS_ENABLED=false (its startup
-- incremental DDL adds the columns, indexes and bot_native_sessions). Run the
-- sections in order with psql -v ON_ERROR_STOP=1; stop at the first error.
-- Re-runnable: rows already written by the new version (config_version > 0)
-- are left untouched.

-- Section 1. Schema check: every row must report present = 1. If any is 0,
-- start the new version (workers disabled) instead of hand-writing DDL.
SELECT t.table_name, t.column_name,
       (SELECT COUNT(*) FROM information_schema.columns c
         WHERE c.table_schema = current_schema() AND c.table_name = t.table_name AND c.column_name = t.column_name) AS present
FROM (VALUES
  ('notification_bots', 'channel'), ('notification_bots', 'external_app_id'), ('notification_bots', 'tenant_key'),
  ('notification_bots', 'receive_slot'), ('notification_bots', 'enabled'), ('notification_bots', 'interaction_enabled'),
  ('notification_bots', 'config_version'), ('notification_bots', 'credential_version'),
  ('bot_connections', 'lease_until_us'), ('bot_connections', 'epoch'),
  ('bot_interactions', 'project_id'), ('bot_interactions', 'send_key'),
  ('bot_user_bindings', 'config_id'), ('bot_binding_challenges', 'config_id'),
  ('bot_native_sessions', 'native_session_id')
) AS t(table_name, column_name);

-- Section 2. Read-only conflict check: enabled interactive configurations
-- sharing one receive slot. Resolve every row before section 3, otherwise
-- uq_notification_bots_receive_slot rejects the backfill.
SELECT COALESCE(NULLIF(payload->>'channel', ''), 'wecom') AS channel,
       payload->>'botId' AS external_app_id,
       COUNT(*) AS enabled_receivers, string_agg(id, ',' ORDER BY id) AS config_ids
FROM notification_bots
WHERE payload->>'enabled' = 'true' AND payload->>'interactionEnabled' = 'true'
GROUP BY 1, 2
HAVING COUNT(*) > 1;

-- Section 3. Backfill physical columns from the JSON payload. Legacy rows
-- without a channel are WeCom.
BEGIN;
UPDATE notification_bots
SET channel = COALESCE(NULLIF(payload->>'channel', ''), 'wecom'),
    external_app_id = COALESCE(payload->>'botId', ''),
    enabled = (payload->>'enabled' = 'true') IS TRUE,
    interaction_enabled = (payload->>'interactionEnabled' = 'true') IS TRUE
WHERE config_version = 0;
UPDATE notification_bots b
SET receive_slot = CASE WHEN b.enabled AND b.interaction_enabled
                        THEN b.channel || ':' || encode(sha256(convert_to(b.external_app_id, 'UTF8')), 'hex') END,
    credential_version = CASE WHEN EXISTS (SELECT 1 FROM user_bot_credentials c WHERE c.bot_id = b.id) THEN 1 ELSE 0 END,
    config_version = 1
WHERE b.config_version = 0;
COMMIT;

-- Section 4. Interaction record project snapshot. Re-runnable.
UPDATE bot_interactions i
SET project_id = b.project_id
FROM notification_bots b
WHERE b.id = i.bot_id AND (i.project_id IS NULL OR i.project_id = '');

-- Section 5. Verification.
SELECT channel, COUNT(*) AS configs, COUNT(receive_slot) AS receivers,
       SUM(CASE WHEN config_version = 0 THEN 1 ELSE 0 END) AS not_backfilled
FROM notification_bots GROUP BY channel;
SELECT COUNT(*) AS interactions_without_project FROM bot_interactions WHERE project_id IS NULL OR project_id = '';
