// Knowledge center (read + review queue, never written back), collaboration
// rooms, scheduled jobs, assistant tasks, runners, the platform MCP endpoint
// and user endpoints.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { createHash, generateKeyPairSync } from 'node:crypto';
import { api, get, post, put, del, list, track, cleanup, ensureProject, waitFor, waitRun, tokenOwner, tokenBSkip, asB } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';
import { createWorkflow, createRepository, repoSkip, script, trackRun } from '../lib/fixtures.mjs';

const P = cfg.projectId;
before(ensureProject);
after(cleanup);

// Room creation has no repository input; it inherits the project default.
// Share a temporary default with the scheduled dispatch case and restore it
// before the fixture repository is deleted.
let dispatchRepositoryId;
async function ensureDispatchDefault() {
  if (dispatchRepositoryId) return dispatchRepositoryId;
  const project = await get(`/api/projects/${P}`);
  const repositoryId = await createRepository('platform-dispatch-repo');
  track(`default repository for ${P}`, async () => {
    const current = await get(`/api/projects/${P}`);
    if (current.defaultRepositoryId === repositoryId) {
      await put('/api/projects', { ...current, defaultRepositoryId: project.defaultRepositoryId || '' });
    }
  });
  await put('/api/projects', { ...project, defaultRepositoryId: repositoryId });
  dispatchRepositoryId = repositoryId;
  return repositoryId;
}

test('knowledge: search and fetch a cited document', async t => {
  const settings = await get('/api/knowledge/settings');
  if (!settings.enabled || !settings.ready) return t.skip('knowledge base not configured on this deployment');
  assert.equal(settings.writeEnabled, false, 'e2e refuses to run while KB write-back is enabled');
  const sources = list(await get(`/api/knowledge/sources?projectId=${P}`));
  assert.ok(sources.length > 0, 'no knowledge sources visible');
  const result = await post('/api/knowledge/search', { query: '部署', projectId: P }, { timeoutMs: 90_000 });
  const hits = list(result.result?.results ?? result.results);
  assert.ok(hits.length > 0, `search returned nothing: ${JSON.stringify(result).slice(0, 300)}`);
  const hit = hits[0];
  assert.ok(hit.source && hit.path, `hit lacks a citation: ${JSON.stringify(hit).slice(0, 200)}`);
  const doc = await get(`/api/knowledge/document?projectId=${P}&source=${encodeURIComponent(hit.source)}&path=${encodeURIComponent(hit.path)}&start=${hit.start_line || 1}&end=${hit.end_line || 40}`, { timeoutMs: 60_000 });
  assert.ok(JSON.stringify(doc).length > 50, 'document fetch returned no content');
  await api('POST', '/api/knowledge/search', { query: '', projectId: P }, { expect: [400, 200] });
});

test('knowledge: review queue create, edit, reject, delete (no write-back)', async () => {
  const item = await post('/api/knowledge/submissions', {
    projectId: P, title: `E2E 知识条目 ${cfg.runTag}`, content: '---\ntitle: e2e\n---\n自动化测试条目，会被驳回并删除。',
  });
  assert.ok(item.id);
  track(`knowledge submission ${item.id}`, () => del(`/api/knowledge/submissions/${item.id}`));
  assert.equal((await get(`/api/knowledge/submissions/${item.id}`)).id, item.id);
  const edited = await put(`/api/knowledge/submissions/${item.id}`, { title: 'E2E 已编辑', content: '改过的内容' });
  assert.equal(edited.title, 'E2E 已编辑');
  const pending = list(await get(`/api/knowledge/submissions?projectId=${P}`));
  assert.ok(pending.some(s => s.id === item.id));
  const settings = await get('/api/knowledge/settings');
  if (!settings.writeEnabled) {
    // Publishing is the write-back path; with writes disabled it must refuse
    // (503 when no knowledge base is connected at all, e.g. local.sh).
    const connected = settings.enabled && settings.ready;
    await api('POST', `/api/knowledge/submissions/${item.id}/publish`, {}, { expect: connected ? [400, 403, 409] : [503] });
  }
  const rejected = await post(`/api/knowledge/submissions/${item.id}/reject`, { reviewNote: 'e2e 驳回' });
  assert.equal(rejected.status, 'rejected');
  await del(`/api/knowledge/submissions/${item.id}`, { expect: [200, 204] });
  await api('GET', `/api/knowledge/submissions/${item.id}`, undefined, { expect: [404, 400] });
});

