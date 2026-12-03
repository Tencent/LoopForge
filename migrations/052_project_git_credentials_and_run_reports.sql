-- 052: 项目共享 Git 凭据、网页会话 LOOP 完成回报、S3 产物清理、成员职责
--
-- 说明：
-- - project_git_credentials 按项目和 HTTP(S) 端点保存一个加密令牌，令牌密文与
--   project_credentials 使用同一密钥。
-- - assistant_run_completions 记录由网页会话发起的顶层 LOOP 的终态回报。
-- - run_artifact_object_cleanup 记录待删除的对象存储产物；run_artifact_blobs.object_key
--   非空表示该产物字节在对象存储中。
-- - project_members.duties 保存成员职责，人工审批可按职责指定审批人。
-- - gorm 增量迁移（autoMigrateIncremental）同样会补建这些表和列，无需回填数据。

CREATE TABLE IF NOT EXISTS project_git_credentials (
    project_id VARCHAR(64) NOT NULL,
    id VARCHAR(64) NOT NULL,
    host VARCHAR(255) NOT NULL,
    username VARCHAR(255) NOT NULL,
    ciphertext MEDIUMBLOB NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    PRIMARY KEY (project_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS assistant_run_completions (
    session_id VARCHAR(64) NOT NULL,
    run_id VARCHAR(64) NOT NULL,
    sequence BIGINT NOT NULL,
    owner_id BIGINT NULL,
    project_id VARCHAR(64) NULL,
    finished_at DATETIME(3) NULL,
    payload JSON NULL,
    PRIMARY KEY (session_id, run_id, sequence),
    KEY idx_assistant_run_completion_time (session_id, finished_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS run_artifact_object_cleanup (
    object_key VARCHAR(128) NOT NULL,
    delete_at DATETIME(3) NULL,
    PRIMARY KEY (object_key),
    KEY idx_run_artifact_object_cleanup_delete_at (delete_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

SET @run_artifact_object_key_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='run_artifact_blobs' AND column_name='object_key')=0,
 'ALTER TABLE run_artifact_blobs ADD COLUMN object_key VARCHAR(128) NULL',
 'SELECT 1');
PREPARE run_artifact_object_key_stmt FROM @run_artifact_object_key_ddl;
EXECUTE run_artifact_object_key_stmt;
DEALLOCATE PREPARE run_artifact_object_key_stmt;

SET @project_member_duties_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='project_members' AND column_name='duties')=0,
 'ALTER TABLE project_members ADD COLUMN duties JSON NULL',
 'SELECT 1');
PREPARE project_member_duties_stmt FROM @project_member_duties_ddl;
EXECUTE project_member_duties_stmt;
DEALLOCATE PREPARE project_member_duties_stmt;
