-- PostgreSQL counterpart of ../055_skill_bodies_to_files.sql (upstream 042).
-- Run with skill writes paused. If run before deploying file-backed skill
-- creation, rerun after deployment to pick up any remaining legacy bodies.
-- Moves catalog bodies to skill_files and refreshes the file manifest.
--   psql "$DSN" -v ON_ERROR_STOP=1 -f migrations/postgres/055_skill_bodies_to_files.sql

-- Preflight: bodies over 10 MiB, or a stored SKILL.md path differing only in
-- case, stop the migration before anything is written.
SELECT legacy.id AS skill_id,
       CASE WHEN existing.skill_id IS NULL THEN 'body_exceeds_10_mib' ELSE 'skill_md_path_collision' END AS reason,
       legacy.body_bytes, existing.path AS existing_path
FROM (SELECT id, octet_length(convert_to(payload->>'content', 'UTF8')) AS body_bytes
      FROM skills WHERE jsonb_typeof(payload->'content') = 'string') legacy
LEFT JOIN skill_files existing ON existing.skill_id = legacy.id AND lower(existing.path) = 'skill.md'
WHERE legacy.body_bytes > 0
  AND ((existing.skill_id IS NOT NULL AND existing.path <> 'SKILL.md')
       OR (existing.skill_id IS NULL AND legacy.body_bytes > 10485760))
ORDER BY legacy.id;

BEGIN;
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
    FROM (SELECT id, octet_length(convert_to(payload->>'content', 'UTF8')) AS body_bytes
          FROM skills WHERE jsonb_typeof(payload->'content') = 'string') legacy
    LEFT JOIN skill_files existing ON existing.skill_id = legacy.id AND lower(existing.path) = 'skill.md'
    WHERE legacy.body_bytes > 0
      AND ((existing.skill_id IS NOT NULL AND existing.path <> 'SKILL.md')
           OR (existing.skill_id IS NULL AND legacy.body_bytes > 10485760))
  ) THEN
    RAISE EXCEPTION 'Migration 055 blocked by preflight';
  END IF;
END $$;

INSERT INTO skill_files (skill_id, path, content, size, sha256, unix_mode, updated_at)
SELECT id, 'SKILL.md', body, octet_length(body), encode(sha256(body), 'hex'), 420, updated_at
FROM (SELECT id, convert_to(payload->>'content', 'UTF8') AS body, updated_at
      FROM skills WHERE jsonb_typeof(payload->'content') = 'string') legacy
WHERE octet_length(body) BETWEEN 1 AND 10485760
ON CONFLICT (skill_id, path) DO NOTHING;

-- An uploaded SKILL.md already takes precedence at runtime. Keep its bytes
-- and rebuild the manifest from the stored files, including attachments.
UPDATE skills skill
SET payload = jsonb_set(skill.payload, '{fileRefs}', (
    SELECT COALESCE(jsonb_agg(jsonb_build_object(
      'path', f.path, 'size', f.size, 'sha256', f.sha256, 'mode', f.unix_mode,
      'updatedAt', to_char(f.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
    ) ORDER BY f.path), '[]'::jsonb)
    FROM skill_files f WHERE f.skill_id = skill.id)) - 'content'
WHERE jsonb_typeof(skill.payload->'content') = 'string'
  AND octet_length(convert_to(skill.payload->>'content', 'UTF8')) > 0
  AND EXISTS (SELECT 1 FROM skill_files body WHERE body.skill_id = skill.id AND body.path = 'SKILL.md');
COMMIT;

SELECT COUNT(*) AS remaining_inline_skill_bodies
FROM skills
WHERE jsonb_typeof(payload->'content') = 'string' AND octet_length(convert_to(payload->>'content', 'UTF8')) > 0;
