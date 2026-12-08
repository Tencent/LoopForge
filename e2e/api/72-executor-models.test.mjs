// Executor model catalog (GET /api/executor-models) and role save checks
// (PUT /api/agents) for Codex and Claude Code, driven by personal credentials
// that point at the fake model gateway (e2e/fake-gateway). No real model or
// Docker is used.
//
// Written against origin/main. PR #72 (feature/requirement-9-20261126-0915)
// changes these semantics; the assertions it affects are marked "PR #72:"
// with what they become on that branch (observed on c9c67bc5).
//
// No existing account is touched: the token owner (a platform admin) creates
// a throwaway password account e2e-auto-user-<tag>-<rand>, adds it to the e2e
// project as a member, and every credential, catalog, probe and role save
// goes through that account's browser session (personal credentials and the
// probe refuse API tokens). after() clears its credentials, checks they are
// gone, locks it with a random password and removes the membership; any
// failure there fails this file. There is no account delete API, so the
// account itself stays; cleanup.mjs sweeps accounts with that prefix the same
// way.
//
// The platform must reach the gateway. It binds 127.0.0.1 unless
// E2E_FAKE_GATEWAY_BIND says otherwise; E2E_FAKE_GATEWAY_HOST is the address
// the platform dials (default 127.0.0.1). Platform in Docker Desktop:
// E2E_FAKE_GATEWAY_HOST=host.docker.internal is enough, Desktop forwards it to
// the host loopback. Docker Engine on Linux: also set E2E_FAKE_GATEWAY_BIND to
// the bridge gateway address (e.g. 172.17.0.1), not 0.0.0.0: the gateway
// accepts any key and /_fake/requests has no auth.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { api, get, put, del, list, track, cleanup, ensureProject, tokenOwner } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';
import { startFakeGateway } from '../fake-gateway/server.mjs';

const advertised = (process.env.E2E_FAKE_GATEWAY_HOST || '127.0.0.1').trim();
const bind = (process.env.E2E_FAKE_GATEWAY_BIND || '127.0.0.1').trim();
// Discovery gives up after 4 s (assistantDiscoveryTimeout); the probe after 10 s.
const SLOW_MS = 8_000;
const builtinCodex = 'gpt-5.5';
const builtinClaude = 'claude-sonnet-4-6';
const CLEARED = { codexApiKeyClear: true, claudeCodeApiKeyClear: true, codexBaseUrl: '', claudeCodeBaseUrl: '', codexModels: [], claudeCodeModels: [] };

let skip = false;
const user = { id: 0, loginName: '', cookie: '' };
let originalMembers = null;

async function gateway(options) {
  const gw = await startFakeGateway({ host: bind, ...options });
  track(`fake gateway ${gw.port}`, gw.close);
  return { ...gw, url: `http://${advertised}:${gw.port}` };
}
// A fresh key per scenario: the platform caches discovery by (protocol, Base URL, key).
const freshKey = label => `fake-${label}-${cfg.runTag}-${randomBytes(3).toString('hex')}`;
const password = () => randomBytes(18).toString('base64url');
// Requests as the throwaway account (session cookie, same-origin).
const asUser = (opts = {}) => ({ ...opts, cookie: user.cookie, headers: { Origin: cfg.base, ...(opts.headers || {}) } });
const saveCredentials = body => put(`/api/users/${user.id}/credentials`, body, asUser());
const catalogs = () => get('/api/executor-models', asUser());
const probe = body => api('POST', `/api/users/${user.id}/cli-models/probe`, body, asUser());
const ids = catalog => (catalog?.models || []).map(m => m.id);

async function signIn(loginName, secret) {
  const res = await api('POST', '/api/auth/password', { login: loginName, password: secret }, { auth: false, headers: { Origin: cfg.base }, raw: true });
  const cookie = res.headers.getSetCookie().map(c => c.split(';')[0]).find(c => c.startsWith('agentflow_user=') && c !== 'agentflow_user=');
  assert.ok(cookie, `password login for ${loginName} set no session cookie`);
  return cookie;
}