test('knowledge: usage and candidates answer for the project', async () => {
  assert.ok(await get(`/api/knowledge/usage?projectId=${P}`));
  assert.ok(await get(`/api/knowledge/candidates?projectId=${P}`));
});

test('knowledge: personal connector CRUD, secret masking, isolation and check', async () => {
  const me = await tokenOwner();
  await api('POST', '/api/knowledge/connectors', { name: '', type: 'mcp', endpoint: 'http://127.0.0.1:1/mcp' }, { expect: 400 });
  await api('POST', '/api/knowledge/connectors', { name: uid('kb-bad'), type: 'no-such-type', endpoint: 'http://127.0.0.1:1/mcp' }, { expect: 400 });

  const secret = `e2e-secret-${cfg.runTag}`;
  const createdRes = await api('POST', '/api/knowledge/connectors', {
    name: `E2E 知识连接器 ${cfg.runTag}`,
    type: 'mcp',
    endpoint: 'http://127.0.0.1:1/mcp',
    token: secret,
    config: { timeoutSec: 3 },
  }, { expect: 201, raw: true });
  const conn = createdRes.data;
  assert.ok(conn.id);
  track(`knowledge connector ${conn.id}`, () => del(`/api/knowledge/connectors/${conn.id}`));
  assert.equal(conn.ownerUserId, me.id);
  assert.equal(conn.secretConfigured, true);
  assert.ok(!createdRes.text.includes(secret), 'connector response must never echo the secret');

  const fetched = await api('GET', `/api/knowledge/connectors/${conn.id}`, undefined, { raw: true });
  assert.equal(fetched.data.id, conn.id);
  assert.ok(!fetched.text.includes(secret), 'connector detail must never echo the secret');
  assert.ok(list(await get('/api/knowledge/connectors')).some(c => c.id === conn.id));
  assert.ok(list(await get('/api/knowledge/reference-options')).some(c => c.id === conn.id));

  if (cfg.tokenB) {
    assert.ok(!list(await get('/api/knowledge/connectors', asB())).some(c => c.id === conn.id), 'another user must not list private connectors');
    await api('GET', `/api/knowledge/connectors/${conn.id}`, undefined, asB({ expect: 404 }));
    await api('PUT', `/api/knowledge/connectors/${conn.id}`, { name: 'hijacked', type: 'mcp', endpoint: 'http://127.0.0.1:1/mcp' }, asB({ expect: 404 }));
    await api('DELETE', `/api/knowledge/connectors/${conn.id}`, undefined, asB({ expect: 404 }));
  }

  const updated = await put(`/api/knowledge/connectors/${conn.id}`, {
    name: `E2E 知识连接器（改） ${cfg.runTag}`,
    type: 'mcp',
    endpoint: 'http://127.0.0.1:1/mcp',
    config: { timeoutSec: 3 },
  });
  assert.equal(updated.name, `E2E 知识连接器（改） ${cfg.runTag}`);
  assert.equal(updated.secretConfigured, true, 'omitting secret on update must preserve stored credentials');

  const cleared = await put(`/api/knowledge/connectors/${conn.id}`, {
    name: updated.name,
    type: 'mcp',
    endpoint: 'http://127.0.0.1:1/mcp',
    clearSecret: true,
    config: { timeoutSec: 3 },
  });
  assert.equal(cleared.secretConfigured, false);

  const check = await post(`/api/knowledge/connectors/${conn.id}/check`, {});
  assert.equal(check.ok, false);
  assert.ok(check.error, 'unreachable check must report an error reason');

  const reset = await api('DELETE', `/api/knowledge/usage?connectorId=${encodeURIComponent(conn.id)}`, undefined, { expect: 200 });
  assert.equal(reset.ok, true);

  await del(`/api/knowledge/connectors/${conn.id}`, { expect: [200, 204] });
  await api('GET', `/api/knowledge/connectors/${conn.id}`, undefined, { expect: 404 });
});

