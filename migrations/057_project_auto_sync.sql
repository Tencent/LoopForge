-- 057: external sync auto-enablement moves from platform sync_config to each project.
--
-- Before this change one global sync_config.autoSyncEnabled controlled every
-- project's periodic pull. Now Project.autoSyncEnabled controls it per project
-- and the interval/MCP addresses stay platform-wide.
-- Optional manual data migration (same as other additive migrations): when the
-- old platform switch was on, enable auto-sync on every existing project so
-- periodic pulling keeps working after upgrading. Then drop the obsolete field
-- from the sync_config payload. New installs have no autoSyncEnabled and this
-- script is a no-op.

UPDATE projects p
JOIN sync_config sc ON sc.id = 'default'
SET p.payload = JSON_SET(p.payload, '$.autoSyncEnabled', TRUE)
WHERE JSON_EXTRACT(sc.payload, '$.autoSyncEnabled') = TRUE
  AND JSON_CONTAINS_PATH(p.payload, 'one', '$.autoSyncEnabled') = 0;

UPDATE sync_config
SET payload = JSON_REMOVE(payload, '$.autoSyncEnabled')
WHERE id = 'default'
  AND JSON_CONTAINS_PATH(payload, 'one', '$.autoSyncEnabled');
