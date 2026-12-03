-- Git HTTP(S) account selection per user and endpoint. Existing rows retain
-- their IDs and remain the default for their host until another is selected.
-- Startup AutoMigrate also adds these columns. No data backfill is required.

SET @git_http_account_active_ddl = IF(
  (SELECT COUNT(*) FROM information_schema.columns
   WHERE table_schema=DATABASE() AND table_name='user_git_http_credentials' AND column_name='active_for_host')=0,
  'ALTER TABLE user_git_http_credentials ADD COLUMN active_for_host BOOLEAN NOT NULL DEFAULT FALSE',
  'SELECT 1');
PREPARE git_http_account_active_stmt FROM @git_http_account_active_ddl;
EXECUTE git_http_account_active_stmt;
DEALLOCATE PREPARE git_http_account_active_stmt;

SET @git_http_oauth_account_ddl = IF(
  (SELECT COUNT(*) FROM information_schema.columns
   WHERE table_schema=DATABASE() AND table_name='user_git_http_credentials' AND column_name='github_oauth_account')=0,
  'ALTER TABLE user_git_http_credentials ADD COLUMN github_oauth_account VARCHAR(128) NOT NULL DEFAULT ''''',
  'SELECT 1');
PREPARE git_http_oauth_account_stmt FROM @git_http_oauth_account_ddl;
EXECUTE git_http_oauth_account_stmt;
DEALLOCATE PREPARE git_http_oauth_account_stmt;
