-- Optional manual additive DDL. Startup AutoMigrate also adds these columns.
-- Stores optional "帮我批准" AI review configuration:
--   - approval_review_mode: "follow" (default), "cli", or "api"
--   - approval_review_model: "<cli>:<modelID>" when mode is "cli"
--   - approval_review_api_json: standalone HTTP API config (protocol, baseUrl, model, apiKey) when mode is "api"
--
-- Idempotent: each column is added only when missing (MySQL 8 has no
-- ADD COLUMN IF NOT EXISTS). PostgreSQL:
-- migrations/postgres/040_assistant_approval_review_model.sql.

SET @lf_sql := IF((SELECT COUNT(*) FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'assistant_preferences' AND COLUMN_NAME = 'approval_review_mode') = 0,
  'ALTER TABLE assistant_preferences ADD COLUMN approval_review_mode VARCHAR(32) NOT NULL DEFAULT ''''',
  'DO 0');
PREPARE lf_stmt FROM @lf_sql;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;

SET @lf_sql := IF((SELECT COUNT(*) FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'assistant_preferences' AND COLUMN_NAME = 'approval_review_model') = 0,
  'ALTER TABLE assistant_preferences ADD COLUMN approval_review_model VARCHAR(160) NOT NULL DEFAULT ''''',
  'DO 0');
PREPARE lf_stmt FROM @lf_sql;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;

SET @lf_sql := IF((SELECT COUNT(*) FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'assistant_preferences' AND COLUMN_NAME = 'approval_review_api_json') = 0,
  'ALTER TABLE assistant_preferences ADD COLUMN approval_review_api_json TEXT NULL',
  'DO 0');
PREPARE lf_stmt FROM @lf_sql;
EXECUTE lf_stmt;
DEALLOCATE PREPARE lf_stmt;