test('rooms: create, message, and turn a message into a dispatched requirement', { skip: repoSkip, timeout: 300_000 }, async () => {
  const repositoryId = await ensureDispatchDefault();
  await api('GET', '/api/rooms', undefined, { expect: 400 });
  await api('POST', '/api/rooms', { projectId: P }, { expect: 400 });
  // Rooms have no delete endpoint; reuse one fixed room across runs.
  const rooms = list(await get(`/api/rooms?projectId=${P}`));
  const room = rooms.find(r => r.name === 'E2E 自动化') || await post('/api/rooms', { projectId: P, name: 'E2E 自动化' });
  assert.ok(room.id);
  assert.equal((await get(`/api/rooms/${room.id}`)).id, room.id);

  const msg = await post(`/api/rooms/${room.id}/messages`, { body: `e2e 消息 ${cfg.runTag}` });
  assert.ok(msg.id);
  await api('POST', `/api/rooms/${room.id}/messages`, { body: '' }, { expect: 400 });
  const messages = list(await get(`/api/rooms/${room.id}/messages`));
  assert.ok(messages.some(m => m.id === msg.id));

  const wf = await createWorkflow('room-sop', [script('r', 'echo ROOM_RUN_OK')]);
  await api('POST', `/api/rooms/${room.id}/issues`, { title: 'x' }, { expect: 400 });
  const created = await post(`/api/rooms/${room.id}/issues`, { title: `E2E 群需求 ${cfg.runTag}`, description: '自动化测试', workflowId: wf });
  const issueId = created.issue?.id;
  assert.ok(issueId, `room issue not created: ${JSON.stringify(created).slice(0, 300)}`);
  track(`issue ${issueId}`, () => post(`/api/issues/${issueId}/close`, {}, { expect: [200, 404, 409] }));
  assert.ok(!created.dispatchError, `room dispatch failed: ${created.dispatchError}`);
  const runId = created.task?.runId || created.tasks?.[0]?.runId;
  assert.ok(runId, 'room dispatch started no run');
  trackRun(runId);
  const run = await waitRun(runId, r => r.status === 'succeeded', { label: 'room run succeeded' });
  assert.equal(run.repositories?.[0]?.repositoryId, repositoryId);
});

test('schedule job: a manual trigger dispatches todo requirements of the project', { skip: repoSkip, timeout: 300_000 }, async () => {
  const repositoryId = await ensureDispatchDefault();
  const wf = await createWorkflow('sched-sop', [script('s', 'echo SCHEDULED_OK')]);
  const issue = await post('/api/issues', { projectId: P, title: `E2E 定时触发 ${cfg.runTag}`, status: 'todo', workflowId: wf });
  track(`issue ${issue.id}`, () => post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 404, 409] }));

  const id = uid('job');
  track(`schedule job ${id}`, () => del(`/api/schedule-jobs/${id}`));
  await api('POST', '/api/schedule-jobs', { id: uid('job-bad'), name: 'bad', projectId: P, enabled: false, cron: 'not a cron' }, { expect: 400 });
  const job = await post('/api/schedule-jobs', { id, name: 'E2E 定时任务', projectId: P, enabled: false, workflowId: wf, useIssueWorkflow: true, issueStatuses: ['todo'], cron: '0 3 * * *' });
  assert.equal(job.enabled, false, 'e2e jobs must stay disabled');
  const saved = await put('/api/schedule-jobs', { ...job, name: 'E2E 定时任务（改）' });
  assert.equal(saved.name, 'E2E 定时任务（改）');
  assert.ok(list(await get('/api/schedule-jobs')).some(j => j.id === id));
  // The enable switch keeps the e2e job disabled.
  assert.equal((await post(`/api/schedule-jobs/${id}/enabled`, { enabled: false })).enabled, false);
  await api('POST', `/api/schedule-jobs/${id}/enabled`, {}, { expect: 400 });

  await post(`/api/schedule-jobs/${id}/run`, {});
  const runs = await waitFor('scheduled dispatch', async () => {
    const items = list(await get(`/api/issues/${issue.id}/runs`));
    return items.length ? items : null;
  }, { timeoutMs: 120_000 });
  trackRun(runs[0].id);
  const run = await waitRun(runs[0].id, r => r.status === 'succeeded', { label: 'scheduled run succeeded' });
  assert.equal(run.repositories?.[0]?.repositoryId, repositoryId);
  assert.ok(Array.isArray(list(await get(`/api/schedule-job-executions?projectId=${P}&jobId=${id}`))));
  const after = list(await get('/api/schedule-jobs')).find(j => j.id === id);
  assert.ok(['success', 'waiting', 'running'].includes(after.lastStatus), `job status ${after.lastStatus}: ${after.lastError || ''}`);
});

