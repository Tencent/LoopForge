-- PostgreSQL counterpart of ../050_native_sandbox_inline_assets.sql (upstream
-- 041): sandboxes carry their own Dockerfile, native replaces local, and the
-- dockerfiles / environments tables are retired. Same steps, same results:
--
-- 1. Each docker sandbox copies the Dockerfile it referenced.
-- 2. A Dockerfile no docker sandbox used becomes a docker sandbox, keeping its
--    name, project and sharing. It keeps the Dockerfile ID when available, then
--    tries a "-docker" suffix and finally an unused numbered ID.
-- 3. Each local sandbox becomes a native sandbox without its execution machine,
--    checkout directory and repository paths.
--    Fork: one other than the stock default then becomes a docker sandbox
--    with the generic-docker Dockerfile (see below step 4).
-- 4. Native sandboxes keep ordinary variables from referenced environments,
--    overlaid by inline variables; install scripts and PATH overrides go.
-- 5. LOOPs using the old default move to generic-docker; a project profile
--    occupying generic-docker moves to a fresh ID with its references; a local
--    workspace preference becomes native.
-- 6. The legacy tables are retired.
--
-- Fork addition (both dialects): before anything changes, the original
-- sandboxes and dockerfiles rows are copied to sandboxes_pre050 and
-- dockerfiles_pre050, and the environments rows
-- end in environments_pre050 instead of being dropped, so no definition is
-- lost in the database (install scripts, PATH, local runner paths). The
-- platform never reads these tables; drop them once the upgrade is verified.
--
-- Missing legacy tables are treated as empty, so the script can be repeated.
-- ./start.sh pull runs it (after a pg_dump backup) while the old platform is
-- stopped; elsewhere run it with the old platform stopped, before starting
-- the upgraded one:
--   psql "$DSN" -v ON_ERROR_STOP=1 -f migrations/postgres/050_native_sandbox_inline_assets.sql

SET client_encoding = 'UTF8';

CREATE TABLE IF NOT EXISTS dockerfiles (
  id varchar(64) PRIMARY KEY,
  name varchar(255),
  payload jsonb,
  updated_at timestamptz
);
CREATE TABLE IF NOT EXISTS environments (
  id varchar(64) PRIMARY KEY,
  name varchar(255),
  payload jsonb,
  updated_at timestamptz
);
ALTER TABLE IF EXISTS assistant_preferences ADD COLUMN IF NOT EXISTS workspace_driver varchar(16) NOT NULL DEFAULT '';

BEGIN;

-- Fork: keep the pre-migration sandbox definitions (first run wins).
CREATE TABLE IF NOT EXISTS sandboxes_pre050 (LIKE sandboxes INCLUDING ALL);
INSERT INTO sandboxes_pre050 SELECT * FROM sandboxes ON CONFLICT DO NOTHING;
-- Fork: and the Dockerfile rows, including one a sandbox references while it
-- already carries an inline Dockerfile (deleted below without being copied).
CREATE TABLE IF NOT EXISTS dockerfiles_pre050 (LIKE dockerfiles INCLUDING ALL);
INSERT INTO dockerfiles_pre050 (id, name, payload) SELECT id, name, payload FROM dockerfiles ON CONFLICT DO NOTHING;

CREATE TEMPORARY TABLE sandbox_upgrade_state ON COMMIT DROP AS
SELECT
  NOT EXISTS (
    SELECT 1 FROM sandboxes
    WHERE id = 'local'
      AND (
        COALESCE(payload->>'driver', '') <> 'local'
        OR COALESCE(payload->>'projectId', '') <> ''
        OR COALESCE(payload->>'environmentId', '') <> ''
        OR COALESCE(payload->>'runnerId', '') <> ''
        OR COALESCE(payload->>'baseDir', '') <> ''
        OR (jsonb_typeof(payload->'environment') = 'object' AND payload->'environment' <> '{}'::jsonb)
        OR (jsonb_typeof(payload->'environment') = 'array' AND jsonb_array_length(payload->'environment') > 0)
        OR (jsonb_typeof(payload->'repositoryPaths') = 'array' AND jsonb_array_length(payload->'repositoryPaths') > 0)
        OR (jsonb_typeof(payload->'repositoryPaths') = 'object' AND payload->'repositoryPaths' <> '{}'::jsonb)
      )) AS replace_stock_local_default,
  (SELECT payload->>'projectId' FROM sandboxes
    WHERE id = 'generic-docker' AND COALESCE(payload->>'projectId', '') <> '' LIMIT 1) AS legacy_project,
  NULL::text AS legacy_id;

