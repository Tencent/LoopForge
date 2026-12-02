-- Idempotent PostgreSQL counterpart of migrations/064_user_disabled.sql
-- (upstream 050): member account disable/enable. disabled_at set = the account
-- cannot sign in and its sessions and API tokens stop working; nothing is deleted.
--
-- Optional: startup AutoMigrate adds the same columns.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/064_user_disabled.sql

ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled_by VARCHAR(64) NOT NULL DEFAULT '';
