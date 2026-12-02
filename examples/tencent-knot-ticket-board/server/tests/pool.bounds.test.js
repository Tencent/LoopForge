// F-02 / CP-20 回归测试：连接池排队有上界、取连接有截止时间、语句有 timeout；
// 池耗尽/队列满/语句超时 → 503 快速失败；迟到的连接必须归还；恢复后请求正常。
// 真实 MySQL 8（独立测试库），不 mock 驱动。
//
// 运行：npm test
process.env.DB_NAME = process.env.DB_NAME_TEST || 'knot_ticket_test';

import test, { after, before } from 'node:test';
import assert from 'node:assert/strict';
import { createApp } from '../src/app.js';
import { createDb, createPool } from '../src/db.js';
import { createRepo } from '../src/tickets.repo.js';
import { runMigrations } from '../scripts/migrate.js';

const DB = process.env.DB_NAME;
const ACQUIRE_MS = 250;

let pool;
let server;
let base;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const timed = async (path) => {
  const started = Date.now();
  const res = await fetch(`${base}${path}`);
  const body = await res.json();
  return { status: res.status, body, ms: Date.now() - started };
};

before(async () => {
  await runMigrations();
  // 小池：1 条连接 + 队列上限 1，便于在 1 秒内精确复现池耗尽
  process.env.DB_POOL_SIZE = '1';
  process.env.DB_QUEUE_LIMIT = '1';
  pool = createPool({ database: DB });
  const repo = createRepo(pool, { acquireTimeoutMs: ACQUIRE_MS, queryTimeoutMs: 2000 });
  const app = createApp({ repo });
  await new Promise((resolve) => {
    server = app.listen(0, '127.0.0.1', resolve);
  });
  base = `http://127.0.0.1:${server.address().port}`;
});

after(async () => {
  delete process.env.DB_POOL_SIZE;
  delete process.env.DB_QUEUE_LIMIT;
  if (pool) await pool.end();
  if (server) await new Promise((resolve) => server.close(resolve));
});

test('F-02 池配置有界：queueLimit 有限且 connectTimeout ≤ 5s（修前为 0 / 10000）', () => {
  const cfg = pool.pool.config;
  assert.equal(cfg.connectionLimit, 1);
  assert.equal(cfg.queueLimit, 1, '队列必须有上限，0 表示无界排队');
  const connectTimeout = cfg.connectionConfig.connectTimeout;
  assert.ok(connectTimeout > 0 && connectTimeout <= 5000, `connectTimeout=${connectTimeout} 必须 ≤5000ms`);
});

test('F-02 池耗尽 + 队列满 → 503 快速失败（不挂起、不 500、不泄漏 SQL/堆栈）', async () => {
  const held = await pool.getConnection(); // 占满唯一连接（模拟一条慢查询）
  try {
    const queued = timed('/api/tickets?page=1&pageSize=20'); // 占满唯一队列位
    await sleep(50);
    const overflow = await timed('/api/tickets?page=1&pageSize=20'); // 队列已满

    assert.equal(overflow.status, 503, '队列满必须 503');
    assert.equal(overflow.body.code, 'SERVICE_UNAVAILABLE');
    assert.ok(overflow.ms < 1000, `队列满应立即失败，实测 ${overflow.ms}ms`);
    assert.ok(!/SELECT|tickets|stack|ER_/i.test(JSON.stringify(overflow.body)), '503 不得暴露 SQL/堆栈');

    const queuedResult = await queued;
    assert.equal(queuedResult.status, 503, '排队超过截止时间必须 503');
    assert.ok(
      queuedResult.ms >= ACQUIRE_MS && queuedResult.ms < ACQUIRE_MS + 1500,
      `应在约 ${ACQUIRE_MS}ms 截止，实测 ${queuedResult.ms}ms`,
    );
  } finally {
    held.release();
  }
});

test('F-02 迟到的连接必须归还：超时后池恢复可用，后续请求 200', async () => {
  const held = await pool.getConnection();
  const pending = timed('/api/tickets?page=1&pageSize=20'); // 250ms 后超时
  const timedOut = await pending;
  assert.equal(timedOut.status, 503);

  // 超时之后才把连接还回池：排队中的 getConnection 此刻才拿到连接 → 必须立即 release
  held.release();
  await sleep(100);

  const free = pool.pool._freeConnections.length;
  assert.equal(free, 1, `迟到连接必须归还到池，实测空闲连接 ${free}`);

  const recovered = await timed('/api/tickets?page=1&pageSize=20');
  assert.equal(recovered.status, 200, '恢复后请求必须成功');
  assert.equal(typeof recovered.body.total, 'number');
});

test('F-02 语句超时 → 503，且被污染连接 destroy 后仍可继续服务', async () => {
  const db = createDb(pool, { acquireTimeoutMs: 2000, queryTimeoutMs: 120 });
  await assert.rejects(
    () => db.execute('SELECT SLEEP(1)'),
    (err) => err.status === 503 && err.code === 'SERVICE_UNAVAILABLE',
  );
  const [rows] = await db.execute('SELECT 1 AS ok');
  assert.equal(rows[0].ok, 1, '超时连接被丢弃后，下一次查询仍能成功');
});

test('F-02 正常态：连续 5 次请求全部 200（无泄漏、无残留 503）', async () => {
  for (let i = 0; i < 5; i += 1) {
    const res = await timed('/api/tickets?page=1&pageSize=20');
    assert.equal(res.status, 200);
  }
});
