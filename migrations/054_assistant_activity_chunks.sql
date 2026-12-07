-- Optional additive DDL. Startup AutoMigrate also creates this table.
CREATE TABLE IF NOT EXISTS assistant_activity_chunks (
  session_id VARCHAR(64) NOT NULL,
  trace_ref VARCHAR(64) NOT NULL,
  chunk_no BIGINT NOT NULL,
  payload LONGBLOB NOT NULL,
  dispatch_ids JSON NOT NULL,
  PRIMARY KEY (session_id, trace_ref, chunk_no)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
