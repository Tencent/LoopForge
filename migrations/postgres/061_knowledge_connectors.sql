-- Idempotent PostgreSQL counterpart of migrations/061_knowledge_connectors.sql
-- (upstream 047): user-owned read-only knowledge connectors. The legacy
-- knowledge_settings / knowledge_submissions tables are kept.
--
-- Optional: startup AutoMigrate creates the same table.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/061_knowledge_connectors.sql

CREATE TABLE IF NOT EXISTS knowledge_connectors (
  id            VARCHAR(64) PRIMARY KEY,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  name          VARCHAR(128) NOT NULL,
  type          VARCHAR(32) NOT NULL,
  endpoint      TEXT NOT NULL,
  config_json   JSONB,
  secret_enc    TEXT,
  enabled       BOOLEAN NOT NULL DEFAULT true,
  created_at    TIMESTAMPTZ,
  updated_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_knowledge_connectors_owner ON knowledge_connectors (owner_user_id);