before(async () => {
  const project = await ensureProject();
  if (!(await tokenOwner()).isPlatformAdmin) {
    skip = 'the API token owner is not a platform admin (needed to create the throwaway account)';
    return;
  }
  user.loginName = uid('user').slice(0, 64);
  const secret = password();
  const account = await api('POST', '/api/platform/accounts', { loginName: user.loginName, password: secret }, { expect: 201 });
  user.id = account.userId;
  assert.ok(user.id > 0, `account creation returned ${JSON.stringify(account)}`);
  user.cookie = await signIn(user.loginName, secret);
  originalMembers = project.members || [];
  await put('/api/projects', { ...(await get(`/api/projects/${cfg.projectId}`)), members: [...originalMembers.filter(m => m.userId !== user.id), { userId: user.id, role: 'member' }] });
});

// Explicit teardown: unlike track(), a failure here fails the file.
after(async () => {
  const failures = [];
  const attempt = async (label, fn) => { try { await fn(); } catch (err) { failures.push(`${label}: ${err.message}`); } };
  if (user.id) {
    await attempt('clear credentials', async () => {
      await saveCredentials(CLEARED);
      const stored = list(await get('/api/users')).find(u => u.id === user.id);
      assert.ok(stored, `user ${user.id} not listed`);
      assert.ok(!stored.codexApiKeyConfigured && !stored.claudeCodeApiKeyConfigured && !stored.codexBaseUrl && !stored.claudeCodeBaseUrl,
        `credentials of ${user.loginName} still set`);
    });
    await attempt('sign out', () => api('POST', '/api/auth/logout', {}, asUser({ expect: [200, 204] })));
    await attempt('lock account', () => put(`/api/platform/accounts/${user.id}/password`, { password: password() }));
  }
  if (originalMembers) {
    await attempt('restore project members', async () => {
      await put('/api/projects', { ...(await get(`/api/projects/${cfg.projectId}`)), members: originalMembers });
      assert.ok(!(await get(`/api/projects/${cfg.projectId}`)).members?.some(m => m.userId === user.id), 'membership not removed');
    });
  }
  await attempt('cleanup', cleanup);
  if (failures.length) throw new Error(`teardown failed:\n  ${failures.join('\n  ')}`);
});

const t = (name, fn) => test(name, async ctx => (skip ? ctx.skip(skip) : fn(ctx)));

t('without credentials Codex and Claude Code offer the built-in catalog', async () => {
  const { codex, claude } = await catalogs();
  assert.equal(codex.customModel, true);
  assert.equal(claude.customModel, true);
  // PR #72: source becomes 'none' ('builtin' with availability 'unverified'
  // when the account owns a runner that signs in with a local account).
  assert.equal(codex.source, undefined);
  // PR #72: availability becomes 'none' with a notice, and models becomes [].
  assert.ok(ids(codex).includes(builtinCodex), `codex models: ${ids(codex)}`);
  assert.ok(ids(claude).includes(builtinClaude), `claude models: ${ids(claude)}`);
});

t('Codex Base URL: the gateway model list replaces the catalog (OpenAI style)', async () => {
  const key = freshKey('codex');
  const gw = await gateway({ models: 'fake-codex-a=Fake Codex A,fake-codex-b', key });
  await saveCredentials({ codexApiKey: key, codexBaseUrl: `${gw.url}/v1` });
  const { codex } = await catalogs();
  assert.ok(gw.requests.length > 0, `the platform never reached the fake gateway at ${gw.url}; set E2E_FAKE_GATEWAY_HOST to an address it can reach`);
  assert.equal(codex.source, 'personal');
  // PR #72: also assert codex.availability === 'verified'.
  assert.deepEqual(codex.models.map(m => [m.id, m.name]), [['fake-codex-a', 'Fake Codex A'], ['fake-codex-b', 'fake-codex-b']]);
  assert.ok(codex.models.every(m => Array.isArray(m.efforts) && m.efforts.length > 0));
  const call = gw.requests.find(r => r.status === 200);
  assert.deepEqual([call.method, call.path, call.scheme, call.anthropicVersion], ['GET', '/v1/models', 'bearer', '']);

  // 「获取可用模型」 probes the same endpoint and stores nothing.
  const probed = await probe({ engine: 'codex' });
  assert.equal(probed.connected, true, probed.error);
  assert.equal(probed.source, 'remote');
  assert.deepEqual(probed.models.map(m => m.id), ['fake-codex-a', 'fake-codex-b']);
});

