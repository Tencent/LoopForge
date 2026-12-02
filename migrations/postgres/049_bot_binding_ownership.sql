-- PostgreSQL counterpart of ../049_bot_binding_ownership.sql (upstream 037).
-- Run after 048. WeCom bindings are scoped by the external Bot ID; this
-- script records the owning configuration where it is unambiguous and lists
-- the rest for manual review. Re-runnable.

-- Section 1. Report: binding scopes shared by several WeCom configurations.
SELECT b.external_app_id AS bot_scope, COUNT(*) AS configs, string_agg(b.id, ',' ORDER BY b.id) AS config_ids,
       (SELECT COUNT(*) FROM bot_user_bindings u WHERE u.bot_id = b.external_app_id AND u.user_id > 0) AS bound_users
FROM notification_bots b
WHERE b.channel = 'wecom'
GROUP BY b.external_app_id
HAVING COUNT(*) > 1;

-- Section 2. Report: orphan bindings whose scope matches no configuration.
SELECT u.id, u.bot_id AS bot_scope, u.user_id
FROM bot_user_bindings u
LEFT JOIN notification_bots b ON b.channel = 'wecom' AND b.external_app_id = u.bot_id
WHERE b.id IS NULL AND u.user_id > 0 AND (u.config_id IS NULL OR u.config_id = '');

-- Section 3. Backfill unambiguous WeCom ownership.
BEGIN;
UPDATE bot_user_bindings u
SET config_id = owner.config_id, channel = 'wecom'
FROM (SELECT external_app_id, MIN(id) AS config_id FROM notification_bots
      WHERE channel = 'wecom' GROUP BY external_app_id HAVING COUNT(*) = 1) owner
WHERE owner.external_app_id = u.bot_id AND (u.config_id IS NULL OR u.config_id = '');
UPDATE bot_binding_challenges c
SET config_id = u.config_id, channel = u.channel
FROM bot_user_bindings u
WHERE u.id = c.binding_id AND (c.config_id IS NULL OR c.config_id = '') AND u.config_id <> '';
COMMIT;

-- Section 4. Native CLI sessions of Bot turns before this release have no
-- mapping; list them for manual review. Nothing is deleted here.
SELECT 'legacy_unmapped' AS state, i.id AS interaction_id, i.bot_id AS config_id, i.session_id AS bot_session_id, i.created_at
FROM bot_interactions i
LEFT JOIN bot_native_sessions m ON m.interaction_id = i.id
WHERE m.id IS NULL AND i.action = '' AND i.status IN ('replied', 'reply_failed')
ORDER BY i.created_at;

-- Section 5. Verification.
SELECT COUNT(*) AS bindings, SUM(CASE WHEN config_id IS NULL OR config_id = '' THEN 1 ELSE 0 END) AS without_config
FROM bot_user_bindings WHERE user_id > 0;
