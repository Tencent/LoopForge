// Self-test of the fake model gateway: node --test e2e/fake-gateway/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { startFakeGateway, parseModels } from './server.mjs';

const get = (url, headers = {}, timeoutMs = 5_000) =>
  fetch(url, { headers, signal: AbortSignal.timeout(timeoutMs) }).then(async r => ({ status: r.status, body: await r.json() }));

test('parseModels reads id[=name] lists', () => {
  assert.deepEqual(parseModels('a=Model A, b ,'), [{ id: 'a', name: 'Model A' }, { id: 'b', name: '' }]);
});

test('OpenAI style: Bearer key, {base}/models with a /v1 base', async t => {
  const gw = await startFakeGateway({ models: 'gpt-fake=GPT Fake', key: 'k1' });
  t.after(gw.close);
  const ok = await get(`${gw.url}/v1/models`, { Authorization: 'Bearer k1' });
  assert.equal(ok.status, 200);
  assert.equal(ok.body.object, 'list');
  assert.deepEqual(ok.body.data.map(m => [m.id, m.name]), [['gpt-fake', 'GPT Fake']]);
  const bad = await get(`${gw.url}/v1/models`, { Authorization: 'Bearer wrong' });
  assert.equal(bad.status, 401);
  assert.equal(bad.body.error.code, 'invalid_api_key');
  assert.equal((await get(`${gw.url}/v1/models`)).status, 401, 'no key');
  assert.equal((await get(`${gw.url}/v1/chat/completions`, { Authorization: 'Bearer k1' })).status, 404);
  assert.deepEqual(gw.requests.map(r => [r.path, r.scheme, r.keyMatched, r.status]).slice(0, 2),
    [['/v1/models', 'bearer', true, 200], ['/v1/models', 'bearer', false, 401]]);
});

test('Anthropic style: x-api-key only, Bearer rejected so the platform falls back', async t => {
  const gw = await startFakeGateway({ models: ['claude-fake'], auth: 'x-api-key' });
  t.after(gw.close);
  const h = { 'anthropic-version': '2023-06-01' };
  const bearer = await get(`${gw.url}/v1/models`, { ...h, Authorization: 'Bearer any' });
  assert.equal(bearer.status, 401);
  assert.equal(bearer.body.error.type, 'authentication_error');
  const ok = await get(`${gw.url}/v1/models`, { ...h, 'x-api-key': 'any' });
  assert.equal(ok.status, 200);
  assert.deepEqual(ok.body.data, [{ type: 'model', id: 'claude-fake', display_name: 'claude-fake', created_at: '2026-01-01T00:00:00.000Z' }]);
  assert.equal(ok.body.has_more, false);
  assert.equal(gw.requests[1].anthropicVersion, '2023-06-01');
});

test('forced status and delay', async t => {
  const forbidden = await startFakeGateway({ status: 403 });
  t.after(forbidden.close);
  assert.equal((await get(`${forbidden.url}/models`, { Authorization: 'Bearer x' })).status, 403);
  const slow = await startFakeGateway({ delayMs: 2_000 });
  t.after(slow.close);
  await assert.rejects(get(`${slow.url}/v1/models`, { Authorization: 'Bearer x' }, 300), /TimeoutError|aborted/);
});

test('library calls ignore FAKE_GATEWAY_* (only the CLI reads it)', async t => {
  process.env.FAKE_GATEWAY_STATUS = '500';
  t.after(() => { delete process.env.FAKE_GATEWAY_STATUS; });
  const gw = await startFakeGateway({ models: 'm' });
  t.after(gw.close);
  assert.equal((await get(`${gw.url}/v1/models`, { Authorization: 'Bearer x' })).status, 200);
});

test('CLI prints its address and reads FAKE_GATEWAY_* env', async t => {
  const child = spawn(process.execPath, [fileURLToPath(new URL('./server.mjs', import.meta.url)), '--port', '0'], {
    env: { ...process.env, FAKE_GATEWAY_MODELS: 'env-model', FAKE_GATEWAY_KEY: 'env-key' }, stdio: ['ignore', 'pipe', 'inherit'],
  });
  t.after(() => child.kill());
  const url = await new Promise((resolve, reject) => {
    child.stdout.on('data', d => { const m = /listening (\S+)/.exec(String(d)); if (m) resolve(m[1]); });
    child.once('exit', code => reject(new Error(`exited ${code}`)));
  });
  const res = await get(`${url}/v1/models`, { Authorization: 'Bearer env-key' });
  assert.deepEqual(res.body.data.map(m => m.id), ['env-model']);
});
