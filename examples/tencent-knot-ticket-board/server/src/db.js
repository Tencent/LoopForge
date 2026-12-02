// mysql2 连接池：utf8mb4 连接、UTC 会话、全部参数化查询。
//
// F-02 / CP-20 修复（修前：queueLimit=0 + 未设 connectTimeout + 无 acquire 超时）：
//   1. queueLimit 默认取 connectionLimit*2（有限队列，满了立即失败，不再无界排队）；
//   2. connectTimeout 默认 3000ms（≤5s，建连失败快速暴露）；
//   3. 池本身没有 acquire 超时参数，由 createDb() 的 acquire() 用截止时间兜底；
//   4. 语句级 timeout（默认 5000ms）+ 会话 max_execution_time，列表与写路径都有上界；
//   5. 以上任一超时/队列满统一映射为 503，且「迟到的连接」一律 release，不泄漏。
import mysql from 'mysql2/promise';
import { dbUnavailable } from './errors.js';

export const DB_POOL_DEFAULTS = Object.freeze({
  connectionLimit: 10,
  queueLimit: 50,
  connectTimeoutMs: 3000,
  acquireTimeoutMs: 2000,
  queryTimeoutMs: 5000,
});

export function readDbConfig(env = process.env) {
  return {
    host: env.DB_HOST || '127.0.0.1',
    socketPath: env.DB_SOCKET_PATH || undefined,
    port: Number(env.DB_PORT || 3306),
    user: env.DB_USER || 'ticket',
    password: env.DB_PASSWORD || '',
    database: env.DB_NAME || 'knot_ticket',
  };
}

/** 环境变量取值：非法值回落到默认值，绝不把 NaN 传给 mysql2。 */
function intFrom(raw, fallback, { min = 1, max = Number.MAX_SAFE_INTEGER } = {}) {
  if (raw === undefined || raw === null || raw === '') return fallback;
  const value = Number(raw);
  if (!Number.isInteger(value) || value < min || value > max) return fallback;
  return value;
}

/**
 * 建立连接池。会话固定 UTC（契约 D10），连接字符集 utf8mb4。
 * @param {object} [overrides] 覆盖 readDbConfig 的结果（测试用）
 */
export function createPool(overrides = {}) {
  const cfg = { ...readDbConfig(), ...overrides };
  const connectionLimit = intFrom(process.env.DB_POOL_SIZE, DB_POOL_DEFAULTS.connectionLimit, {
    max: 100,
  });
  const queueLimit = intFrom(
    process.env.DB_QUEUE_LIMIT,
    Math.max(connectionLimit * 5, 1), // 5×连接数：够 50 并发排队，同时有硬上界
    { max: 10000 },
  );
  const connectTimeout = intFrom(
    process.env.DB_CONNECT_TIMEOUT_MS,
    DB_POOL_DEFAULTS.connectTimeoutMs,
    { max: 5000 },
  );
  const statementTimeout = intFrom(
    process.env.DB_QUERY_TIMEOUT_MS,
    DB_POOL_DEFAULTS.queryTimeoutMs,
    { max: 60000 },
  );

  const pool = mysql.createPool({
    host: cfg.host,
    socketPath: cfg.socketPath,
    port: cfg.port,
    user: cfg.user,
    password: cfg.password,
    database: cfg.database,
    charset: 'utf8mb4',
    timezone: 'Z',
    waitForConnections: true,
    connectionLimit,
    queueLimit, // F-02：有限队列，满队列立即失败（修前为 0 = 无上限）
    connectTimeout, // F-02：建连上界 3000ms（修前走默认 10000ms）
    namedPlaceholders: false,
    supportBigNumbers: true,
    bigNumberStrings: false,
    dateStrings: false,
  });

  // 每条新连接都锁定 UTC 会话时区，并给只读语句加服务端硬超时
  pool.on('connection', (conn) => {
    conn.query("SET time_zone = '+00:00'");
    // statementTimeout 来自 intFrom 的白名单数值，不含任何外部输入
    conn.query(`SET SESSION max_execution_time = ${statementTimeout}`);
  });

  return pool;
}

/** 连接池/网络层错误 → 统一 503（对外不暴露 SQL、驱动堆栈、连接串）。 */
function isUnavailableError(err) {
  if (!err) return false;
  const code = err.code || err.errorno;
  return (
    code === 'PROTOCOL_SEQUENCE_TIMEOUT' || // 语句 inactivity timeout
    code === 'ETIMEDOUT' || // connectTimeout / 建连超时
    code === 'ECONNREFUSED' ||
    code === 'PROTOCOL_CONNECTION_LOST' ||
    code === 'ER_CON_COUNT_ERROR' || // too many connections
    code === 'ER_QUERY_TIMEOUT' || // max_execution_time 触发
    /Queue limit reached|Pool is closed/i.test(err.message || '')
  );
}

/**
 * 有界执行器：所有 SQL 的唯一出口。
 * - acquire()：取连接带截止时间；超时/队列满 → 503；迟到的连接在到达时立刻 release。
 * - execute()：语句带 timeout；语句超时的连接直接 destroy（不再放回池中被污染的连接）。
 * @param {import('mysql2/promise').Pool} pool
 * @param {{acquireTimeoutMs?:number, queryTimeoutMs?:number}} [options]
 */
export function createDb(pool, options = {}) {
  const acquireTimeoutMs = intFrom(
    options.acquireTimeoutMs ?? process.env.DB_ACQUIRE_TIMEOUT_MS,
    DB_POOL_DEFAULTS.acquireTimeoutMs,
    { max: 60000 },
  );
  const queryTimeoutMs = intFrom(
    options.queryTimeoutMs ?? process.env.DB_QUERY_TIMEOUT_MS,
    DB_POOL_DEFAULTS.queryTimeoutMs,
    { max: 60000 },
  );

  function acquire() {
    return new Promise((resolve, reject) => {
      let settled = false;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        console.error(`[db] acquire timeout after ${acquireTimeoutMs}ms -> 503`);
        reject(dbUnavailable());
      }, acquireTimeoutMs);

      pool.getConnection().then(
        (conn) => {
          if (settled) {
            // 截止时间已过才拿到连接：必须立刻归还，绝不泄漏（也不会被本次请求使用）
            try {
              conn.release();
            } catch {
              /* 连接已失效时忽略 */
            }
            return;
          }
          settled = true;
          clearTimeout(timer);
          resolve(conn);
        },
        (err) => {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          console.error(`[db] acquire failed: ${(err && (err.code || err.message)) || 'unknown'}`);
          reject(dbUnavailable());
        },
      );
    });
  }

  async function execute(sql, values = []) {
    const conn = await acquire();
    let discard = false;
    try {
      const [rows] = await conn.execute({ sql, values, timeout: queryTimeoutMs });
      return [rows];
    } catch (err) {
      if (isUnavailableError(err)) {
        discard = err && err.code === 'PROTOCOL_SEQUENCE_TIMEOUT';
        console.error(`[db] statement failed: ${(err && (err.code || err.message)) || 'unknown'}`);
        throw dbUnavailable();
      }
      throw err;
    } finally {
      try {
        if (discard) conn.destroy();
        else conn.release();
      } catch {
        /* 已销毁/已关闭的连接无需再处理 */
      }
    }
  }

  return {
    execute,
    acquire,
    end: () => pool.end(),
  };
}
