import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

const catalog = {
  default: 'codebuddy',
  models: [
    { id: 'opencode:mock-model', name: 'Mock Model', engine: 'opencode' },
    { id: 'opencode:mock-model-b', name: 'Mock Model B', engine: 'opencode' },
  ],
  engines: [
    {
      id: 'opencode',
      name: 'OpenCode',
      configured: true,
      connections: [
        { id: 'mock A', name: 'mock A', default: true, models: [{ id: 'opencode:mock-model', name: 'Mock Model', engine: 'opencode' }] },
        { id: 'mock B', name: 'mock B', models: [{ id: 'opencode:mock-model-b', name: 'Mock Model B', engine: 'opencode' }] },
      ],
    },
  ],
};

async function seeded(t) {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`scheduleCatalog = ${JSON.stringify(catalog)};`);
  return app;
}

test('the job model menu lists each connection under its own name', async t => {
  const app = await seeded(t);
  const items = JSON.parse(app.evaluate(`JSON.stringify(scheduleEngineItems('opencode'))`));
  assert.deepEqual(items.map(item => item.id), ['opencode:mock-model', 'opencode:mock-model-b']);
  assert.deepEqual(items.map(item => item.group), ['mock A', 'mock B']);
  assert.deepEqual(items.map(item => item.connection), ['mock A', 'mock B']);
});

test('one connection keeps the flat list', async t => {
  const app = await seeded(t);
  const items = JSON.parse(app.evaluate(`JSON.stringify(scheduleEngineItems('codebuddy'))`));
  assert.deepEqual(items, [], 'a CLI with no models lists nothing');
});

test('a saved job keeps its connection, a stale one is dropped', async t => {
  const app = await seeded(t);
  const kept = app.evaluate(`(() => {
    const f = document.querySelector('#scheduleJobForm');
    f.elements.assistantModel.value = 'opencode:mock-model-b';
    f.elements.assistantConnection.value = 'mock B';
    paintScheduleModel('opencode:mock-model-b');
    return f.elements.assistantConnection.value;
  })()`);
  assert.equal(kept, 'mock B');
  const dropped = app.evaluate(`(() => {
    const f = document.querySelector('#scheduleJobForm');
    f.elements.assistantModel.value = 'opencode:mock-model';
    f.elements.assistantConnection.value = 'mock B';
    paintScheduleModel('opencode:mock-model');
    return f.elements.assistantConnection.value;
  })()`);
  assert.equal(dropped, '', 'the model belongs to another connection, so the stale name goes');
});
