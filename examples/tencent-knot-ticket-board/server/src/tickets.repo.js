// 全部 SQL 的唯一出口。所有用户输入一律走 ? 占位符 + execute()（prepared statement）。
// 说明（契约 §6.2 / design §6.2）：LIMIT/OFFSET 的两个绑定值来自 parsePositiveInt 的
// 整数校验结果（/^\d+$/ 且 1<=page，1<=pageSize<=100），值域被锁死，不存在注入面；
// 这里仍使用占位符绑定，不拼接任何用户原始字符串。
//
// 执行走 db.createDb() 的有界执行器（F-02）：每次取连接有截止时间，语句有 timeout，
// 超时/队列满统一 503 快速失败。列表与流转（条件 UPDATE）都经过同一条通道。

import { createDb } from './db.js';

const COLUMNS = 'id, title, description, priority, status, submitter, created_at';

export function serializeRow(row) {
  return {
    id: Number(row.id),
    title: row.title,
    description: row.description,
    priority: row.priority,
    status: row.status,
    submitter: row.submitter,
    createdAt: new Date(row.created_at).toISOString(),
  };
}

/**
 * @param {import('mysql2/promise').Pool} pool
 * @param {{acquireTimeoutMs?:number, queryTimeoutMs?:number}} [options] 执行器时限（测试用）
 */
export function createRepo(pool, options = {}) {
  const db = createDb(pool, options);

  return {
    async create({ title, description, priority, submitter }) {
      const [result] = await db.execute(
        'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
        [title, description, priority, submitter],
      );
      const [rows] = await db.execute(
        `SELECT ${COLUMNS} FROM tickets WHERE id = ?`,
        [result.insertId],
      );
      return serializeRow(rows[0]);
    },

    async findById(id) {
      const [rows] = await db.execute(
        `SELECT ${COLUMNS} FROM tickets WHERE id = ?`,
        [id],
      );
      return rows.length ? serializeRow(rows[0]) : null;
    },

    /** 列表 + 总数：筛选条件按 AND 组合，排序 created_at DESC, id DESC。 */
    async list({ status, priority, page, pageSize }) {
      const where = [];
      const params = [];
      if (status !== undefined) {
        where.push('status = ?');
        params.push(status);
      }
      if (priority !== undefined) {
        where.push('priority = ?');
        params.push(priority);
      }
      const whereSql = where.length ? `WHERE ${where.join(' AND ')}` : '';

      // 先 COUNT：总数是短路判定与响应体都需要的唯一事实
      const [countRows] = await db.execute(
        `SELECT COUNT(*) AS total FROM tickets ${whereSql}`,
        params,
      );
      const total = Number(countRows[0].total);

      // F-01 / PG-01：offset 越界（含空集）直接返回准确 total + 空 items，绝不执行带 OFFSET 的
      // 深偏移查询。page > 总页数 ⟺ (page-1)*pageSize >= total；用整数比较而不是先乘，
      // 避免 page 接近 2^53-1 时乘积溢出安全整数、丢精度后再传给 MySQL（修前实测
      // offset=900719925474099000 触发 ER_WRONG_ARGUMENTS / 500）。
      const totalPages = total === 0 ? 0 : Math.ceil(total / pageSize);
      if (page > totalPages) return { total, items: [] };

      const offset = (page - 1) * pageSize; // 此处 0 <= offset < total，必为安全整数
      const [rows] = await db.execute(
        `SELECT ${COLUMNS} FROM tickets ${whereSql}
         ORDER BY created_at DESC, id DESC
         LIMIT ? OFFSET ?`,
        [...params, pageSize, offset],
      );

      return { total, items: rows.map(serializeRow) };
    },

    /** 各状态计数（徽标取 total，不新增统计接口）。 */
    async countByStatus(status) {
      const [rows] = await db.execute(
        'SELECT COUNT(*) AS total FROM tickets WHERE status = ?',
        [status],
      );
      return Number(rows[0].total);
    },

    /**
     * 条件更新：唯一并发保障。只有当前状态仍等于 expected 时才前进。
     * 单条 CAS UPDATE，无多语句事务；其时限由执行器 acquire 截止时间 + 语句 timeout +
     * 会话 max_execution_time 共同保证。
     * @returns {number} affectedRows
     */
    async transition(id, target, expected) {
      const [result] = await db.execute(
        'UPDATE tickets SET status = ? WHERE id = ? AND status = ?',
        [target, id, expected],
      );
      return result.affectedRows;
    },
  };
}
