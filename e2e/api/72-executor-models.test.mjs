// Executor model catalog (GET /api/executor-models) and role save checks
// (PUT /api/agents) for Codex and Claude Code, driven by personal credentials
// that point at the fake model gateway (e2e/fake-gateway). No real model or
// Docker is used.
//
// Written against origin/main. PR #72 (feature/requirement-9-20261126-0915)
// changes these semantics; every assertion it affects is marked
// "PR #72:" with what it should become once that PR is merged.
//
// Needs a browser session of the token owner, because personal credentials and
// the Base URL probe refuse API tokens: LOOPFORGE_TEST_USER/LOOPFORGE_TEST_PASSWORD
// (password login, as .loopforge/e2e passes) or the local.sh acceptance login.
// The platform must reach the gateway: it binds 127.0.0.1 unless
// E2E_FAKE_GATEWAY_HOST names an address the platform can reach (for a
// platform in Docker, for example host.docker.internal).
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { api, get, put, del, list, track, cleanup, ensureProject, tokenOwner, browserSession } from '../lib/api.mjs';
import { cfg, uid } from '../lib/env.mjs';
import { startFakeGateway } from '../fake-gateway/server.mjs';

const advertised = (process.env.E2E_FAKE_GATEWAY_HOST || '127.0.0.1').trim();
const bind = process.env.E2E_FAKE_GATEWAY_BIND || (/^(127\.|localhost$|\[?::1\]?$)/.test(advertised) ? '127.0.0.1' : '0.0.0.0');
// Discovery gives up after 4 s (assistantDiscoveryTimeout); the probe after 10 s.
const SLOW_MS = 6_000;

let owner;
let cookie;
let skip = false;
const builtinCodex = 'gpt-5.5';
const builtinClaude = 'claude-sonnet-4-6';

async function gateway(options) {
  const gw = await startFakeGateway({ host: bind, ...options });
  track(`fake gateway ${gw.port}`, gw.close);
  return { ...gw, url: `http://${advertised}:${gw.port}` };
}
// A fresh key per scenario: the platform caches discovery by (protocol, Base URL, key).
const freshKey = label => `fake-${label}-${cfg.runTag}-${Math.random().toString(36).slice(2, 8)}`;
const session = { cookie: undefined };
const asSession = (opts = {}) => ({ ...opts, cookie: session.cookie, headers: { Origin: cfg.base, ...(opts.headers || {}) } });
const saveCredentials = body => put(`/api/users/${owner.id}/credentials`, body, asSession());
const catalogs = () => get('/api/executor-models');
const ids = catalog => (catalog?.models || []).map(m => m.id);

async function passwordSession() {
  const login = process.env.LOOPFORGE_TEST_USER || 'admin';
  const password = process.env.LOOPFORGE_TEST_PASSWORD;
  if (!password) return null;
  const res = await api('POST', '/api/auth/password', { login, password }, { auth: false, headers: { Origin: cfg.base }, raw: true });
  return res.headers.getSetCookie().map(c => c.split(';')[0]).find(c => c.startsWith('agentflow_user=')) || null;
}

before(async () => {
  await ensureProject();
  owner = await tokenOwner();
  cookie = (await passwordSession()) || (await browserSession());
  if (!cookie) {
    skip = 'no browser session: set LOOPFORGE_TEST_USER/LOOPFORGE_TEST_PASSWORD (personal credentials refuse API tokens)';
    return;
  }
  session.cookie = cookie;
  const me = await get('/api/auth/current', { auth: false, cookie });
  if ((me.user?.loginName || me.loginName) !== owner.loginName) {
    skip = `browser session user ${me.user?.loginName || me.loginName} is not the API token owner ${owner.loginName}`;
    return;
  }
  const stored = list(await get('/api/users')).find(u => u.id === owner.id);
  // Keys are write-only, so real ones could not be restored afterwards.
  if (stored?.codexApiKeyConfigured || stored?.claudeCodeApiKeyConfigured) {
    skip = `${owner.loginName} already has a Codex or Claude Code key; use a dedicated test account`;
    return;
  }
  track('restore Codex/Claude Code credentials', () => saveCredentials({
    codexApiKeyClear: true, claudeCodeApiKeyClear: true,
    codexBaseUrl: stored?.codexBaseUrl || '', claudeCodeBaseUrl: stored?.claudeCodeBaseUrl || '',
    codexModels: stored?.codexModels || [], claudeCodeModels: stored?.claudeCodeModels || [],
  }));
  await saveCredentials({ codexApiKeyClear: true, claudeCodeApiKeyClear: true, codexBaseUrl: '', claudeCodeBaseUrl: '', codexModels: [], claudeCodeModels: [] });
});
after(cleanup);

const t = (name, fn) => test(name, async ctx => (skip ? ctx.skip(skip) : fn(ctx)));

t('without credentials Codex and Claude Code offer the built-in catalog', async () => {
  const { codex, claude } = await catalogs();
  assert.equal(codex.customModel, true);
  assert.equal(claude.customModel, true);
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
  const probe = await api('POST', `/api/users/${owner.id}/cli-models/probe`, { engine: 'codex' }, asSession());
  assert.equal(probe.connected, true, probe.error);
  assert.equal(probe.source, 'remote');
  assert.deepEqual(probe.models.map(m => m.id), ['fake-codex-a', 'fake-codex-b']);
});

