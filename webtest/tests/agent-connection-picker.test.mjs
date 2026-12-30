import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

const catalogs = {
  opencode: {
    configured: true,
    customModel: true,
    models: [{ id: 'mock-model', name: 'Mock Model' }],
    connections: [
      { id: 'mock A', name: 'mock A', default: true, models: [{ id: 'mock-model', name: 'Mock Model' }] },
      { id: 'mock B', name: 'mock B', models: [{ id: 'mock-model-b', name: 'Mock Model B' }] },
    ],
  },
  dsh: {
    configured: true,
    models: [{ id: 'deepseek-v4-pro', name: 'V4 Pro' }],
    connections: [{ id: 'api.deepseek.com', name: 'api.deepseek.com', default: true, models: [{ id: 'deepseek-v4-pro', name: 'V4 Pro' }] }],
  },
};

async function seeded(t) {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    window.AgentFlowExecutorModels=${JSON.stringify(catalogs)};
    executorModelCatalogUser=executorModelCatalogKey();
  `);
  return app;
}

test('each connection lists its own models under its own name', async t => {
  const app = await seeded(t);
  const items = JSON.parse(app.evaluate(`JSON.stringify(agentModelItems('opencode',''))`));
  assert.deepEqual(items.map(item => item.id), ['mock-model', 'mock-model-b', '__custom__']);
  assert.deepEqual(items.slice(0, 2).map(item => item.group), ['mock A', 'mock B']);
  assert.deepEqual(items.slice(0, 2).map(item => item.connection), ['mock A', 'mock B']);
  assert.equal(items.at(-1).name, '手动输入模型 ID…', 'the custom id entry stays last');
});

test('a single connection keeps the flat list', async t => {
  const app = await seeded(t);
  const items = JSON.parse(app.evaluate(`JSON.stringify(agentModelItems('dsh',''))`));
  assert.deepEqual(items.map(item => item.id), ['deepseek-v4-pro']);
  assert.equal(Object.hasOwn(items[0], 'group'), false, 'one connection needs no header');
  assert.equal(items[0].connection, 'api.deepseek.com');
});

test('the tick follows the account, not only the model id', async t => {
  const app = await seeded(t);
  const html = app.evaluate(`(() => {
    const menu = document.createElement('div');
    AgentFlowAssistantModels.renderOptions(menu, agentModelItems('opencode','mock-model-b'), 'mock-model-b', () => {}, 'mock B');
    return menu.innerHTML;
  })()`);
  const titles = [...html.matchAll(/ai-model-group-title[^>]*>([^<]*)</g)].map(match => match[1]);
  assert.deepEqual(titles, ['mock A', 'mock B']);
  const active = [...html.matchAll(/ai-model-option is-active[^>]*data-id="([^"]*)"/g)].map(match => match[1]);
  assert.deepEqual(active, ['mock-model-b'], 'only the row owned by the saved connection is ticked');
});

test('a role keeps the connection it picked when it is reopened', async t => {
  const app = await seeded(t);
  const picked = app.evaluate(`(() => {
    const f = document.querySelector('#agentForm');
    f.elements.executorId.innerHTML = '<option value="opencode">OpenCode</option>';
    f.elements.executorId.value = 'opencode';
    applyAgentModelUI('opencode','mock-model-b','',false,'mock B');
    return f.elements.connectionChoice.value;
  })()`);
  assert.equal(picked, 'mock B');
  const reset = app.evaluate(`(() => {
    applyAgentModelUI('opencode','mock-model-b','',false,'');
    return document.querySelector('#agentForm').elements.connectionChoice.value;
  })()`);
  assert.equal(reset, '', 'clearing the choice falls back to the default account');
});
