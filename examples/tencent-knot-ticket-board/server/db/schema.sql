-- 客户工单看板 · MySQL 8 初始化 DDL（幂等：可重复执行，不丢数据）
-- 字符集三层一致：库 / 表 / 连接 均为 utf8mb4
-- 演示数据全部虚构，不含任何现场数据

SET NAMES utf8mb4;

CREATE DATABASE IF NOT EXISTS `knot_ticket`
  CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

USE `knot_ticket`;

CREATE TABLE IF NOT EXISTS `tickets` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `title`       VARCHAR(80)     NOT NULL,
  `description` VARCHAR(2000)   NOT NULL,
  `priority`    ENUM('低','中','高')             NOT NULL DEFAULT '中',
  `status`      ENUM('待处理','处理中','已解决')  NOT NULL DEFAULT '待处理',
  `submitter`   VARCHAR(40)     NOT NULL,
  `created_at`  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_created`   (`status`, `created_at` DESC, `id` DESC),
  KEY `idx_priority_created` (`priority`, `created_at` DESC, `id` DESC),
  KEY `idx_created`          (`created_at` DESC, `id` DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
