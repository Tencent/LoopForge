'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const request = require('supertest');

const { loadConfig } = require('../src/config');
const db = require('../src/db');
const { createApp } = require('../src/app');

// 使用独立测试库；每次运行前 bootstrap，每个用例前清空 tickets，保证可重复。
const config = loadConfig({
  DB_HOST: process.env.DB_HOST || '127.0.0.1',
  DB_PORT: process.env.DB_PORT || '3307',
  DB_USER: process.env.DB_USER || 'ticket',
  DB_PASSWORD: process.env.DB_PASSWORD,
  DB_NAME: process.env.DB_NAME || 'ticket_board_test',
  DB_CONNECTION_LIMIT: '10',
  CORS_ALLOWED_ORIGIN: process.env.CORS_ALLOWED_ORIGIN || 'http://localhost:5173',
});

let app;

test.before(async () => {
  assert.ok(config.db.name.endsWith('_test') && config.db.password, 'Use a disposable *_test database and set DB_PASSWORD');
  db.createPool(config.db);
  await db.bootstrap();
  app = createApp(config);
});

test.beforeEach(async () => {
  await db.getPool().execute('DELETE FROM tickets');
});

test.after(async () => {
  const pool = db.getPool();
  if (pool) await pool.end();
});

async function createTicket(overrides = {}) {
  const body = {
    title: '默认标题',
    description: '默认描述',
    submitter: '客服小明',
    ...overrides,
  };
  const res = await request(app).post('/api/tickets').send(body);
  assert.equal(res.status, 201, JSON.stringify(res.body));
  return res.body;
}

// ===== 四类必测 =====

// 创建：AC-1 / AC-2
test('AC-1 创建成功：201 且含 id 与 createdAt', async () => {
  const res = await request(app).post('/api/tickets').send({
    title: '登录页无法提交',
    description: '点击提交后无响应，控制台报 500',
    priority: '高',
    submitter: '客服小李',
  });
  assert.equal(res.status, 201);
  assert.equal(typeof res.body.id, 'number');
  assert.ok(res.body.id > 0);
  assert.match(res.body.createdAt, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/);
});

test('AC-2 空标题：400 且 field=title', async () => {
  const res = await request(app).post('/api/tickets').send({
    title: '',
    description: 'x',
    submitter: '客服',
  });
  assert.equal(res.status, 400);
  assert.equal(res.body.code, 'VALIDATION_ERROR');
  assert.equal(res.body.field, 'title');
});

// 列表筛选：AC-3
test('AC-3 列表按状态筛选、倒序、含 total/items', async () => {
  await createTicket({ title: '待处理A', status: '待处理' });
  await createTicket({ title: '待处理B' });
  // 将一条推进到处理中
  const all = await request(app).get('/api/tickets').query({ pageSize: 100 });
  const firstId = all.body.items[all.body.items.length - 1].id; // 最早一条
  await request(app).patch(`/api/tickets/${firstId}/status`).send({ status: '处理中' });

  const res = await request(app)
    .get('/api/tickets')
    .query({ status: '待处理', page: 1, pageSize: 20 });
  assert.equal(res.status, 200);
  assert.equal(res.body.total, 1);
  assert.equal(res.body.items.length, 1);
  assert.equal(res.body.items[0].status, '待处理');
  assert.equal(res.body.items[0].title, '待处理B');
  assert.equal(res.body.page, 1);
  assert.equal(res.body.pageSize, 20);
  // 倒序：id 大的在前
  assert.ok(res.body.items[0].id > firstId);
});

// 非法状态流转：AC-6
test('AC-6 待处理→已解决：409', async () => {
  const t = await createTicket();
  const res = await request(app)
    .patch(`/api/tickets/${t.id}/status`)
    .send({ status: '已解决' });
  assert.equal(res.status, 409);
  assert.equal(res.body.code, 'ILLEGAL_TRANSITION');
});

// 404：AC-5
test('AC-5 详情不存在：404', async () => {
  const res = await request(app).get('/api/tickets/999999');
  assert.equal(res.status, 404);
  assert.equal(res.body.code, 'NOT_FOUND');
});

// ===== 额外 AC =====

test('AC-4 详情命中：200 且字段完整', async () => {
  const t = await createTicket({ title: '详情测试', priority: '低' });
  const res = await request(app).get(`/api/tickets/${t.id}`);
  assert.equal(res.status, 200);
  assert.equal(res.body.id, t.id);
  assert.equal(res.body.title, '详情测试');
  assert.equal(res.body.priority, '低');
  assert.equal(res.body.status, '待处理');
});

test('AC-7 合法流转 待处理→处理中：200 且详情已更新', async () => {
  const t = await createTicket();
  const res = await request(app)
    .patch(`/api/tickets/${t.id}/status`)
    .send({ status: '处理中' });
  assert.equal(res.status, 200);
  assert.equal(res.body.status, '处理中');
  const detail = await request(app).get(`/api/tickets/${t.id}`);
  assert.equal(detail.body.status, '处理中');
});

