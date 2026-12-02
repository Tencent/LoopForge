-- 053: 成员为 GitHub 仓库指定自己的账号。
--
-- 说明：
-- - 一个成员对同一个 GitHub 仓库（小写的 owner/repo）只保存一条选择；同一个
--   仓库绑定在多个项目里也只选一次。
-- - 没有记录表示「跟随当前账号」。
-- - 表里只有指向 user_git_http_credentials 的 credential_id，不存令牌。
-- - 删除账号时由 DeleteGitHTTPCredential 在同一事务里删除指向它的记录。
-- - gorm 增量迁移（autoMigrateIncremental）同样会补建此表，无需回填数据。

CREATE TABLE IF NOT EXISTS user_git_repository_accounts (
    user_id BIGINT NOT NULL,
    host VARCHAR(255) NOT NULL,
    repo_path VARCHAR(255) NOT NULL,
    credential_id VARCHAR(64) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    PRIMARY KEY (user_id, host, repo_path),
    KEY idx_user_git_repository_account_credential (user_id, credential_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
