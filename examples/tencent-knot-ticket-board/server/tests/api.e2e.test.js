// 接口级集成测试：连真实 MySQL 8（独立测试库），覆盖创建 / 列表筛选 / 非法流转 / 404
// 以及健康检查、CORS、双入口等价、参数化查询（注入串按普通文本处理）。
//
// 运行前提：DB 环境变量指向真实 MySQL 8；测试库默认 knot_ticket_test。
// 运行：npm test
process.env.DB_NAME = process.env.DB_NAME_TEST || 'knot_ticket_test';

import test, { after, before } from 'node:test';
import assert from 'node:assert/strict';
import { createApp } from '../src/app.js';
import { createPool } from '../src/db.js';
import { createRepo } from '../src/tickets.repo.js';
import { runMigrations } from '../scripts/migrate.js';

let pool;
let server;
let base;

const json = (path, init) => fetch(`${base}${path}`, init);

before(async () => {
  await runMigrations(); // 建库 + 建表（幂等）
  pool = createPool({ database: process.env.DB_NAME });
  const repo = createRepo(pool);
  const app = createApp({ repo, corsOrigins: 'http://localhost:5173' });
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

const clearTickets = () => pool.query('DELETE FROM tickets');

const createTicket = async (overrides = {}) => {
  const body = {
    title: '打印机无法连接',
    description: '3 楼会议室打印机离线',
    priority: '高',
    submitter: '客服一组',
    ...overrides,
  };
  const res = await json('/api/tickets', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  return { res, body: await res.json() };
};

test('A1 健康检查返回 200 且 body 恰为 {"status":"ok"}', async () => {
  const res = await json('/api/health');
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), { status: 'ok' });
});

test('A3 创建：201 + 完整对象（id/createdAt/status=待处理, 中文不转义）', async () => {
  await clearTickets();
  const { res, body } = await createTicket();
  assert.equal(res.status, 201);
  assert.equal(typeof body.id, 'number');
  assert.equal(body.status, '待处理');
  assert.equal(body.priority, '高');
  assert.match(body.createdAt, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/);
  const raw = await (await json(`/api/tickets/${body.id}`)).text();
  assert.ok(raw.includes('打印机无法连接'), '中文不得转义为 \\uXXXX');
});

test('A3 创建：title 为空 → 400 且带 field=title', async () => {
  const { res, body } = await createTicket({ title: '' });
  assert.equal(res.status, 400);
  assert.equal(body.code, 'VALIDATION_ERROR');
  assert.equal(body.field, 'title');
});

test('A3 创建：全空白 / 超长 / 非法 priority 各自 400 且字段正确', async () => {
  const blank = await createTicket({ description: '   ' });
  assert.equal(blank.res.status, 400);
  assert.equal(blank.body.field, 'description');

  const tooLong = await createTicket({ title: '😀'.repeat(81) });
  assert.equal(tooLong.res.status, 400);
  assert.equal(tooLong.body.field, 'title');

  const badPriority = await createTicket({ priority: 'urgent' });
  assert.equal(badPriority.res.status, 400);
  assert.equal(badPriority.body.field, 'priority');

  const emoji80 = await createTicket({ title: '😀'.repeat(80) });
  assert.equal(emoji80.res.status, 201, '80 个 emoji（80 码点）应通过');
});

test('A2 列表：status 筛选 + createdAt 倒序 + total/items 形状', async () => {
  await clearTickets();
  await createTicket({ title: 'A', description: 'a' });
  await createTicket({ title: 'B', description: 'b' });
  const created = await createTicket({ title: 'C', description: 'c', priority: '低' });

  const res = await json(
    `/api/tickets?status=${encodeURIComponent('待处理')}&page=1&pageSize=20`,
  );
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(body.total, 3);
  assert.equal(body.items.length, 3);
  assert.deepEqual(Object.keys(body.items[0]).sort(), [
    'createdAt',
    'description',
    'id',
    'priority',
    'status',
    'submitter',
    'title',
  ]);
  assert.ok(body.items.every((t) => t.status === '待处理'));
  const ids = body.items.map((t) => t.id);
  assert.equal(ids[0], created.body.id, '最新创建的排在最前');
  for (let i = 1; i < ids.length; i += 1) assert.ok(ids[i] < ids[i - 1]);
});

test('A2 列表：priority 筛选与组合筛选', async () => {
  await clearTickets();
  await createTicket({ priority: '高' });
  await createTicket({ priority: '中' });
  await createTicket({ priority: '低' });

  const high = await (await json(`/api/tickets?priority=${encodeURIComponent('高')}`)).json();
  assert.equal(high.total, 1);
  assert.equal(high.items[0].priority, '高');

  const combo = await (
    await json(
      `/api/tickets?priority=${encodeURIComponent('高')}&status=${encodeURIComponent('已解决')}`,
    )
  ).json();
  assert.equal(combo.total, 0);
  assert.deepEqual(combo.items, []);
});

test('A2 分页：pageSize=100 通过、101/0 与 page=0 → 400，超末页 → 200 空列表', async () => {
  await clearTickets();
  for (let i = 0; i < 5; i += 1) await createTicket({ title: `T${i}`, description: 'd' });

  assert.equal((await json('/api/tickets?pageSize=100')).status, 200);

  const tooBig = await json('/api/tickets?pageSize=101');
  assert.equal(tooBig.status, 400);
  assert.equal((await tooBig.json()).field, 'pageSize');

  const zeroPage = await json('/api/tickets?page=0');
  assert.equal(zeroPage.status, 400);
  assert.equal((await zeroPage.json()).field, 'page');

  const zeroSize = await json('/api/tickets?pageSize=0');
  assert.equal(zeroSize.status, 400);
  assert.equal((await zeroSize.json()).field, 'pageSize');

  const beyond = await json('/api/tickets?page=999&pageSize=20');
  assert.equal(beyond.status, 200);
  const beyondBody = await beyond.json();
  assert.equal(beyondBody.total, 5);
  assert.deepEqual(beyondBody.items, []);
});

test('A4 详情：命中 200，不存在 404（无 SQL/堆栈），非法 id 400 field=id', async () => {
  await clearTickets();
  const { body } = await createTicket();

  const hit = await json(`/api/tickets/${body.id}`);
  assert.equal(hit.status, 200);
  assert.equal((await hit.json()).id, body.id);

  const missing = await json('/api/tickets/999999999');
  assert.equal(missing.status, 404);
  const missingBody = await missing.json();
  assert.equal(missingBody.code, 'NOT_FOUND');
  const missingText = JSON.stringify(missingBody);
  assert.ok(!/SELECT|tickets`|stack|ER_/i.test(missingText), '404 不得暴露 SQL/堆栈');

  const bad = await json('/api/tickets/abc');
  assert.equal(bad.status, 400);
  assert.equal((await bad.json()).field, 'id');
});

test('A5 非法流转：待处理→已解决 409 且数据库状态不变', async () => {
  await clearTickets();
  const { body } = await createTicket();

  const res = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '已解决' }),
  });
  assert.equal(res.status, 409);
  const err = await res.json();
  assert.equal(err.code, 'INVALID_TRANSITION');
  assert.equal(err.message, '不能从「待处理」直接变更到「已解决」，只允许前进一级');

  const [rows] = await pool.query('SELECT status FROM tickets WHERE id = ?', [body.id]);
  assert.equal(rows[0].status, '待处理');
});

test('A5 合法流转：待处理→处理中 200 且返回完整对象；同状态再提交 409 SAME_STATUS', async () => {
  await clearTickets();
  const { body } = await createTicket();

  const ok = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  assert.equal(ok.status, 200);
  const updated = await ok.json();
  assert.equal(updated.status, '处理中');
  assert.equal(updated.id, body.id);
  assert.equal(updated.createdAt, body.createdAt, 'createdAt 不应变化');
  assert.equal(updated.title, body.title);

  const again = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  assert.equal(again.status, 409);
  const same = await again.json();
  assert.equal(same.code, 'SAME_STATUS');
  assert.equal(same.message, '工单当前已是「处理中」，无需重复变更');
});

test('A5 终态：已解决 → 任意目标 409 且文案固定', async () => {
  await clearTickets();
  const { body } = await createTicket();
  for (const target of ['处理中', '已解决']) {
    await json(`/api/tickets/${body.id}/transition`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status: target }),
    });
  }
  const res = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  assert.equal(res.status, 409);
  const err = await res.json();
  assert.equal(err.code, 'INVALID_TRANSITION');
  assert.equal(err.message, '工单已解决，不能再变更状态');
});

test('A5 回退：处理中→待处理 409 且文案区分「回退」与「跳级」', async () => {
  await clearTickets();
  const { body } = await createTicket();
  await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  const res = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '待处理' }),
  });
  assert.equal(res.status, 409);
  assert.equal((await res.json()).message, '不能从「处理中」变更到「待处理」，只允许前进一级');
});

test('A5 流转：非法 status 值 400；不存在 id 404', async () => {
  await clearTickets();
  const { body } = await createTicket();

  const bad = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: 'in_progress' }),
  });
  assert.equal(bad.status, 400);
  assert.equal((await bad.json()).field, 'status');

  const missing = await json('/api/tickets/999999999/transition', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  assert.equal(missing.status, 404);
});

test('A6 PATCH 与 A5 等价：交替调用同一 id，状态连续推进', async () => {
  await clearTickets();
  const { body } = await createTicket();

  const first = await json(`/api/tickets/${body.id}/transition`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  assert.equal(first.status, 200);

  const second = await json(`/api/tickets/${body.id}/status`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '已解决' }),
  });
  assert.equal(second.status, 200);
  const secondBody = await second.json();
  assert.equal(secondBody.status, '已解决');
  assert.equal(secondBody.id, body.id);

  const [rows] = await pool.query('SELECT status FROM tickets WHERE id = ?', [body.id]);
  assert.equal(rows[0].status, '已解决');
});

test('并发：同一待处理工单 10 个并发流转，恰好 1 个 200，其余 409', async () => {
  await clearTickets();
  const { body } = await createTicket();
  const results = await Promise.all(
    Array.from({ length: 10 }, () =>
      json(`/api/tickets/${body.id}/transition`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: '处理中' }),
      }).then((r) => r.status),
    ),
  );
  assert.equal(results.filter((s) => s === 200).length, 1);
  assert.equal(results.filter((s) => s === 409).length, 9);
});

test('B12 参数化：注入串按普通文本入库并原样读回', async () => {
  await clearTickets();
  const payload = "'; DROP TABLE tickets; --";
  const { res, body } = await createTicket({ title: payload });
  assert.equal(res.status, 201);
  assert.equal(body.title, payload);
  const [rows] = await pool.query('SELECT COUNT(*) AS c FROM tickets');
  assert.equal(Number(rows[0].c), 1, '表必须仍然存在');
});

test('A7 CORS：白名单 Origin 回显，非白名单不回显，无 Origin 也 204', async () => {
  const allowed = await json('/api/tickets', {
    method: 'OPTIONS',
    headers: {
      Origin: 'http://localhost:5173',
      'Access-Control-Request-Method': 'POST',
    },
  });
  assert.equal(allowed.status, 204);
  assert.equal(allowed.headers.get('access-control-allow-origin'), 'http://localhost:5173');
  assert.equal(allowed.headers.get('access-control-allow-methods'), 'GET,POST,PATCH,OPTIONS');
  assert.equal(allowed.headers.get('access-control-allow-headers'), 'Content-Type');
  assert.equal(allowed.headers.get('access-control-max-age'), '600');
  assert.match(allowed.headers.get('vary') || '', /Origin/);

  const denied = await json('/api/tickets', {
    method: 'OPTIONS',
    headers: { Origin: 'http://evil.example' },
  });
  assert.equal(denied.status, 204);
  assert.equal(denied.headers.get('access-control-allow-origin'), null);

  const noOrigin = await json('/api/tickets', { method: 'OPTIONS' });
  assert.equal(noOrigin.status, 204);
});

test('未知 /api 路径 → JSON 404；已定义路径用未定义方法 → 405 JSON', async () => {
  const unknown = await json('/api/nope');
  assert.equal(unknown.status, 404);
  assert.equal((await unknown.json()).code, 'NOT_FOUND');

  const wrongMethod = await json('/api/tickets/1', { method: 'DELETE' });
  assert.equal(wrongMethod.status, 405);
  const body = await wrongMethod.json();
  assert.equal(body.code, 'METHOD_NOT_ALLOWED');
});
