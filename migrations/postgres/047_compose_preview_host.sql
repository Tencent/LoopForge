-- Idempotent PostgreSQL counterpart of migrations/047_compose_preview_host.sql:
-- the single platform compose preview host (runner, URL template, shared HMAC
-- secret, growing version) and the preview host capability runners report
-- (docs/proposals/compose-preview-environments.md §9).
--
-- Apply manually; startup AutoMigrate also creates both.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/047_compose_preview_host.sql

CREATE TABLE IF NOT EXISTS compose_preview_hosts (
  id VARCHAR(32) PRIMARY KEY,
  runner_id VARCHAR(64) NOT NULL DEFAULT '',
  base_url VARCHAR(1024) NOT NULL DEFAULT '',
  secret VARCHAR(128) NOT NULL DEFAULT '',
  version BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ
);
ALTER TABLE runners ADD COLUMN IF NOT EXISTS preview_host JSON;
-- Rotation grace: the secret a rotation replaced, kept until previous_until.
ALTER TABLE compose_preview_hosts ADD COLUMN IF NOT EXISTS previous_secret VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE compose_preview_hosts ADD COLUMN IF NOT EXISTS previous_until TIMESTAMPTZ;
