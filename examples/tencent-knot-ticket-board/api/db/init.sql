-- 客户工单看板 · 幂等初始化 DDL（design.md §1.3 / NFR-1）
-- 仅使用 CREATE TABLE IF NOT EXISTS，重复执行不报错、不丢数据、不改结构。
-- 字符集 utf8mb4；排序键 created_at DESC, id DESC 与列表查询一致（闭环 R4）。
CREATE TABLE IF NOT EXISTS `tickets` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `title`       VARCHAR(80)     NOT NULL,
  `description` VARCHAR(2000)   NOT NULL,
  `priority`    ENUM('低','中','高')            NOT NULL DEFAULT '中',
  `status`      ENUM('待处理','处理中','已解决') NOT NULL DEFAULT '待处理',
  `submitter`   VARCHAR(40)     NOT NULL,
  `created_at`  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_created` (`created_at` DESC, `id` DESC),
  KEY `idx_status_created`         (`status`,  `created_at` DESC, `id` DESC),
  KEY `idx_priority_created`       (`priority`,`created_at` DESC, `id` DESC),
  KEY `idx_status_priority_created`(`status`, `priority`, `created_at` DESC, `id` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
