// Compose preview environments on a deployment without a preview host: the
// read endpoints answer with empty lists, the preview host setting never
// returns its secret, a runner's own preview config says it is not the host,
// and a platform administrator can set, rotate and clear the preview host on
// a throwaway runner (only when the deployment has none configured).
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { api, get, put, post, list, track, cleanup, ensureProject, tokenOwner } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';
import { createWorkflow, script, startRun } from '../lib/fixtures.mjs';

const P = cfg.projectId;
let me;
before(async () => {
  await ensureProject();
  me = await tokenOwner();
});
after(cleanup);

const emptyEnvList = data => {
  assert.ok(Array.isArray(data.items), `items missing: ${JSON.stringify(data).slice(0, 200)}`);
  assert.equal(typeof data.enabled, 'boolean');
  assert.ok(data.adminUser);
  return data.items;
};

test('preview host setting is readable and never carries the secret', async () => {
  const host = await get('/api/preview-host');
  assert.equal(typeof host.secretSet, 'boolean');
  assert.ok(host.minRunnerVersion);
  assert.ok(!('secret' in host), 'GET /api/preview-host returned a secret field');
  if (!host.enabled) assert.ok(host.problem, 'a disabled preview host explains why');
});

test('run, requirement and conversation preview environment lists', async () => {
  const wf = await createWorkflow('preview-envs-list', [script('hello', 'echo preview-envs-list')]);
  const run = await startRun(wf, 'e2e 预览环境列表');
  assert.deepEqual(emptyEnvList(await get(`/api/runs/${run.id}/preview-envs`)), []);

  const issue = await post('/api/issues', { projectId: P, title: `E2E 预览环境 ${cfg.runTag}`, description: 'e2e' });
  track(`issue ${issue.id}`, async () => {
    const res = await api('DELETE', `/api/issues/${issue.id}?force=true`, undefined, { expect: [204, 400, 404, 409], raw: true });
    if (res.status === 400 || res.status === 409) await post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 400, 404, 409] });
  });
  assert.deepEqual(emptyEnvList(await get(`/api/issues/${issue.id}/preview-envs`)), []);

  const sessionId = uid('preview-conv');
  await put(`/api/assistant/sessions/${sessionId}`, { title: 'E2E 预览会话', projectId: P, messages: [{ role: 'user', content: '预览' }] });
  track(`assistant session ${sessionId}`, () => api('DELETE', `/api/assistant/sessions/${sessionId}`, undefined, { expect: [200, 204, 404] }));
  const envs = await get(`/api/assistant/sessions/${sessionId}/preview-envs`);
  assert.deepEqual(emptyEnvList(envs), []);
  assert.doesNotMatch(JSON.stringify(envs), /adminPassword":"[^"]/);
});

test('runner preview config, and the admin preview host lifecycle on a throwaway runner', async () => {
  const host = await get('/api/preview-host');
  const code = await post('/api/runners/bind-codes', {});
  const reg = await api('POST', '/runners/register', {
    name: uid('preview-runner'), os: 'linux', arch: 'amd64', version: host.minRunnerVersion, maxConcurrency: 1, runtimes: [],
  }, { auth: false, headers: { 'X-Bootstrap-Token': code.code } });
  assert.ok(reg.runnerId && reg.sessionToken, `register: ${JSON.stringify(reg).slice(0, 200)}`);
  const runner = { token: reg.sessionToken };
  track(`runner ${reg.runnerId}`, () => api('POST', '/runners/deregister', {}, { ...runner, expect: [200, 401] }));

  const self = await get('/runners/self/preview-config', runner);
  assert.equal(self.previewHost, false);
  assert.ok(!self.secret, 'a runner that is not the preview host got a secret');

  if (!me.isPlatformAdmin || !host.canManage || host.runnerId) {
    console.log(`# preview host writes skipped (admin=${me.isPlatformAdmin}, canManage=${host.canManage}, configured=${!!host.runnerId})`);
    return;
  }
  const path = `/api/runners/${reg.runnerId}/preview-host`;
  track(`preview host ${reg.runnerId}`, () => api('DELETE', path, undefined, { expect: [200, 409] }));
  const set = await put(path, { baseUrl: 'http://{id}.192-0-2-10.sslip.io:8088' });
  assert.equal(set.runnerId, reg.runnerId);
  assert.equal(set.source, 'settings');
  assert.equal(set.secretSet, true);
  assert.ok(!('secret' in set));
  const chosen = await get('/runners/self/preview-config', runner);
  assert.equal(chosen.previewHost, true);
  assert.ok(chosen.secret?.length >= 32);
  assert.equal(chosen.version, set.version);

  const rotated = await post(`${path}/rotate-secret`, {});
  assert.equal(rotated.version, set.version + 1);
  assert.equal((await get('/runners/self/preview-config', runner)).grace, true);
  const revoked = await post(`${path}/rotate-secret?immediate=1`, {});
  assert.equal(revoked.version, rotated.version + 1);
  const afterRevoke = await get('/runners/self/preview-config', runner);
  assert.equal(afterRevoke.grace, false);
  assert.notEqual(afterRevoke.secret, chosen.secret);

  const cleared = await api('DELETE', path);
  assert.ok(!cleared.runnerId);
  assert.equal((await get('/runners/self/preview-config', runner)).previewHost, false);
});
