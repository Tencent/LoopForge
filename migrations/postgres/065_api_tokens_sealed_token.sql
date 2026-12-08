-- Idempotent PostgreSQL counterpart of migrations/065_api_tokens_sealed_token.sql
-- (upstream 051): api_tokens.sealed_token keeps the access key encrypted with the
-- platform key so its owner can copy the MCP prompt again. Keys created before
-- this column stay empty (retrievable=false); revoking a key clears it.
--
-- Optional: startup AutoMigrate adds the same column.
--   docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/065_api_tokens_sealed_token.sql

ALTER TABLE api_tokens ADD COLUMN IF NOT EXISTS sealed_token TEXT;
