import { test } from 'node:test';
import assert from 'node:assert/strict';
import { api, get, post, put, asB, tokenBSkip } from '../lib/api.mjs';

const base = '/api/platform/model-keys';
const legacy = '/api/platform/codebuddy-key';

test('shared model keys expose provider status and reject invalid changes without changing a saved key', async () => {
  const { keys } = await get(base);
  assert.deepEqual(keys.map(key => key.provider).sort(), ['claude-code', 'codebuddy', 'codex']);
  for (const key of keys) {
    assert.equal(typeof key.configured, 'boolean');
    assert.equal(Object.hasOwn(key, 'apiKey'), false);
  }
  const codex = await get(base + '/codex');
  assert.equal(codex.provider, 'codex');
  assert.ok(codex.catalog.length > 0);
  assert.equal(Object.hasOwn(codex, 'apiKey'), false);

  const invalidKey = await put(base + '/codex', { apiKey:'contains a space', models:['test-model'] }, { expect:400 });
  assert.match(invalidKey.error, /API Key/);
  const unsupported = await api('DELETE', base + '/unknown-e2e-provider', undefined, { expect:400 });
  assert.match(unsupported.error, /CodeBuddy/);
  const builtIn = await post(base + '/codebuddy/probe', {});
  assert.match(builtIn.error, /CodeBuddy/);

  const invalidEnv = { internetEnvironment:'unknown-e2e-environment' };
  const legacyRead = await get(legacy + '?environment=' + invalidEnv.internetEnvironment, { expect:400 });
  const legacyUpdate = await put(legacy, invalidEnv, { expect:400 });
  assert.equal(legacyRead.error, legacyUpdate.error);
  assert.match(legacyRead.error, /CodeBuddy/);
  assert.deepEqual((await get(base)).keys, keys);
});

test('a regular member cannot read, edit or probe platform model keys', { skip:tokenBSkip }, async () => {
  const denied = asB({ expect:403 });
  await get(base, denied);
  await get(base + '/codex', denied);
  await put(base + '/codex', { apiKey:'contains a space', models:['test-model'] }, denied);
  await post(base + '/codebuddy/probe', {}, denied);
  await get(legacy, denied);
});
