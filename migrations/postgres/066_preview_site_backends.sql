-- Idempotent PostgreSQL counterpart of migrations/066_preview_site_backends.sql
-- (upstream 052): run_previews.site_backends for previews of several frontend
-- repositories. NULL leaves existing previews on their current backend default.
--
-- Optional: startup AutoMigrate adds the same column.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/066_preview_site_backends.sql

ALTER TABLE IF EXISTS run_previews ADD COLUMN IF NOT EXISTS site_backends TEXT;
