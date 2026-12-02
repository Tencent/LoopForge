// mysql2 连接池：utf8mb4 连接、UTC 会话、全部参数化查询。
import mysql from 'mysql2/promise';

export function readDbConfig(env = process.env) {
  return {
    host: env.DB_HOST || '127.0.0.1',
    port: Number(env.DB_PORT || 3306),
    user: env.DB_USER || 'ticket',
    password: env.DB_PASSWORD || '',
    database: env.DB_NAME || 'knot_ticket',
  };
}

/**
 * 建立连接池。会话固定 UTC（契约 D10），连接字符集 utf8mb4。
 * @param {object} [overrides] 覆盖 readDbConfig 的结果（测试用）
 */
export function createPool(overrides = {}) {
  const cfg = { ...readDbConfig(), ...overrides };
  const pool = mysql.createPool({
    host: cfg.host,
    port: cfg.port,
    user: cfg.user,
    password: cfg.password,
    database: cfg.database,
    charset: 'utf8mb4',
    timezone: 'Z',
    waitForConnections: true,
    connectionLimit: Number(process.env.DB_POOL_SIZE || 10),
    queueLimit: 0,
    namedPlaceholders: false,
    supportBigNumbers: true,
    bigNumberStrings: false,
    dateStrings: false,
  });

  // 每条新连接都锁定 UTC 会话时区，避免 DATETIME 解释漂移
  pool.on('connection', (conn) => {
    conn.query("SET time_zone = '+00:00'");
  });

  return pool;
}