test('AC-8 健康检查：200 且 body 精确 {"status":"ok"}', async () => {
  const res = await request(app).get('/api/health');
  assert.equal(res.status, 200);
  assert.deepEqual(res.body, { status: 'ok' });
});

test('AC-11 优先级筛选：items 全为高且 total 一致', async () => {
  await createTicket({ title: '高1', priority: '高' });
  await createTicket({ title: '高2', priority: '高' });
  await createTicket({ title: '低1', priority: '低' });
  const res = await request(app).get('/api/tickets').query({ priority: '高' });
  assert.equal(res.status, 200);
  assert.equal(res.body.total, 2);
  assert.equal(res.body.items.length, 2);
  assert.ok(res.body.items.every((i) => i.priority === '高'));
});

test('AC-12 不传 priority：详情为 中', async () => {
  const t = await createTicket();
  const detail = await request(app).get(`/api/tickets/${t.id}`);
  assert.equal(detail.body.priority, '中');
});

// 校验与边界（V-1 / V-2 / V-3 / V-6）
test('V-1 非法查询参数：pageSize=101 / status=已关闭 → 400', async () => {
  const a = await request(app).get('/api/tickets').query({ pageSize: 101 });
  assert.equal(a.status, 400);
  assert.equal(a.body.field, 'pageSize');
  const b = await request(app).get('/api/tickets').query({ status: '已关闭' });
  assert.equal(b.status, 400);
  assert.equal(b.body.field, 'status');
});

test('V-2 tie-break：同秒多条分页无交集且并集完整', async () => {
  await createTicket({ title: 'p1' });
  await createTicket({ title: 'p2' });
  await createTicket({ title: 'p3' });
  const p1 = await request(app).get('/api/tickets').query({ page: 1, pageSize: 2 });
  const p2 = await request(app).get('/api/tickets').query({ page: 2, pageSize: 2 });
  assert.equal(p1.status, 200);
  assert.equal(p2.status, 200);
  const ids1 = p1.body.items.map((i) => i.id);
  const ids2 = p2.body.items.map((i) => i.id);
  assert.equal(ids1.length, 2);
  assert.equal(ids2.length, 1);
  const set = new Set([...ids1, ...ids2]);
  assert.equal(set.size, 3);
});

test('V-3 CORS 预检：204 且带 Access-Control-Allow-Origin', async () => {
  const res = await request(app)
    .options('/api/tickets')
    .set('Origin', 'http://localhost:5173')
    .set('Access-Control-Request-Method', 'POST');
  assert.equal(res.status, 204);
  assert.equal(res.headers['access-control-allow-origin'], 'http://localhost:5173');
  assert.match(res.headers['access-control-allow-methods'], /PATCH/);
});

test('V-3b 非白名单来源：不返回 ACAO', async () => {
  const res = await request(app)
    .options('/api/tickets')
    .set('Origin', 'http://evil.example')
    .set('Access-Control-Request-Method', 'POST');
  assert.equal(res.status, 204);
  assert.equal(res.headers['access-control-allow-origin'], undefined);
});

test('V-6 安全参数化：注入串按字面入库，无数据外泄', async () => {
  const payload = "' OR 1=1 --";
  const t = await createTicket({ title: payload, submitter: '😀客服' });
  const detail = await request(app).get(`/api/tickets/${t.id}`);
  assert.equal(detail.body.title, payload);
  assert.equal(detail.body.submitter, '😀客服');
  const res = await request(app).get('/api/health');
  assert.equal(res.body.code, undefined); // 错误体不含 code 字段的异常
});

test('A5b /api/ready：200 {"status":"ready"}', async () => {
  const res = await request(app).get('/api/ready');
  assert.equal(res.status, 200);
  assert.deepEqual(res.body, { status: 'ready' });
});

test('终态不可再变更：已解决→处理中 → 409', async () => {
  const t = await createTicket();
  await request(app).patch(`/api/tickets/${t.id}/status`).send({ status: '处理中' });
  await request(app).patch(`/api/tickets/${t.id}/status`).send({ status: '已解决' });
  const res = await request(app)
    .patch(`/api/tickets/${t.id}/status`)
    .send({ status: '处理中' });
  assert.equal(res.status, 409);
});

test('连接池排满时在限定时间内返回 503，释放连接后恢复', async () => {
  const pool = db.getPool();
  const held = await Promise.all(Array.from({ length: config.db.connectionLimit }, () => pool.getConnection()));
  try {
    await request(app).get('/api/ready').timeout(4500).expect(503);
  } finally {
    for (const connection of held) connection.release();
  }
  await request(app).get('/api/ready').expect(200);
});

test('分页超过总数时仍返回正确 total 和空数组', async () => {
  await createTicket();
  const result = await request(app).get('/api/tickets').query({page: 1000000, pageSize: 100}).expect(200);
  assert.equal(result.body.total, 1);
  assert.deepEqual(result.body.items, []);
});
