// F-01 / PG-01 回归测试：极端 page 与越界页必须先 COUNT 再短路，绝不执行带 OFFSET 的查询。
// 使用独立测试库（默认 knot_ticket_test，数据量小），通过包装连接记录真实执行的 SQL。
//
// 运行：npm test （需要真实 MySQL 8，DB_* 环境变量）
process.env.DB_NAME = process.env.DB_NAME_TEST || 'knot_ticket_test';

import test, { after, before } from 'node:test';
import assert from 'node:assert/strict';
import { createApp } from '../src/app.js';
import { createPool } from '../src/db.js';
import { createRepo } from '../src/tickets.repo.js';
import { runMigrations } from '../scripts/migrate.js';

const DB = process.env.DB_NAME;
const EXTREME_PAGE = '9007199254740991'; // 2^53-1：parsePositiveInt 允许的最大安全整数

let pool;
let server;
let base;
let executed = [];

/** 记录每条经过执行器的 SQL（含绑定参数），再交给真实连接执行。 */
function createRecordingPool(realPool, sink) {
  return {
    on: (...args) => realPool.on(...args),
    end: () => realPool.end(),
    getConnection: async () => {
      const conn = await realPool.getConnection();
      return {
        execute: (options) => {
          sink.push({
            sql: String(options.sql).replace(/\s+/g, ' ').trim(),
            values: options.values,
          });
          return conn.execute(options);
        },
        release: () => conn.release(),
        destroy: () => conn.destroy(),
      };
    },
  };
}

const seed = async (titles) => {
  await pool.query('DELETE FROM tickets');
  for (const title of titles) {
    await pool.execute(
      'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
      [title, 'pagination fixture', '中', '客服一组'],
    );
  }
};

const list = async (query) => {
  executed.length = 0;
  const res = await fetch(`${base}/api/tickets?${query}`);
  return { status: res.status, body: await res.json(), sql: executed.slice() };
};

const offsetQueries = (sql) => sql.filter((e) => /\bOFFSET\b/i.test(e.sql));

before(async () => {
  await runMigrations();
  pool = createPool({ database: DB });
  // 共享 sink：每个用例开头把 executed 指向同一个数组并清空
  const sink = [];
  const repo = createRepo(createRecordingPool(pool, sink), { acquireTimeoutMs: 2000 });
  const app = createApp({ repo });
  executed = sink;
  await new Promise((resolve) => {
    server = app.listen(0, '127.0.0.1', resolve);
  });
  base = `http://127.0.0.1:${server.address().port}`;
});

after(async () => {
  if (pool) {
    await pool.query('DELETE FROM tickets');
    await pool.end();
  }
  if (server) await new Promise((resolve) => server.close(resolve));
});

test('F-01 极端 page（2^53-1）→ 200 + 准确 total + 空 items，且未执行任何 OFFSET 查询', async () => {
  await seed(['A', 'B', 'C']);
  const { status, body, sql } = await list(`page=${EXTREME_PAGE}&pageSize=100`);
  assert.equal(status, 200);
  assert.equal(body.total, 3, 'total 必须是准确值而不是被丢弃的近似值');
  assert.deepEqual(body.items, []);
  assert.equal(offsetQueries(sql).length, 0, '不得执行带 OFFSET 的深偏移查询');
  assert.ok(
    sql.some((e) => /COUNT\(\*\)/i.test(e.sql)),
    '必须先 COUNT 再判定',
  );
});

test('F-01 空集上的任意 page → 200 + total=0 + 空 items，无 OFFSET 查询', async () => {
  await seed([]);
  for (const page of ['1', '2', '999999']) {
    const { status, body, sql } = await list(`page=${page}&pageSize=20`);
    assert.equal(status, 200);
    assert.equal(body.total, 0);
    assert.deepEqual(body.items, []);
    assert.equal(offsetQueries(sql).length, 0);
  }
});

test('F-01 越界页（page > 总页数）短路；界内页仍正常带 OFFSET 取值', async () => {
  await seed(['A', 'B', 'C', 'D', 'E']);

  const beyond = await list('page=2&pageSize=2');
  assert.equal(beyond.status, 200);
  assert.equal(beyond.body.total, 5);
  assert.equal(beyond.body.items.length, 2);
  assert.equal(offsetQueries(beyond.sql).length, 1, '合法第 2 页仍需 OFFSET');
  const params = offsetQueries(beyond.sql)[0].values;
  assert.deepEqual(params.slice(-2), [2, 2]);
  assert.ok(Number.isSafeInteger(params[params.length - 1]), 'offset 必须是安全整数');

  const lastPage = await list('page=3&pageSize=2'); // offset=4 < total=5
  assert.equal(lastPage.body.items.length, 1);
  assert.equal(offsetQueries(lastPage.sql).length, 1);

  const past = await list('page=4&pageSize=2'); // offset=6 >= total=5
  assert.equal(past.status, 200);
  assert.equal(past.body.total, 5);
  assert.deepEqual(past.body.items, []);
  assert.equal(offsetQueries(past.sql).length, 0, 'offset 越界必须短路，不查库');
});

test('F-01 筛选组合下短路仍返回该筛选的准确 total', async () => {
  await pool.query('DELETE FROM tickets');
  await pool.execute(
    'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
    ['high-1', 'd', '高', '客服一组'],
  );
  await pool.execute(
    'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
    ['high-2', 'd', '高', '客服一组'],
  );
  await pool.execute(
    'INSERT INTO tickets (title, description, priority, submitter) VALUES (?, ?, ?, ?)',
    ['low-1', 'd', '低', '客服一组'],
  );

  const { status, body, sql } = await list(
    `status=${encodeURIComponent('待处理')}&priority=${encodeURIComponent('高')}&page=${EXTREME_PAGE}`,
  );
  assert.equal(status, 200);
  assert.equal(body.total, 2);
  assert.deepEqual(body.items, []);
  assert.equal(offsetQueries(sql).length, 0);
  // 参数化：两个筛选值都以 ? 绑定，SQL 文本不含用户值
  const countSql = sql.find((e) => /COUNT\(\*\)/i.test(e.sql));
  assert.ok(countSql);
  assert.ok(!/待处理|高/.test(countSql.sql));
  assert.deepEqual(countSql.values, ['待处理', '高']);
});
