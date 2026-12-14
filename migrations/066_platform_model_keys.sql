-- Preserve the original provider row for upgrades and rollback.
CREATE TABLE IF NOT EXISTS platform_model_keys (
  provider             VARCHAR(32) NOT NULL,
  api_key              TEXT NOT NULL,
  base_url             TEXT NOT NULL,
  internet_environment VARCHAR(64) NOT NULL DEFAULT '',
  models               TEXT NOT NULL,
  updated_by           BIGINT NOT NULL DEFAULT 0,
  updated_at           DATETIME(3) NULL,
  PRIMARY KEY (provider)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

INSERT INTO platform_model_keys (provider, api_key, base_url, internet_environment, models, updated_by, updated_at)
SELECT 'codebuddy', api_key, '', internet_environment, models, updated_by, updated_at
FROM platform_codebuddy_keys
WHERE id = 1 AND TRIM(api_key) <> ''
  AND NOT EXISTS (SELECT 1 FROM platform_model_keys WHERE provider = 'codebuddy');
