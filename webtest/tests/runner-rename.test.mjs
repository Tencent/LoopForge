import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('an owner can rename an offline runner and the refreshed card shows the saved name', async (t) => {
  const app = await loadApp({ lang: 'zh' });
  t.after(app.close);
  const machines = [
    { id: 'mine', name: 'Laptop', ownerUserId: 1, status: 'offline' },
    { id: 'shared', name: 'Shared laptop', ownerUserId: 2, status: 'online' },
  ];
  const endpoint = '/api/runners/mine/name';
  app.router.get('/api/runners', () => machines);
  app.router.get('/api/runners/default', { platformRunner: { name: 'Platform runner', status: 'online' } });
  app.router.post('/api/runners/bind-codes', { code: 'BIND', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.put(endpoint, ({ body }) => {
    machines[0].name = body.name;
    return { name: body.name };
  });
  await app.evaluate(`state.currentUser={id:1};refreshRunners()`);

  const button = () => app.document.querySelector('[data-runner-rename="mine"]');
  assert.equal(app.document.querySelector('[data-runner-rename="shared"]'), null);
  assert.equal(app.document.querySelector('#platformRunnerHost [data-runner-rename]'), null);
  assert.equal(button().disabled, false);
  button().focus();
  button().click();
  const input = app.document.querySelector('#confirmPromptInput');
  const save = app.document.querySelector('#confirmOkBtn');
  assert.equal(input.value, 'Laptop');
  input.value = '   ';
  save.click();
  await settle(3);
  assert.match(app.document.querySelector('#confirmMessage').textContent, /1 到 120/);
  assert.equal(app.router.calls.some(c => c.path === endpoint), false);

  input.value = '  构建机 <A>  ';
  save.click();
  await settle(5);
  assert.deepEqual(app.router.calls.find(c => c.method === 'PUT' && c.path === endpoint)?.body, { name: '构建机 <A>' });
  assert.equal(button().closest('.runner-card-name').querySelector('b').textContent, '构建机 <A>');
  assert.equal(app.document.activeElement, button());
});