t('Claude Code Base URL: Anthropic headers, Bearer first then x-api-key', async () => {
  const key = freshKey('claude');
  const gw = await gateway({ models: 'claude-fake-1=Claude Fake 1', key, auth: 'x-api-key' });
  await saveCredentials({ claudeCodeApiKey: key, claudeCodeBaseUrl: gw.url });
  const { claude } = await catalogs();
  assert.equal(claude.source, 'personal');
  // PR #72: also assert claude.availability === 'verified'.
  assert.deepEqual(claude.models.map(m => [m.id, m.name]), [['claude-fake-1', 'Claude Fake 1']]);
  assert.deepEqual(gw.requests.slice(0, 2).map(r => [r.path, r.scheme, r.anthropicVersion, r.status]), [
    ['/v1/models', 'bearer', '2023-06-01', 401],
    ['/v1/models', 'x-api-key', '2023-06-01', 200],
  ]);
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

t('rejected keys (401/403) and a slow gateway fall back to the built-in catalog', async () => {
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
    assert.equal(catalog.source, undefined, `${engine} ${label}`);
    // PR #72: availability becomes 'unverified' (a key without a list the
    // server can check: the built-in models labeled 未验证, none preselected).
    assert.ok(ids(catalog).includes(engine === 'codex' ? builtinCodex : builtinClaude), `${engine} ${label}: ${ids(catalog)}`);
    assert.ok(!ids(catalog).includes('never-listed'));
    if (options.delayMs) assert.ok(Date.now() - started < SLOW_MS, 'discovery must give up before the gateway answers');
    // Anthropic-style discovery retries a rejected Bearer key with x-api-key.
    if (engine === 'claude') assert.deepEqual(gw.requests.map(r => r.scheme), ['bearer', 'x-api-key']);
  }
  // The probe reports a rejected key instead of falling back.
  const key = freshKey('probe');
  const gw = await gateway({ key: 'expected-key' });
  const probe = await api('POST', `/api/users/${owner.id}/cli-models/probe`, { engine: 'codex', apiKey: key, baseUrl: `${gw.url}/v1` }, asSession());
  assert.equal(probe.connected, undefined);
  assert.match(probe.error, /HTTP 401/);
});

t('PUT /api/agents checks the executor and effort, not the model (origin/main)', async () => {
  const key = freshKey('agents');
  const gw = await gateway({ models: 'fake-codex-a', key });
  await saveCredentials({ codexApiKey: key, codexBaseUrl: `${gw.url}/v1`, codexModels: [] });
  assert.deepEqual(ids((await catalogs()).codex), ['fake-codex-a']);

  const project = cfg.projectId;
  const role = (label, extra) => {
    const id = uid(`exm-${label}`);
    track(`agent ${id}`, () => del(`/api/agents/${id}`));
    return { id, name: `E2E 模型校验 ${label}`, projectId: project, prompt: 'e2e', ...extra };
  };
  const listed = await put('/api/agents', role('listed', { executorId: 'codex', model: 'fake-codex-a', effort: 'high' }));
  assert.deepEqual([listed.executorId, listed.model, listed.effort], ['codex', 'fake-codex-a', 'high']);

  // PR #72: 400 (not in the saver's verified list) unless the body sets
  // customModel: true, which then answers 200 with `warnings` and does not
  // store customModel.
  const unlisted = await put('/api/agents', role('unlisted', { executorId: 'codex', model: 'not-in-the-gateway-list' }));
  assert.equal(unlisted.model, 'not-in-the-gateway-list');
  // PR #72: re-saving an existing role with unchanged executor and model
  // stays 200 without a check, so this holds after the merge too.
  await put('/api/agents', { ...unlisted, prompt: 'e2e v2' });

  // PR #72: 400 (malformed model ID: whitespace or quotes).
  const malformed = await put('/api/agents', role('malformed', { executorId: 'codex', model: 'bad model "id"' }));
  assert.equal(malformed.model, 'bad model "id"', 'origin/main stores the model as sent');

  // Claude Code has no verified list here: discovery has no key.
  // PR #72: 200 with a `warnings` entry (availability none).
  await put('/api/agents', role('claude', { executorId: 'claude', model: 'claude-anything' }));

  // Unchanged by PR #72: unknown executors and efforts the CLI lacks are rejected.
  const unknown = await api('PUT', '/api/agents', role('bad-cli', { executorId: 'not-a-cli', model: 'x' }), { expect: 400 });
  assert.match(unknown.error, /不支持的 CLI/);
  const effort = await api('PUT', '/api/agents', role('bad-effort', { executorId: 'codex', model: 'fake-codex-a', effort: 'ultracode' }), { expect: 400 });
  assert.match(effort.error, /思考强度/);
  await put('/api/agents', role('ultra', { executorId: 'codex', model: 'fake-codex-a', effort: 'ultra' }));
});
