-- Idempotent PostgreSQL counterpart of migrations/040_assistant_approval_review_model.sql
-- (upstream v0.4.2). Optional: startup AutoMigrate adds the same columns.
-- "帮我批准" review configuration; existing users keep following the
-- conversation's CLI and model (empty mode = follow).
ALTER TABLE assistant_preferences ADD COLUMN IF NOT EXISTS approval_review_mode varchar(32) NOT NULL DEFAULT '';
ALTER TABLE assistant_preferences ADD COLUMN IF NOT EXISTS approval_review_model varchar(160) NOT NULL DEFAULT '';
ALTER TABLE assistant_preferences ADD COLUMN IF NOT EXISTS approval_review_api_json text;
