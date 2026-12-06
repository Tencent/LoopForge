import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// boot() reaches /api/bootstrap only after auth settles; a failure there
// renders bootFailureHTML into <body>. Only a 503 (server-side DB outage)
// or a request that never reached the server is "service temporarily
// unavailable" — any other bootstrap failure keeps its own status and
// message under a generic startup title. Review repro of 2026-12-05: a 403
// with an empty message rendered the service-unavailable copy.
test('bootstrap failures render by status: 503 unavailable, others startup failure', async (t) => {
  const app = await loadApp({ routes: [
    { method: 'GET', path: '/api/bootstrap', body: { error: '' }, status: 403 },
  ] });
  t.after(app.close);
  // start.js already ran boot() while loading; its catch rendered the notice.
  const forbidden = app.document.body.innerHTML;
  assert.ok(forbidden.includes('启动失败'), `title: ${forbidden.slice(0, 160)}`);
  assert.ok(forbidden.includes('HTTP 403'), `message: ${forbidden.slice(0, 160)}`);
  assert.ok(!forbidden.includes('服务暂时不可用'), `must not claim the service is down: ${forbidden.slice(0, 160)}`);
  assert.ok(forbidden.includes('重新加载'));
});

test('a 503 bootstrap outage keeps the service-unavailable copy and message', async (t) => {
  const app = await loadApp({ routes: [
    { method: 'GET', path: '/api/bootstrap', body: { error: '服务暂时不可用，无法连接数据库，请稍后重试' }, status: 503 },
  ] });
  t.after(app.close);
  const outage = app.document.body.innerHTML;
  assert.ok(outage.includes('服务暂时不可用'), `title: ${outage.slice(0, 160)}`);
  assert.ok(outage.includes('无法连接数据库'), `server message: ${outage.slice(0, 200)}`);
});

test('a bootstrap request that never reaches the server stays an availability notice', async (t) => {
  const app = await loadApp({ routes: [
    { method: 'GET', path: '/api/bootstrap', body: () => { throw new Error('network is down'); } },
  ] });
  t.after(app.close);
  const offline = app.document.body.innerHTML;
  assert.ok(offline.includes('服务暂时不可用'), `title: ${offline.slice(0, 160)}`);
  assert.ok(offline.includes('无法连接到服务，请稍后重试。'), `fallback message: ${offline.slice(0, 160)}`);
});
