import assert from 'node:assert/strict';
import test from 'node:test';
import {chooseOption, loadApp, settle} from '../lib/load-app.mjs';

const endpoint = '/api/workflows/import';
const files = {'SKILL.md': 'Read references/guide.md', 'references/guide.md': 'Check the delivery date.'};
const template = {
  metadata: {schemaVersion: 1},
  Workflow: {name: 'Review', nodes: [{id: 'review', name: 'Review', type: 'agent', agentId: 'reviewer'}], edges: []},
  Agents: [{id: 'reviewer', name: 'Reviewer', executorId: 'codex', skills: ['guide'], mcpServers: ['orders']}],
  Skills: [{id: 'guide', name: 'Order guide', files}],
  MCPServers: [{id: 'orders', name: 'Orders', type: 'business', required: true,
    tools: [{name: 'update_order', access: 'write', parameters: {id: 'string'}}]}],
  Sandbox: {driver: 'docker', name: 'Test environment', tools: ['git'], dockerfile: {content: 'FROM scratch'}},
};

async function wizard(t) {
  const app = await loadApp({hash: '/sops'});
  t.after(app.close);
  app.window.TextEncoder ??= TextEncoder;
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[{id:'project-1',name:'First'}, {id:'project-2',name:'Second'}];
    state.data.executors=[{id:'codex',name:'Codex'}];
    state.data.mcpServers=[{id:'local',name:'Local',marketId:'orders',transport:'http',projectId:'project-1',scope:'project'}];
  `);
  app.router.get('/api/executor-models', {codex:{configured:true,models:[]}});
  app.router.post(endpoint, {id:'imported',projectId:'project-1',name:'Review',nodes:[],edges:[],status:'draft'});
  app.document.querySelector('#importSOP').click();
  const find = selector => app.document.querySelector('#loopImport '+selector);
  const click = action => find(`[data-action="${action}"]`).click();
  const paste = text => {
    const area = find('#li-json');
    area.value = text;
    area.dispatchEvent(new app.window.InputEvent('input', {bubbles:true, inputType:'insertFromPaste'}));
  };
  const submissions = () => app.router.calls.filter(c => c.method === 'POST' && c.path === endpoint);
  return {app, find, click, paste, submissions};
}

test('clipboard preview keeps skill files, resets project bindings and saves a draft only on confirmation', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  paste('{');
  assert.equal(find('.li-error').hidden, false);
  paste(JSON.stringify(template));
  assert.match(find('.li-skill').textContent,/Reviewer/);
  assert.equal(find('.li-skill details:last-child pre').textContent, files['references/guide.md']);
  click('next');
  const service = () => find('select[data-resource="0"]');
  assert.equal(service().value, '', 'business MCP requires explicit selection');
  chooseOption(service(), 'local');
  chooseOption(find('#li-project'), 'project-2');
  assert.equal(service().value, '');
  assert.equal(service().options.length, 1, 'another project cannot use the original service');
  chooseOption(find('#li-project'), 'project-1');
  click('next');
  assert.match(find('.li-note').textContent,/Orders/);
  assert.equal(submissions().length, 0);
  click('next');
  await settle();
  assert.equal(submissions().length, 1);
  const {body} = submissions()[0];
  assert.equal(body.projectId, 'project-1');
  assert.equal(body.bindings.mcpServers.orders, '');
  assert.deepEqual(body.package.Skills[0].files, files);
  assert.ok(find('[data-action="open"]'));
  assert.equal(app.evaluate("state.data.workflows.some(w=>w.id==='imported')"), true);
});

test('MCP mismatches prevent import and build files and writes have separate reviews', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  const probe = '/api/mcp-servers/local/probe';
  app.router.post(probe, {code:'ok',checks:['parameters']});
  paste(JSON.stringify(template));
  click('next');
  chooseOption(find('#li-sandbox'), '__loophub_build__');
  chooseOption(find('select[data-resource="0"]'), 'local');
  click('probe');
  await settle();
  assert.match(find('[data-check]').textContent, /update_order/);
  click('next');
  assert.equal(find('.li-error').hidden, false);
  assert.ok(find('#li-project'));
  app.router.post(probe, {code:'ok',checks:['match']});
  click('probe');
  await settle();
  click('next');
  assert.match(find('pre').textContent, /FROM scratch/);
  click('next');
  assert.equal(find('.li-error').hidden, false);
  find('#li-review').click();
  click('next');
  assert.equal(find('.li-error').hidden, false);
  assert.equal(submissions().length, 0);
  find('#li-write').click();
  click('next');
  await settle();
  assert.equal(submissions().length, 1);
  const {body} = submissions()[0];
  assert.equal(body.createSandbox, true);
  assert.equal(body.confirmedWrites, true);
  assert.equal(body.reviewed, true);
  assert.equal(body.bindings.mcpServers.orders, 'local');
});
