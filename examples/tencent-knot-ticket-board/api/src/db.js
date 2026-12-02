'use strict';

const fs = require('node:fs');
const path = require('node:path');
const mysql = require('mysql2/promise');
const { Errors } = require('./domain/errors');

let pool = null;

function createPool(dbConfig) {
  pool = mysql.createPool({
    host: dbConfig.host,
    port: dbConfig.port,
    user: dbConfig.user,
    password: dbConfig.password,
    database: dbConfig.name,
    charset: 'utf8mb4',
    connectionLimit: dbConfig.connectionLimit,
    dateStrings: true, // DATETIME 以字符串返回，序列化层统一转 RFC3339
    timezone: 'Z',
    waitForConnections: true,
    queueLimit: dbConfig.connectionLimit * 10,
    connectTimeout: 5000,
    namedPlaceholders: false,
  });
  pool.on('connection', connection => {
    connection.query("SET SESSION time_zone = '+00:00', innodb_lock_wait_timeout = 5, max_execution_time = 5000", error => {
      if (error) connection.destroy();
    });
  });
  return pool;
}

function getPool() {
  return pool;
}

// mysql2 limits the queue length but doesn't time out a queued acquisition.
function acquireConnection() {
  return new Promise((resolve, reject) => {
    let expired = false;
    const timer = setTimeout(() => {
      expired = true;
      reject(Errors.dependencyUnavailable());
    }, 2000);
    pool.getConnection().then(conn => {
      clearTimeout(timer);
      if (expired) conn.release();
      else resolve(conn);
    }, error => {
      clearTimeout(timer);
      reject(wrapDbError(error));
    });
  });
}

async function withConnection(work) {
  const conn = await acquireConnection();
  try {
    return await work(conn);
  } catch (error) {
    throw wrapDbError(error);
  } finally {
    conn.release();
  }
}

// 应用启动时执行幂等 DDL（CREATE TABLE IF NOT EXISTS）。
async function bootstrap() {
  const sqlPath = path.join(__dirname, '..', 'db', 'init.sql');
  const ddl = fs.readFileSync(sqlPath, 'utf8');
  // 先去掉整行注释，再按分号切分；逐句执行避免开启多语句开关。
  const statements = ddl
    .split('\n')
    .filter((line) => !line.trim().startsWith('--'))
    .join('\n')
    .split(';')
    .map((s) => s.trim())
    .filter((s) => s.length > 0);
  const conn = await acquireConnection();
  try {
    for (const stmt of statements) {
      await conn.query(stmt);
    }
  } finally {
    conn.release();
  }
}

function wrapDbError(err) {
  // 连接丢失 / 超时 / 初始化失败 → 503 依赖不可用；绝不外泄原始信息。
  if (err && (err.code === 'ECONNREFUSED' || err.code === 'ETIMEDOUT' ||
      err.code === 'PROTOCOL_CONNECTION_LOST' || err.code === 'ER_BAD_DB_ERROR' ||
      err.code === 'ER_ACCESS_DENIED_ERROR' || err.code === 'ENOTFOUND' ||
      err.code === 'EHOSTUNREACH' || err.code === 'ER_LOCK_WAIT_TIMEOUT' ||
      err.code === 'ER_QUERY_TIMEOUT' || err.message === 'Queue limit reached.')) {
    return Errors.dependencyUnavailable();
  }
  return err;
}

// A1 创建工单
async function createTicket({ title, description, priority, submitter, status }) {
  return withConnection(async conn => {
    const [result] = await conn.execute(
      'INSERT INTO tickets (title, description, priority, status, submitter) VALUES (?, ?, ?, ?, ?)',
      [title, description, priority, status, submitter]
    );
    const [rows] = await conn.execute(
      'SELECT created_at FROM tickets WHERE id = ?',
      [result.insertId]
    );
    return { id: Number(result.insertId), createdAt: rows[0].created_at };
  });
}

// A2 列表：COUNT 与列表置于同一事务一致快照，避免 total/items 漂移。
async function listTickets({ status, priority, page, pageSize }) {
  const conn = await acquireConnection();
  try {
    await conn.beginTransaction();
    const where = [];
    const params = [];
    if (status !== undefined) { where.push('status = ?'); params.push(status); }
    if (priority !== undefined) { where.push('priority = ?'); params.push(priority); }
    const clause = where.length ? `WHERE ${where.join(' AND ')}` : '';

    const [countRows] = await conn.execute(`SELECT COUNT(*) AS total FROM tickets ${clause}`, params);
    const total = Number(countRows[0].total);
    const offset = (page - 1) * pageSize;
    if (offset >= total) {
      await conn.commit();
      return { total, items: [], page, pageSize };
    }
    const [items] = await conn.execute(
      `SELECT id, title, description, priority, status, submitter, created_at
       FROM tickets ${clause}
       ORDER BY created_at DESC, id DESC
       LIMIT ? OFFSET ?`,
      [...params, String(pageSize), String(offset)]
    );
    await conn.commit();
    return { total, items, page, pageSize };
  } catch (err) {
    try { await conn.rollback(); } catch (_) { /* ignore rollback error */ }
    throw wrapDbError(err);
  } finally {
    conn.release();
  }
}

// A3 详情
async function getTicketById(id) {
  return withConnection(async conn => {
    const [rows] = await conn.execute(
      'SELECT id, title, description, priority, status, submitter, created_at FROM tickets WHERE id = ?',
      [id]
    );
    return rows.length ? rows[0] : null;
  });
}

// A4 状态流转：事务内 SELECT ... FOR UPDATE 行锁 → transition → UPDATE → COMMIT。
// 返回 { kind: 'NOT_FOUND' } | { kind: 'CONFLICT', current, target } |
//        { kind: 'BAD_REQUEST' } | { kind: 'OK', ticket }
async function transitionTicket(id, target, transitionFn) {
  const conn = await acquireConnection();
  try {
    await conn.beginTransaction();
    const [rows] = await conn.execute('SELECT * FROM tickets WHERE id = ? FOR UPDATE', [id]);
    if (rows.length === 0) {
      await conn.commit();
      return { kind: 'NOT_FOUND' };
    }
    const current = rows[0];
    const decision = transitionFn(current.status, target);
    if (decision.kind !== 'OK') {
      await conn.rollback();
      return { ...decision, current: current.status, target };
    }
    await conn.execute('UPDATE tickets SET status = ? WHERE id = ?', [decision.next, id]);
    await conn.commit();
    return { kind: 'OK', ticket: { ...current, status: decision.next } };
  } catch (err) {
    try { await conn.rollback(); } catch (_) { /* ignore */ }
    throw wrapDbError(err);
  } finally {
    conn.release();
  }
}

// /api/ready 就绪检查：执行 SELECT 1
async function ping() {
  return withConnection(async conn => {
    await conn.execute('SELECT 1');
    return true;
  });
}

module.exports = {
  createPool,
  getPool,
  bootstrap,
  createTicket,
  listTickets,
  getTicketById,
  transitionTicket,
  ping,
};
