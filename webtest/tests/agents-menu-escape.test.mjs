import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// The delete blocker names the LOOPs that still use a role. A LOOP name is
// user input, so the role menu must render it as text, not markup.
test('role row menu escapes LOOP names in the delete blocker', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const payload = '"><img src=x onerror="window.__injected=1">';
  app.evaluate(`
    state.projectFilter='p';
    state.agentScope='project';
    state.data.agents=[{id:'role-x',name:'Role X',version:1,projectId:'p',executorId:'codebuddy',description:'x'}];
    state.data.workflows=[{id:'wf-x',name:${JSON.stringify(payload)},projectId:'p',nodes:[{id:'n1',agentId:'role-x'}]}];
    renderAgents();
  `);
  const btn = app.document.querySelector('[data-agent-more="role-x"]');
  assert.ok(btn, 'role row menu button missing');
  btn.click();
  const menu = app.document.querySelector('#agentRowMenu');
  assert.ok(menu && !menu.hidden, 'role menu did not open');
  assert.equal(menu.querySelector('img'), null, 'a LOOP name injected an element into the menu');
  assert.match(menu.innerHTML, /&lt;img src=x onerror=/, 'the LOOP name should be escaped as text');
  assert.match(menu.textContent, /<img src=x onerror=/, 'the LOOP name should still be readable');
  const del = menu.querySelector('[data-agent-act="delete"]');
  assert.ok(del.disabled, 'delete stays disabled while the role is referenced');
  assert.equal(del.getAttribute('title').includes('<img'), true, 'title keeps the readable name');
});
