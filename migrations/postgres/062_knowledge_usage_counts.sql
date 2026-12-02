-- Idempotent PostgreSQL counterpart of migrations/062_knowledge_usage_counts.sql
-- (upstream 048): per-user call counters for knowledge connectors and documents.
--
-- Optional: startup AutoMigrate creates the same tables.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/062_knowledge_usage_counts.sql

CREATE TABLE IF NOT EXISTS knowledge_connector_usage_counts (
  owner_user_id      BIGINT NOT NULL DEFAULT 0,
  connector_id       VARCHAR(64) NOT NULL,
  call_count         BIGINT NOT NULL DEFAULT 0,
  search_count       BIGINT NOT NULL DEFAULT 0,
  read_count         BIGINT NOT NULL DEFAULT 0,
  document_hit_count BIGINT NOT NULL DEFAULT 0,
  error_count        BIGINT NOT NULL DEFAULT 0,
  last_called_at     TIMESTAMPTZ,
  created_at         TIMESTAMPTZ,
  updated_at         TIMESTAMPTZ,
  PRIMARY KEY (owner_user_id, connector_id)
);

CREATE TABLE IF NOT EXISTS knowledge_document_usage_counts (
  owner_user_id    BIGINT NOT NULL DEFAULT 0,
  connector_id     VARCHAR(64) NOT NULL,
  document_key     VARCHAR(255) NOT NULL,
  source_id        VARCHAR(191) NOT NULL DEFAULT '',
  source_name      VARCHAR(255) NOT NULL DEFAULT '',
  document_id      VARCHAR(512) NOT NULL DEFAULT '',
  title            VARCHAR(255) NOT NULL DEFAULT '',
  file_name        VARCHAR(255) NOT NULL DEFAULT '',
  call_count       BIGINT NOT NULL DEFAULT 0,
  search_hit_count BIGINT NOT NULL DEFAULT 0,
  read_count       BIGINT NOT NULL DEFAULT 0,
  last_called_at   TIMESTAMPTZ,
  created_at       TIMESTAMPTZ,
  updated_at       TIMESTAMPTZ,
  PRIMARY KEY (owner_user_id, connector_id, document_key)
);
CREATE INDEX IF NOT EXISTS idx_knowledge_doc_usage_owner_calls ON knowledge_document_usage_counts (owner_user_id, call_count);
