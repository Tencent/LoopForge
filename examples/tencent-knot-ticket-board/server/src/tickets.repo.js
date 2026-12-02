// 全部 SQL 的唯一出口。所有用户输入一律走 ? 占位符 + execute()（prepared statement）。
// 说明（契约 §6.2 / design §6.2）：LIMIT/OFFSET 的两个绑定值来自 parsePositiveInt 的
// 整数校验结果（/^\d+$/ 且 1<=page，1<=pageSize<=100），值域被锁死，不存在注入面；
// 这里仍使用占位符绑定，不拼接任何用户原始字符串。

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
 */
export function createRepo(pool) {
  return {
    async create({ title, description, priority, submitter }) {
      const [result] = await pool.execute(
        'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
        [title, description, priority, submitter],
      );
      const [rows] = await pool.execute(
        `SELECT ${COLUMNS} FROM tickets WHERE id = ?`,
        [result.insertId],
      );
      return serializeRow(rows[0]);
    },

    async findById(id) {
      const [rows] = await pool.execute(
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

      const [countRows] = await pool.execute(
        `SELECT COUNT(*) AS total FROM tickets ${whereSql}`,
        params,
      );
      const total = Number(countRows[0].total);

      const offset = (page - 1) * pageSize;
      const [rows] = await pool.execute(
        `SELECT ${COLUMNS} FROM tickets ${whereSql}
         ORDER BY created_at DESC, id DESC
         LIMIT ? OFFSET ?`,
        [...params, pageSize, offset],
      );

      return { total, items: rows.map(serializeRow) };
    },

    /** 各状态计数（徽标取 total，不新增统计接口）。 */
    async countByStatus(status) {
      const [rows] = await pool.execute(
        'SELECT COUNT(*) AS total FROM tickets WHERE status = ?',
        [status],
      );
      return Number(rows[0].total);
    },

    /**
     * 条件更新：唯一并发保障。只有当前状态仍等于 expected 时才前进。
     * @returns {number} affectedRows
     */
    async transition(id, target, expected) {
      const [result] = await pool.execute(
        'UPDATE tickets SET status = ? WHERE id = ? AND status = ?',
        [target, id, expected],
      );
      return result.affectedRows;
    },
  };
}
