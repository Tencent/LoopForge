-- Optional additive DDL for deployments that manage schema changes manually.
CREATE TABLE IF NOT EXISTS runner_resource_events (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 runner_id VARCHAR(128) NOT NULL,
 owner_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 run_id VARCHAR(64) NOT NULL,
 action VARCHAR(24) NOT NULL,
 outcome VARCHAR(24) NOT NULL,
 created_at DATETIME(3) NOT NULL,
 INDEX idx_resource_history (runner_id, created_at)
);
