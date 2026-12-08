CREATE TABLE IF NOT EXISTS issue_attachments (
  issue_id VARCHAR(64) NOT NULL,
  id VARCHAR(32) NOT NULL,
  name VARCHAR(255),
  kind VARCHAR(16),
  media_type VARCHAR(128),
  size BIGINT DEFAULT 0,
  data MEDIUMBLOB,
  position INT,
  PRIMARY KEY (issue_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS run_issue_assets (
  run_id VARCHAR(64) NOT NULL,
  id VARCHAR(32) NOT NULL,
  legacy_image BOOLEAN NOT NULL,
  name VARCHAR(255),
  kind VARCHAR(16),
  media_type VARCHAR(128),
  data MEDIUMBLOB,
  position INT,
  PRIMARY KEY (run_id, id, legacy_image)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