-- Before this upgrade a project could use the generic-docker ID. Reserve it
-- for the platform and keep the project profile under a fresh ID.
UPDATE sandbox_upgrade_state
SET legacy_id = 'sandbox-' || md5(random()::text || clock_timestamp()::text)
WHERE legacy_project IS NOT NULL;

UPDATE sandboxes
SET id = st.legacy_id, payload = jsonb_set(sandboxes.payload, '{id}', to_jsonb(st.legacy_id))
FROM sandbox_upgrade_state st
WHERE st.legacy_id IS NOT NULL AND sandboxes.id = 'generic-docker';

-- The openssh-client fix of 031, for installs that copy an unmodified
-- generic-backend Dockerfile.
UPDATE dockerfiles
SET payload = jsonb_set(payload, '{content}', to_jsonb(E'FROM node:22-bookworm\nRUN apt-get update && apt-get install -y --no-install-recommends git openssh-client python3 ripgrep ca-certificates curl && rm -rf /var/lib/apt/lists/*\nRUN npm install -g @openai/codex @anthropic-ai/claude-code @tencent-ai/codebuddy-code\nWORKDIR /workspace\n'::text))
WHERE id = 'generic-backend'
  AND payload->>'content' = E'FROM node:22-bookworm\nRUN apt-get update && apt-get install -y --no-install-recommends git python3 ripgrep ca-certificates curl && rm -rf /var/lib/apt/lists/*\nRUN npm install -g @openai/codex @anthropic-ai/claude-code @tencent-ai/codebuddy-code\nWORKDIR /workspace\n';

