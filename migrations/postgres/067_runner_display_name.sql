-- Idempotent PostgreSQL counterpart of migrations/067_runner_display_name.sql
-- (upstream 053): runners.display_name, the name an owner gives an execution
-- machine. NULL makes the name reported by the runner the default.
--
-- Optional: startup AutoMigrate adds the same column.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/067_runner_display_name.sql

ALTER TABLE IF EXISTS runners ADD COLUMN IF NOT EXISTS display_name VARCHAR(120);