test('assistant task CRUD (disabled, never scheduled)', async () => {
  const task = await put('/api/assistant/tasks', { name: 'E2E 助手任务', prompt: '自动化测试，不要执行任何操作', projectId: P, enabled: false, cron: '0 4 * * *' });
  assert.ok(task.id);
  track(`assistant task ${task.id}`, () => del(`/api/assistant/tasks/${task.id}`));
  const tasks = list(await get(`/api/assistant/tasks?projectId=${P}`));
  assert.ok(tasks.some(t => t.id === task.id));
  const edited = await put('/api/assistant/tasks', { ...task, name: 'E2E 助手任务（改）' });
  assert.equal(edited.name, 'E2E 助手任务（改）');
  await del(`/api/assistant/tasks/${task.id}`, { expect: [200, 204] });
});

test('runners: list, default runner and bind code issuance', async () => {
  assert.ok(await get('/api/runners'));
  const def = await get('/api/runners/default');
  assert.ok('online' in def);
  const code = await post('/api/runners/bind-codes', {});
  assert.ok(code.code || code.bindCode || code.token, `no bind code: ${JSON.stringify(code)}`);
  const script = await api('GET', '/deploy/bind-cli.sh', undefined, { auth: false, raw: true });
  assert.match(script.text, /#!/);
});

async function mcp(method, params, id = 1) {
  const res = await api('POST', '/mcp', { jsonrpc: '2.0', id, method, params }, {
    headers: { Accept: 'application/json, text/event-stream' }, raw: true, expect: [200, 202],
  });
  const text = res.text;
  const json = text.trim().startsWith('{') ? JSON.parse(text) : JSON.parse((text.match(/^data: (.*)$/m) || [])[1] || '{}');
  if (json.error) throw new Error(`${method}: ${JSON.stringify(json.error)}`);
  return json.result;
}

test('platform MCP: initialize, list tools and call read-only tools', async () => {
  const init = await mcp('initialize', { protocolVersion: '2025-03-26', capabilities: {}, clientInfo: { name: 'agentflow-e2e', version: '1' } });
  assert.ok(init.serverInfo || init.capabilities);
  const tools = (await mcp('tools/list', {}, 2)).tools || [];
  const names = tools.map(t => t.name);
  for (const expected of ['projects_list', 'workflows_list', 'runs_get', 'issues_list']) {
    assert.ok(names.includes(expected), `MCP tool ${expected} missing`);
  }
  const projects = await mcp('tools/call', { name: 'projects_list', arguments: {} }, 3);
  assert.match(JSON.stringify(projects), new RegExp(P));
  const project = await mcp('tools/call', { name: 'projects_get', arguments: { path: { id: P } } }, 4);
  assert.ok(!project.isError, `projects_get failed: ${JSON.stringify(project).slice(0, 300)}`);
  assert.match(JSON.stringify(project), new RegExp(P));
  const missing = await mcp('tools/call', { name: 'projects_get', arguments: {} }, 5);
  assert.ok(missing.isError, 'a tool call missing required args must report isError');
});

test('users: list, detail and credential flags never leak secrets', async () => {
  const users = list(await get('/api/users'));
  const raw = JSON.stringify(users);
  assert.doesNotMatch(raw, /afp_[a-z0-9]{8,}/i);
  assert.doesNotMatch(raw, /"(gitToken|codeBuddyApiKey)":"[^"]+"/);
  const me = users.find(u => u.codeBuddyApiKeyConfigured) || users[0];
  // Per-user endpoints are write-only; reads go through the list.
  await api('GET', `/api/users/${me.id}`, undefined, { expect: 405 });
  await api('GET', `/api/users/${me.id}/credentials`, undefined, { expect: [404, 405] });
});

test('users: per-host Git access tokens are write-only and scoped to their owner', async () => {
  const me = await tokenOwner();
  const base = `/api/users/${me.id}/git-http-credentials`;
  const host = `${uid('git-host')}.example.com:8443`;
  const secret = uid('git-token');
  const before = list(await get(base));
  let id = '';
  try {
    const saved = list(await put(base, { host: `https://${host}/`, name: 'e2e host', platform: 'other', token: secret }));
    const cred = saved.find(c => c.host === host);
    assert.ok(cred, `saved credential not listed: ${JSON.stringify(saved).slice(0, 300)}`);
    id = cred.id;
    assert.equal(Object.hasOwn(cred, 'exposeToWorkspace'), false);
    assert.doesNotMatch(JSON.stringify(await get(base)), new RegExp(secret), 'the token is never returned');
    // Saving the same host again with a blank token keeps one row and its token.
    const replaced = list(await put(base, { id, host, name: 'e2e host renamed', platform: 'other', token: '' }));
    assert.equal(replaced.filter(c => c.host === host).length, 1);
    assert.equal(replaced.find(c => c.host === host).name, 'e2e host renamed');
    await api('PUT', base, { host: 'not a host/with path', name: 'bad', platform: 'other', token: 'x' }, { expect: 400 });
    await api('POST', `${base}/does-not-exist/verify`, {}, { expect: 404 });
    await api('GET', '/api/users/not-a-number/git-http-credentials', undefined, { expect: 400 });
    if (!tokenBSkip) {
      await api('GET', base, undefined, asB({ expect: 403 }));
      await api('DELETE', `${base}/${id}`, undefined, asB({ expect: 403 }));
    }
  } finally {
    if (id) {
      const after = list(await del(`${base}/${id}`, { expect: 200 }));
      assert.ok(!after.some(c => c.host === host), 'deleted credential is gone');
      assert.equal(after.length, before.length);
    }
  }
});

test('platform: saves and clears the external access address', async t => {
  const path = '/api/platform/public-url';
  const initial = await get(path, { expect: 200 });
  const address = 'https://loopforge-e2e.example.com:8443';
  t.after(async () => {
    const { stored } = await get(path, { expect: 200 });
    if (stored === initial.stored) return;
    if (initial.stored) await put(path, { value: initial.stored }, { expect: 200 });
    else await del(path, { expect: 200 });
  });

  const saved = await put(path, { value: `${address}/` }, { expect: 200 });
  assert.equal(saved.source, 'settings');
  assert.equal(saved.value, address);
  assert.equal(saved.stored, address);
  assert.equal(saved.envValue, initial.envValue);
  assert.ok(saved.updatedBy);

  await put(path, { value: 'https://loopforge-e2e.example.com:65536' }, { expect: 400 });
  assert.deepEqual(await get(path, { expect: 200 }), saved);

  const cleared = await del(path, { expect: 200 });
  assert.equal(cleared.source, initial.envValue ? 'env' : 'none');
  assert.equal(cleared.value, initial.envValue);
  assert.equal(cleared.stored, '');
  assert.equal(cleared.updatedBy, saved.updatedBy);
  assert.deepEqual(await get(path, { expect: 200 }), cleared);
});

function newSSHHostKey() {
  const algorithm = Buffer.from('ssh-ed25519');
  const { publicKey } = generateKeyPairSync('ed25519');
  const key = Buffer.from(publicKey.export({ format: 'jwk' }).x, 'base64url');
  const blob = Buffer.alloc(8 + algorithm.length + key.length);
  blob.writeUInt32BE(algorithm.length);
  algorithm.copy(blob, 4);
  blob.writeUInt32BE(key.length, 4 + algorithm.length);
  key.copy(blob, 8 + algorithm.length);
  return {
    publicKeys: `${algorithm.toString()} ${blob.toString('base64')}`,
    fingerprint: `SHA256:${createHash('sha256').update(blob).digest('base64').replace(/=+$/, '')}`,
  };
}

test('platform: Git SSH host trust previews, registers, rotates and removes a host', async () => {
  const base = '/api/platform/git-ssh-hosts';
  const host = `${uid('ssh-host')}.example.org:2222`;
  const path = `${base}/${encodeURIComponent(host)}`;
  const findHost = async () => (await get(base)).find(entry => entry.host === host);
  const revisionHeader = revision => ({ 'If-Match': JSON.stringify(revision) });

  const initial = newSSHHostKey();
  const input = { host: host.toUpperCase(), publicKeys: initial.publicKeys };
  const preview = await post(`${base}/preview`, input, { expect: 200 });
  assert.equal(preview.host, host);
  assert.deepEqual(preview.fingerprints, [initial.fingerprint]);
  assert.equal(await findHost(), undefined, 'preview must not register the host');

  track(`Git SSH host ${host}`, async () => {
    const entry = await findHost();
    if (entry) await del(path, { expect: 204, headers: revisionHeader(entry.revision) });
  });
  const created = await post(base, input, { expect: 201, raw: true });
  assert.ok(created.data.revision);
  assert.equal(created.headers.get('etag'), JSON.stringify(created.data.revision));
  assert.deepEqual(created.data.fingerprints, [initial.fingerprint]);
  assert.deepEqual(await findHost(), created.data);

  const replacement = newSSHHostKey();
  const rotated = await put(path, { publicKeys: replacement.publicKeys }, {
    expect: 200, headers: revisionHeader(created.data.revision),
  });
  assert.notEqual(rotated.revision, created.data.revision);
  assert.deepEqual(rotated.fingerprints, [replacement.fingerprint]);

  const stale = { expect: 412, headers: revisionHeader(created.data.revision) };
  assert.equal((await put(path, { publicKeys: initial.publicKeys }, stale)).code, 'ssh_host_trust_changed');
  assert.equal((await del(path, stale)).code, 'ssh_host_trust_changed');
  assert.deepEqual(await findHost(), rotated);

  await del(`${base}?host=${encodeURIComponent(host)}`, { expect: 204, headers: revisionHeader(rotated.revision) });
  assert.equal(await findHost(), undefined);
});

test('chat clarify and sync endpoints are reachable read-only', async () => {
  assert.ok(await get('/api/chat-clarify', { expect: [200, 400] }));
  const status = await get('/api/sync/status');
  assert.ok(status);
});

test('platform: Git HTTPS host authorizations are scoped and personal choices omit addresses', async () => {
  const base = '/api/platform/git-https-hosts';
  const host = `${uid('git-https-host')}.example.org:8443`;
  const path = `${base}/${encodeURIComponent(host)}`;
  const choicePath = '/api/git-https-hosts';
  const findHost = async () => (await get(base)).find(entry => entry.host === host);
  const revisionHeader = revision => ({ 'If-Match': JSON.stringify(revision) });

  await post(`${base}/preview`, { host: 'bad/path', platform: 'gitlab' }, { expect: 400 });
  const input = { host, platform: 'gitlab', addresses: ['10.20.30.40'] };
  const created = await post(base, input, { expect: 201, raw: true });
  track(`Git HTTPS host ${host}`, async () => {
    const entry = await findHost();
    if (entry) await del(path, { expect: 204, headers: revisionHeader(entry.revision) });
  });
  assert.equal(created.headers.get('etag'), JSON.stringify(created.data.revision));
  const choices = await get(choicePath, cfg.tokenB ? asB() : {});
  assert.deepEqual(choices.find(choice => choice.host === host), { host, platform: 'gitlab' });
  if (cfg.tokenB) await get(base, asB({ expect: 403 }));

  const updated = await put(path, { platform: 'gitlab', addresses: ['10.20.30.41', 'fd00::2'] }, {
    expect: 200, headers: revisionHeader(created.data.revision),
  });
  assert.deepEqual(await findHost(), updated);
  assert.equal((await del(path, { expect: 412, headers: revisionHeader(created.data.revision) })).code, 'https_host_trust_changed');
  await del(path, { expect: 204, headers: revisionHeader(updated.revision) });
  assert.ok(!(await get(choicePath)).some(choice => choice.host === host));
});