// Upstream #1804: a plain Claude Code key is an Anthropic API key and is sent
// as x-api-key only; a key saved as "Bearer <token>" is sent as Bearer only.
t('Claude Code Base URL: Anthropic headers, a plain key goes as x-api-key', async () => {
  const key = freshKey('claude');
  const gw = await gateway({ models: 'claude-fake-1=Claude Fake 1', key, auth: 'x-api-key' });
  await saveCredentials({ claudeCodeApiKey: key, claudeCodeBaseUrl: gw.url });
  const { claude } = await catalogs();
  assert.equal(claude.source, 'personal');
  // PR #72: also assert claude.availability === 'verified'.
  assert.deepEqual(claude.models.map(m => [m.id, m.name]), [['claude-fake-1', 'Claude Fake 1']]);
  assert.deepEqual(gw.requests.map(r => [r.path, r.scheme, r.anthropicVersion, r.status]), [
    ['/v1/models', 'x-api-key', '2023-06-01', 200],
  ]);
});

t('Claude Code Base URL: a "Bearer <token>" credential goes as Bearer', async () => {
  const key = freshKey('claude-bearer');
  const gw = await gateway({ models: 'claude-fake-2=Claude Fake 2', key, auth: 'bearer' });
  await saveCredentials({ claudeCodeApiKey: `Bearer ${key}`, claudeCodeBaseUrl: gw.url });
  const { claude } = await catalogs();
  assert.equal(claude.source, 'personal');
  assert.deepEqual(claude.models.map(m => m.id), ['claude-fake-2']);
  assert.deepEqual(gw.requests.map(r => [r.path, r.scheme, r.status]), [['/v1/models', 'bearer', 200]]);
});

t('a saved model catalog wins over Base URL discovery', async () => {
  const key = freshKey('saved');
  const gw = await gateway({ models: 'not-used', key });
  await saveCredentials({ codexApiKey: key, codexBaseUrl: `${gw.url}/v1`, codexModels: [{ id: 'saved-codex', name: 'Saved Codex' }] });
  const { codex } = await catalogs();
  assert.equal(codex.source, 'personal');
  // PR #72: availability 'verified' (a saved catalog counts as verified).
  assert.deepEqual(ids(codex), ['saved-codex']);
  assert.equal(gw.requests.length, 0, 'a saved catalog must not trigger discovery');
  await saveCredentials({ codexModels: [] });
});

