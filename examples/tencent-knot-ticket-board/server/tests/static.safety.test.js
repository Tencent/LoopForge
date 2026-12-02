// 回归测试（评审 r1 / r2 / r4）：
//   r1 静态根约束：root 同前缀兄弟目录不得被读取（GET /..%2froot-secret.txt 必须 404）
//   r2 畸形百分号编码：/%E0%A4%A、/%zz、含 NUL 的路径不得返回 5xx
//   r4 条件更新命中 0 行：必须按最新状态重新分类 code/message，不能一律 SAME_STATUS
//
// 不依赖数据库：repo 用内存桩；静态中间件用临时目录。
// 运行：npm test（与其它测试文件共用 --test-concurrency=1）
import test, { after, before } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createApp } from '../src/app.js';

let server;
let base;
let tmpRoot;

before(async () => {
  // 临时根：root/（站点根）与 root-secret.txt / root-secret/（同前缀兄弟目录）
  const sandbox = fs.mkdtempSync(path.join(os.tmpdir(), 'knot-static-'));
  tmpRoot = path.join(sandbox, 'root');
  fs.mkdirSync(tmpRoot, { recursive: true });
  fs.writeFileSync(path.join(tmpRoot, 'index.html'), '<!doctype html><title>ROOT_INDEX</title>');
  fs.writeFileSync(path.join(tmpRoot, 'app.js'), 'console.log("ROOT_ASSET")');
  fs.writeFileSync(path.join(sandbox, 'root-secret.txt'), 'SECRET');
  fs.mkdirSync(path.join(sandbox, 'root-secret'));
  fs.writeFileSync(path.join(sandbox, 'root-secret', 'secret.txt'), 'INNER');

  const stubRepo = {
    list: async () => ({ total: 0, items: [] }),
    findById: async () => null,
    create: async (input) => ({ id: 1, ...input }),
    transition: async () => 0,
  };
  const app = createApp({ repo: stubRepo, staticDir: tmpRoot });
  await new Promise((resolve) => {
    server = app.listen(0, '127.0.0.1', resolve);
  });
  base = `http://127.0.0.1:${server.address().port}`;
});

after(async () => {
  if (server) await new Promise((resolve) => server.close(resolve));
  if (tmpRoot) fs.rmSync(path.dirname(tmpRoot), { recursive: true, force: true });
});

test('r1 静态根约束：同前缀兄弟目录不可读（编码穿越 → 404）', async () => {
  for (const probe of ['/..%2froot-secret.txt', '/..%2froot-secret%2fsecret.txt']) {
    const res = await fetch(`${base}${probe}`);
    const body = await res.text();
    assert.equal(res.status, 404, `${probe} 期望 404，实际 ${res.status}`);
    assert.ok(!body.includes('SECRET') && !body.includes('INNER'), `${probe} 泄漏根外文件内容`);
  }
  // 对照：站点根内文件仍可正常读取，SPA 回退仍生效
  const index = await fetch(`${base}/`);
  assert.equal(index.status, 200);
  assert.match(await index.text(), /ROOT_INDEX/);
  const asset = await fetch(`${base}/app.js`);
  assert.equal(asset.status, 200);
  assert.match(await asset.text(), /ROOT_ASSET/);
});

test('r2 畸形百分号编码 → 400（不得 5xx，且不回显堆栈/SQL）', async () => {
  for (const probe of ['/%E0%A4%A', '/%zz', '/api/tickets/%', '/%00index.html']) {
    const res = await fetch(`${base}${probe}`);
    const body = await res.text();
    assert.ok(res.status >= 400 && res.status < 500, `${probe} 期望 4xx，实际 ${res.status}`);
    assert.ok(!/\bselect\b|\binsert\b|at\s+\w+\s+\(|node_modules/i.test(body), `${probe} 响应疑似泄漏内部信息`);
  }
});

test('r4 条件更新命中 0 行：最新状态已解决 → 409 INVALID_TRANSITION（终态文案）', async () => {
  let calls = 0;
  const repo = {
    // 第一次读到「待处理」（通过前置判定），条件更新失败后第二次读到「已解决」
    findById: async () => {
      calls += 1;
      return calls === 1
        ? { id: 7, title: 't', description: 'd', priority: '中', status: '待处理', submitter: 's' }
        : { id: 7, title: 't', description: 'd', priority: '中', status: '已解决', submitter: 's' };
    },
    transition: async () => 0,
  };
  const app = createApp({ repo });
  const local = await new Promise((resolve) => {
    const s = app.listen(0, '127.0.0.1', () => resolve(s));
  });
  const url = `http://127.0.0.1:${local.address().port}/api/tickets/7/transition`;
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  const body = await res.json();
  await new Promise((resolve) => local.close(resolve));
  assert.equal(res.status, 409);
  assert.equal(body.code, 'INVALID_TRANSITION');
  assert.equal(body.message, '工单已解决，不能再变更状态');
});

test('r4 条件更新命中 0 行：最新状态已是目标态 → 409 SAME_STATUS', async () => {
  let calls = 0;
  const repo = {
    findById: async () => {
      calls += 1;
      const status = calls === 1 ? '待处理' : '处理中';
      return { id: 8, title: 't', description: 'd', priority: '中', status, submitter: 's' };
    },
    transition: async () => 0,
  };
  const app = createApp({ repo });
  const local = await new Promise((resolve) => {
    const s = app.listen(0, '127.0.0.1', () => resolve(s));
  });
  const url = `http://127.0.0.1:${local.address().port}/api/tickets/8/transition`;
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status: '处理中' }),
  });
  const body = await res.json();
  await new Promise((resolve) => local.close(resolve));
  assert.equal(res.status, 409);
  assert.equal(body.code, 'SAME_STATUS');
  assert.match(body.message, /处理中/);
});
