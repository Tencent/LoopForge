-- 065（上游 051）: 访问密钥加密密文列（api_tokens.sealed_token）
--
-- 说明：
-- - sealed_token 保存经平台密钥加密后的访问密钥密文，供所属登录用户在“访问密钥”页面直接选用并复制 MCP 接入提示词。
-- - 列表接口（GET /api/auth/tokens）只返回 retrievable 标记，不返回明文；撤销密钥时清空该列。
-- - 旧版仅保存 token_hash 的密钥保持 NULL/空字符串（retrievable=false）；gorm 增量迁移同样会补建该列。

SET @api_tokens_sealed_token_ddl = IF(
 (SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema=DATABASE() AND table_name='api_tokens' AND column_name='sealed_token')=0,
 'ALTER TABLE api_tokens ADD COLUMN sealed_token TEXT NULL AFTER token_hash',
 'SELECT 1');
PREPARE api_tokens_sealed_token_stmt FROM @api_tokens_sealed_token_ddl;
EXECUTE api_tokens_sealed_token_stmt;
DEALLOCATE PREPARE api_tokens_sealed_token_stmt;