-- The inline recipe of a Dockerfile row: content, plus files when present.
CREATE OR REPLACE FUNCTION pg_temp.inline_dockerfile(d jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
  SELECT jsonb_build_object('content', COALESCE(d->>'content', ''))
    || CASE WHEN d->'files' IS NULL OR jsonb_typeof(d->'files') = 'null' THEN '{}'::jsonb
            ELSE jsonb_build_object('files', d->'files') END
$$;

-- 1. Copy referenced Dockerfiles into their sandboxes.
UPDATE sandboxes s
SET payload = jsonb_set(s.payload, '{dockerfile}', pg_temp.inline_dockerfile(d.payload))
FROM dockerfiles d
WHERE d.id = s.payload->>'dockerfileId'
  AND s.payload->>'driver' = 'docker'
  AND s.payload->'dockerfile' IS NULL;

-- 2. Wrap unused Dockerfiles as sandboxes of their own.
WITH unused_dockerfiles AS (
  SELECT legacy.id, legacy.name, legacy.payload,
    CASE
      WHEN legacy.id NOT IN ('generic-docker', 'local')
        AND NOT EXISTS (SELECT 1 FROM sandboxes s WHERE s.id = legacy.id)
        THEN legacy.id
      WHEN char_length(legacy.id) <= 57
        AND legacy.id || '-docker' <> 'generic-docker'
        AND NOT EXISTS (SELECT 1 FROM sandboxes s WHERE s.id = legacy.id || '-docker')
        AND NOT EXISTS (SELECT 1 FROM dockerfiles d WHERE d.id = legacy.id || '-docker')
        THEN legacy.id || '-docker'
    END AS preferred_id
  FROM dockerfiles legacy
  WHERE NOT EXISTS (
    SELECT 1 FROM sandboxes s
    WHERE s.payload->>'driver' = 'docker' AND s.payload->>'dockerfileId' = legacy.id)
), pending_ids AS (
  SELECT id, row_number() OVER (ORDER BY id) AS slot
  FROM unused_dockerfiles WHERE preferred_id IS NULL
), numbered_ids AS (
  -- Each existing row can occupy at most one candidate; one more candidate
  -- per pending Dockerfile gives every pending row a free ID.
  SELECT 'dockerfile-' || row_number() OVER () AS sid
  FROM (
    SELECT 1 FROM sandboxes
    UNION ALL SELECT 1 FROM dockerfiles
    UNION ALL SELECT 1 FROM pending_ids
  ) occupied_and_pending
  WHERE EXISTS (SELECT 1 FROM pending_ids)
), available_ids AS (
  SELECT sid, row_number() OVER (ORDER BY char_length(sid), sid) AS slot
  FROM numbered_ids n
  WHERE NOT EXISTS (SELECT 1 FROM sandboxes s WHERE s.id = n.sid)
    AND NOT EXISTS (SELECT 1 FROM dockerfiles d WHERE d.id = n.sid)
)
INSERT INTO sandboxes (id, name, payload)
SELECT w.sid, w.name,
  jsonb_build_object('id', w.sid, 'name', w.name, 'driver', 'docker', 'readOnlyRootFS', false,
    'dockerfile', pg_temp.inline_dockerfile(w.payload))
  || CASE WHEN w.payload->'projectId' IS NULL OR jsonb_typeof(w.payload->'projectId') = 'null' THEN '{}'::jsonb
          ELSE jsonb_build_object('projectId', w.payload->'projectId') END
  || CASE WHEN w.payload->'shared' = 'true'::jsonb THEN '{"shared": true}'::jsonb ELSE '{}'::jsonb END
FROM (
  SELECT COALESCE(d.preferred_id, a.sid) AS sid, d.name, d.payload
  FROM unused_dockerfiles d
  LEFT JOIN pending_ids p ON p.id = d.id
  LEFT JOIN available_ids a ON a.slot = p.slot
) w;

-- 3. Local sandboxes become native sandboxes.
UPDATE sandboxes
SET payload = (payload - 'runnerId' - 'baseDir' - 'repositoryPaths') || '{"driver": "native", "readOnlyRootFS": false}'::jsonb
WHERE payload->>'driver' = 'local';

-- 4. Copy the old environment's ordinary variables into each native sandbox.
-- Inline overrides win. PATH and references to the removed install directory
-- have no meaning in the native runtime.
UPDATE sandboxes s
SET payload = jsonb_set(s.payload, '{environment}', jsonb_strip_nulls(
  COALESCE((
    SELECT jsonb_object_agg(v.key, v.value)
    FROM jsonb_each(CASE WHEN jsonb_typeof(e.payload->'variables') = 'object' THEN e.payload->'variables' ELSE '{}'::jsonb END) v
    WHERE v.key <> 'PATH'
      AND COALESCE(v.value #>> '{}', '') !~ '[$](PREFIX|AGENTFLOW_ENVIRONMENT_ROOT|[{](PREFIX|AGENTFLOW_ENVIRONMENT_ROOT)[}])'
  ), '{}'::jsonb)
  || CASE WHEN jsonb_typeof(s.payload->'environment') = 'object' THEN s.payload->'environment' ELSE '{}'::jsonb END))
FROM environments e
WHERE e.id = s.payload->>'environmentId'
  AND s.payload->>'driver' IN ('native', 'seatbelt', 'bwrap');

-- Drop install scripts and PATH overrides of native sandboxes.
UPDATE sandboxes SET payload = payload #- '{environment,PATH}'
WHERE payload->>'driver' IN ('native', 'seatbelt', 'bwrap')
  AND jsonb_typeof(payload->'environment') = 'object' AND payload->'environment' ? 'PATH';
UPDATE sandboxes SET payload = payload - 'install' WHERE payload ? 'install';
UPDATE sandboxes SET payload = payload - 'dockerfileId' WHERE payload ? 'dockerfileId';
UPDATE sandboxes SET payload = payload - 'environmentId' WHERE payload ? 'environmentId';

-- Fork: 0.9.0 Compose ran every local sandbox in Docker
-- (AGENTFLOW_LOCAL_SANDBOX=docker), and the Compose platform image has no
-- bubblewrap for native. A local sandbox other than the stock "local"
-- default (whose LOOPs move to generic-docker in step 5) therefore becomes a
-- docker sandbox with the generic-docker Dockerfile, keeping its id, project,
-- sharing and environment variables. Without that Dockerfile it stays native.
-- The original rows decide (sandboxes_pre050), so a rerun changes nothing.
UPDATE sandboxes s
SET payload = s.payload || jsonb_build_object('driver', 'docker', 'dockerfile', g.payload->'dockerfile')
FROM sandboxes_pre050 p, sandboxes g
WHERE p.id = s.id
  AND g.id = 'generic-docker' AND g.payload->>'driver' = 'docker' AND jsonb_typeof(g.payload->'dockerfile') = 'object'
  AND p.payload->>'driver' = 'local'
  AND s.payload->>'driver' = 'native'
  AND NOT (p.id = 'local'
    AND COALESCE(p.payload->>'projectId', '') = ''
    AND COALESCE(p.payload->>'environmentId', '') = ''
    AND COALESCE(p.payload->>'runnerId', '') = ''
    AND COALESCE(p.payload->>'baseDir', '') = ''
    AND NOT (jsonb_typeof(p.payload->'environment') = 'object' AND p.payload->'environment' <> '{}'::jsonb)
    AND NOT (jsonb_typeof(p.payload->'environment') = 'array' AND jsonb_array_length(p.payload->'environment') > 0)
    AND NOT (jsonb_typeof(p.payload->'repositoryPaths') = 'array' AND jsonb_array_length(p.payload->'repositoryPaths') > 0)
    AND NOT (jsonb_typeof(p.payload->'repositoryPaths') = 'object' AND p.payload->'repositoryPaths' <> '{}'::jsonb));

-- 5. Move the old default in LOOPs, generic templates and restorable revisions.
CREATE TEMPORARY TABLE workflow_sandbox_upgrade (
  source text NOT NULL,
  row_id text NOT NULL,
  definition jsonb NOT NULL,
  old_sandbox_id text,
  PRIMARY KEY (source, row_id)
) ON COMMIT DROP;

CREATE OR REPLACE FUNCTION pg_temp.workflow_nodes(def jsonb) RETURNS SETOF jsonb LANGUAGE sql IMMUTABLE AS $$
  SELECT n FROM jsonb_array_elements(CASE WHEN jsonb_typeof(def->'nodes') = 'array' THEN def->'nodes' ELSE '[]'::jsonb END) n
$$;

INSERT INTO workflow_sandbox_upgrade (source, row_id, definition)
SELECT 'workflow', w.id, w.payload FROM workflows w, sandbox_upgrade_state st
WHERE (st.replace_stock_local_default OR st.legacy_id IS NOT NULL) AND jsonb_typeof(w.payload) = 'object';

INSERT INTO workflow_sandbox_upgrade (source, row_id, definition)
SELECT 'template', t.id, t.payload->'Workflow' FROM generic_templates t, sandbox_upgrade_state st
WHERE (st.replace_stock_local_default OR st.legacy_id IS NOT NULL) AND jsonb_typeof(t.payload->'Workflow') = 'object';

INSERT INTO workflow_sandbox_upgrade (source, row_id, definition)
SELECT 'revision', r.id, r.payload->'payload' FROM definition_revisions r, sandbox_upgrade_state st
WHERE (st.replace_stock_local_default OR st.legacy_id IS NOT NULL)
  AND r.kind = 'workflow' AND jsonb_typeof(r.payload->'payload') = 'object';

UPDATE workflow_sandbox_upgrade m
SET old_sandbox_id = CASE
  WHEN st.legacy_id IS NOT NULL AND (
    m.definition->>'sandboxProfileId' = 'generic-docker'
    OR (COALESCE(m.definition->>'sandboxProfileId', '') = ''
      AND EXISTS (SELECT 1 FROM pg_temp.workflow_nodes(m.definition) n WHERE n->>'sandboxProfileId' = 'generic-docker')))
    THEN 'generic-docker'
  WHEN st.replace_stock_local_default
    AND COALESCE(m.definition->>'sandboxProfileId', '') IN ('', 'local')
    AND NOT EXISTS (SELECT 1 FROM pg_temp.workflow_nodes(m.definition) n
      WHERE COALESCE(n->>'sandboxProfileId', '') NOT IN ('', 'local'))
    THEN 'local'
END
FROM sandbox_upgrade_state st;

DELETE FROM workflow_sandbox_upgrade WHERE old_sandbox_id IS NULL;

UPDATE workflow_sandbox_upgrade m
SET definition = jsonb_set(
  CASE
    WHEN NOT EXISTS (SELECT 1 FROM pg_temp.workflow_nodes(m.definition) n WHERE n->>'sandboxProfileId' = m.old_sandbox_id)
      THEN m.definition
    ELSE jsonb_set(m.definition, '{nodes}', (
      SELECT jsonb_agg(
        CASE WHEN n.node->>'sandboxProfileId' = m.old_sandbox_id
          THEN jsonb_set(n.node, '{sandboxProfileId}', to_jsonb(CASE WHEN m.old_sandbox_id = 'local' THEN 'generic-docker' ELSE st.legacy_id END))
          ELSE n.node END
        ORDER BY n.position)
      FROM jsonb_array_elements(m.definition->'nodes') WITH ORDINALITY AS n(node, position)))
  END,
  '{sandboxProfileId}', to_jsonb(CASE WHEN m.old_sandbox_id = 'local' THEN 'generic-docker' ELSE st.legacy_id END))
FROM sandbox_upgrade_state st;

UPDATE workflows w SET payload = m.definition
FROM workflow_sandbox_upgrade m WHERE m.source = 'workflow' AND m.row_id = w.id;
UPDATE generic_templates t SET payload = jsonb_set(t.payload, '{Workflow}', m.definition)
FROM workflow_sandbox_upgrade m WHERE m.source = 'template' AND m.row_id = t.id;
UPDATE definition_revisions r SET payload = jsonb_set(r.payload, '{payload}', m.definition)
FROM workflow_sandbox_upgrade m WHERE m.source = 'revision' AND m.row_id = r.id;

-- Keep the fixed selection, catalog ID and frozen workspace identity aligned.
-- Only the moved project's profile changes ID.
UPDATE runs
SET snapshot = CASE
  WHEN jsonb_typeof(runs.snapshot #> '{sandboxSnapshot,profile}') = 'object'
    THEN jsonb_set(jsonb_set(runs.snapshot, '{sandboxProfileId}', to_jsonb(st.legacy_id)), '{sandboxSnapshot,profile,id}', to_jsonb(st.legacy_id))
  ELSE jsonb_set(runs.snapshot, '{sandboxProfileId}', to_jsonb(st.legacy_id))
END
FROM sandbox_upgrade_state st
WHERE st.legacy_id IS NOT NULL
  AND runs.snapshot->>'sandboxProfileId' = 'generic-docker'
  AND (COALESCE(jsonb_typeof(runs.snapshot->'sandboxSnapshot'), 'null') = 'null'
    OR (runs.snapshot #>> '{sandboxSnapshot,profile,id}' = 'generic-docker'
      AND runs.snapshot #>> '{sandboxSnapshot,profile,projectId}' = st.legacy_project));

UPDATE assistant_sessions a
SET payload = jsonb_set(a.payload, '{sandboxProfileId}', to_jsonb(st.legacy_id))
FROM sandbox_upgrade_state st
WHERE st.legacy_id IS NOT NULL
  AND a.payload->>'sandboxProfileId' = 'generic-docker'
  AND NOT EXISTS (SELECT 1 FROM runs r
    WHERE r.id = a.payload->>'workspaceRunId' AND r.snapshot->>'sandboxProfileId' = 'generic-docker');

UPDATE assistant_preferences SET workspace_driver = 'native' WHERE workspace_driver = 'local';

-- Mark the Dockerfiles as copied in the same transaction as the new payloads.
DELETE FROM dockerfiles;

-- 6. Retire the legacy tables. Fork: environment definitions move to
-- environments_pre050 instead of being dropped.
CREATE TABLE IF NOT EXISTS environments_pre050 (LIKE environments INCLUDING ALL);
INSERT INTO environments_pre050 SELECT * FROM environments ON CONFLICT DO NOTHING;
DROP TABLE dockerfiles, environments;

COMMIT;
