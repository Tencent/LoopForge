-- 064（上游 050）: 成员账号停用 / 启用（users.disabled_at、users.disabled_by）
--
-- 说明：
-- - disabled_at 非空表示账号已被平台管理员停用：不能登录，已有会话和 API Token 立即失效。
-- - disabled_by 记录执行停用的管理员登录名；启用时两列一起清空。
-- - 停用不删除任何用户数据；gorm 增量迁移（autoMigrateIncremental）同样会补建这两列。

SET @users_disabled_at_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='users' AND column_name='disabled_at')=0,
 'ALTER TABLE users ADD COLUMN disabled_at DATETIME(3) NULL AFTER platform_role',
 'SELECT 1');
PREPARE users_disabled_at_stmt FROM @users_disabled_at_ddl;
EXECUTE users_disabled_at_stmt;
DEALLOCATE PREPARE users_disabled_at_stmt;

SET @users_disabled_by_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='users' AND column_name='disabled_by')=0,
 'ALTER TABLE users ADD COLUMN disabled_by VARCHAR(64) NOT NULL DEFAULT '''' AFTER disabled_at',
 'SELECT 1');
PREPARE users_disabled_by_stmt FROM @users_disabled_by_ddl;
EXECUTE users_disabled_by_stmt;
DEALLOCATE PREPARE users_disabled_by_stmt;
