import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Renaming a Bot whose saved level the model catalog cannot show (a
// failed load, or a maintainer whose catalog lacks it) must not send an
// empty level and clear it; picking a level does send it.
for (const [name, catalog] of [
  ['the catalog fails to load', { status: 503, body: { error: 'down' } }],
  ['the catalog lacks the level', { engines: [{ id: 'codex', name: 'Codex', configured: true, personal: true }], models: [{ id: 'codex:gpt-x', engine: 'codex', efforts: ['low'] }] }],
]) {
  test(`renaming keeps the saved level when ${name}`, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    app.router.get('/api/assistant/models', catalog.status ? (() => catalog) : catalog);
    const bot = { id: 'b1', projectId: 'project-1', name: 'Bot', botId: 'wx', channel: 'wecom', model: 'codex:gpt-x', effort: 'xhigh', enabled: true, configVersion: 3 };
    const puts = [];
    app.router.put('/api/notification-bots/b1', (call) => { puts.push(call.body); return { ...bot, ...call.body }; });
    app.router.get('/api/notification-deliveries', []);
    app.evaluate(`botUI.projectId=state.projectFilter;botUI.loading=false;botUI.items=[${JSON.stringify(bot)}];botOpenEditor(botUI.items[0])`);
    await settle(4);
    const form = app.document.querySelector('#botForm');
    form.elements.name.value = 'Renamed';
    form.elements.name.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
    await settle(6);
    assert.equal(puts.length, 1);
    assert.equal(puts[0].name, 'Renamed');
    assert.equal('effort' in puts[0], false, 'an untouched level is not sent');
  });
}

test('picking a level sends it', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/assistant/models', { engines: [{ id: 'codex', name: 'Codex', configured: true, personal: true }], models: [{ id: 'codex:gpt-x', engine: 'codex', efforts: ['low', 'high'] }] });
  const bot = { id: 'b1', projectId: 'project-1', name: 'Bot', botId: 'wx', channel: 'wecom', model: 'codex:gpt-x', enabled: true, configVersion: 3 };
  const puts = [];
  app.router.put('/api/notification-bots/b1', (call) => { puts.push(call.body); return { ...bot, ...call.body }; });
  app.router.get('/api/notification-deliveries', []);
  app.evaluate(`botUI.projectId=state.projectFilter;botUI.loading=false;botUI.items=[${JSON.stringify(bot)}];botOpenEditor(botUI.items[0])`);
  await settle(4);
  const effort = app.document.querySelector('#botModelPicker [data-feature-effort]');
  effort.value = 'high';
  effort.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  app.document.querySelector('#botForm').dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  assert.equal(puts.at(-1)?.effort, 'high');
});