// Upstream #1585: a custom Base URL owns its model names, so a gateway that
// lists nothing (rejected key, timeout) leaves an empty catalog with manual
// model IDs allowed instead of falling back to the official built-in list.
t('rejected keys (401/403) and a slow gateway leave an empty catalog that accepts typed model IDs', async () => {
  const cases = [
    ['codex', 'HTTP 401 (wrong key)', { key: 'some-other-key' }],
    ['codex', 'timeout', { delayMs: SLOW_MS }],
    ['claude', 'HTTP 403', { status: 403 }],
  ];
  for (const [engine, label, options] of cases) {
    const key = freshKey(engine);
    const gw = await gateway({ models: 'never-listed', ...options });
    const body = engine === 'codex' ? { codexApiKey: key, codexBaseUrl: `${gw.url}/v1` } : { claudeCodeApiKey: key, claudeCodeBaseUrl: gw.url };
    await saveCredentials(body);
    const started = Date.now();
    const catalog = (await catalogs())[engine];
    assert.ok(gw.requests.length > 0, `${engine} ${label}: gateway not called`);
    // PR #72: source becomes 'builtin'.
    assert.equal(catalog.source, undefined, `${engine} ${label}`);
    // PR #72: availability becomes 'unverified' (a key without a list the
    // server can check); these built-in model assertions still hold there.
    assert.deepEqual(ids(catalog), [], `${engine} ${label}: ${ids(catalog)}`);
    assert.equal(catalog.customModel, true, `${engine} ${label}: typed model IDs`);
    if (options.delayMs) assert.ok(Date.now() - started < SLOW_MS, 'discovery must give up before the gateway answers');
    // A plain Claude Code key is tried once, as x-api-key (upstream #1804).
    if (engine === 'claude') assert.deepEqual(gw.requests.map(r => r.scheme), ['x-api-key']);
  }
  // The probe reports a rejected key instead of falling back.
  const gw = await gateway({ key: 'expected-key' });
  const probed = await probe({ engine: 'codex', apiKey: freshKey('probe'), baseUrl: `${gw.url}/v1` });
  assert.equal(probed.connected, undefined);
  assert.match(probed.error, /HTTP 401/);
});

t('PUT /api/agents checks the executor and effort, not the model (origin/main)', async () => {
  const key = freshKey('agents');
  const gw = await gateway({ models: 'fake-codex-a', key });
  await saveCredentials({ codexApiKey: key, codexBaseUrl: `${gw.url}/v1`, codexModels: [] });
  assert.deepEqual(ids((await catalogs()).codex), ['fake-codex-a']);

  // Roles are saved by the throwaway account: PR #72 checks the saver's list.
  const save = (body, opts) => api('PUT', '/api/agents', body, asUser(opts));
  const role = (label, extra) => {
    const id = uid(`exm-${label}`);
    track(`agent ${id}`, () => del(`/api/agents/${id}`));
    return { id, name: `E2E 模型校验 ${label}`, projectId: cfg.projectId, prompt: 'e2e', ...extra };
  };
  const listed = await save(role('listed', { executorId: 'codex', model: 'fake-codex-a', effort: 'high' }));
  assert.deepEqual([listed.executorId, listed.model, listed.effort], ['codex', 'fake-codex-a', 'high']);

  // PR #72: 400 「不在当前可用模型内」 (not in the saver's verified list);
  // send customModel: true to get 200 with `warnings` (customModel is not stored).
  const unlisted = await save(role('unlisted', { executorId: 'codex', model: 'not-in-the-gateway-list' }));
  assert.equal(unlisted.model, 'not-in-the-gateway-list');
  // PR #72: re-saving with unchanged executor and model is never re-checked,
  // so this stays 200 once the save above sends customModel: true and the
  // role exists.
  await save({ ...unlisted, prompt: 'e2e v2' });

  // PR #72: 400 「模型 ID 无效」 (whitespace or quotes).
  const malformed = await save(role('malformed', { executorId: 'codex', model: 'bad model "id"' }));
  assert.equal(malformed.model, 'bad model "id"', 'origin/main stores the model as sent');

  // Claude Code holds a key here (the 403 case above saved one) but no list
  // the server can check. PR #72: 200 with a `warnings` entry (unverified).
  await save(role('claude', { executorId: 'claude', model: 'claude-anything' }));

  // Unchanged by PR #72: unknown executors and efforts the CLI lacks are rejected.
  const unknown = await save(role('bad-cli', { executorId: 'not-a-cli', model: 'x' }), { expect: 400 });
  assert.match(unknown.error, /不支持的 CLI/);
  const effort = await save(role('bad-effort', { executorId: 'codex', model: 'fake-codex-a', effort: 'ultracode' }), { expect: 400 });
  assert.match(effort.error, /思考强度/);
  await save(role('ultra', { executorId: 'codex', model: 'fake-codex-a', effort: 'ultra' }));
});
