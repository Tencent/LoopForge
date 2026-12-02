-- Idempotent PostgreSQL counterpart of migrations/063_knowledge_usage_events.sql
-- (upstream 049): cited_count on document counters and the per-caller usage
-- event table (kept for 30 days / 2000 rows per user by the platform).
--
-- Optional: startup AutoMigrate creates the same column and table. Run after 062.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/063_knowledge_usage_events.sql

ALTER TABLE knowledge_document_usage_counts ADD COLUMN IF NOT EXISTS cited_count BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS knowledge_usage_events (
  id             BIGSERIAL PRIMARY KEY,
  owner_user_id  BIGINT NOT NULL DEFAULT 0,
  read_id        VARCHAR(64) NOT NULL DEFAULT '',
  connector_id   VARCHAR(64) NOT NULL,
  document_key   VARCHAR(255) NOT NULL,
  source_id      VARCHAR(191) NOT NULL DEFAULT '',
  source_name    VARCHAR(255) NOT NULL DEFAULT '',
  document_id    VARCHAR(512) NOT NULL DEFAULT '',
  title          VARCHAR(255) NOT NULL DEFAULT '',
  file_name      VARCHAR(255) NOT NULL DEFAULT '',
  action         VARCHAR(32) NOT NULL DEFAULT 'search_hit',
  tool           VARCHAR(128) NOT NULL DEFAULT '',
  query          VARCHAR(255) NOT NULL DEFAULT '',
  cited          BOOLEAN NOT NULL DEFAULT false,
  caller_kind    VARCHAR(32) NOT NULL DEFAULT '',
  workflow_id    VARCHAR(64) NOT NULL DEFAULT '',
  workflow_name  VARCHAR(255) NOT NULL DEFAULT '',
  run_id         VARCHAR(64) NOT NULL DEFAULT '',
  node_id        VARCHAR(64) NOT NULL DEFAULT '',
  node_name      VARCHAR(255) NOT NULL DEFAULT '',
  agent_id       VARCHAR(64) NOT NULL DEFAULT '',
  agent_name     VARCHAR(255) NOT NULL DEFAULT '',
  session_id     VARCHAR(64) NOT NULL DEFAULT '',
  session_title  VARCHAR(255) NOT NULL DEFAULT '',
  space_id       VARCHAR(64) NOT NULL DEFAULT '',
  space_title    VARCHAR(255) NOT NULL DEFAULT '',
  issue_id       VARCHAR(64) NOT NULL DEFAULT '',
  issue_title    VARCHAR(255) NOT NULL DEFAULT '',
  project_id     VARCHAR(64) NOT NULL DEFAULT '',
  called_at      TIMESTAMPTZ NOT NULL,
  created_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_kb_usage_events_owner_time ON knowledge_usage_events (owner_user_id, called_at);
CREATE INDEX IF NOT EXISTS idx_kb_usage_events_owner_doc ON knowledge_usage_events (owner_user_id, connector_id, document_key, called_at);
CREATE INDEX IF NOT EXISTS idx_kb_usage_events_owner_read ON knowledge_usage_events (owner_user_id, read_id);
CREATE INDEX IF NOT EXISTS idx_kb_usage_events_owner_caller ON knowledge_usage_events (owner_user_id, caller_kind, called_at);
