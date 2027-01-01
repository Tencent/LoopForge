import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, sampleBootstrap, settle} from '../lib/load-app.mjs';

// Adopting a built-in template makes the server copy the template's roles and
// rules into the project. The designer and the role editor read those from
// state.data, so the page has to reload them instead of only adding the SOP.
const template = {
  id: 'generic-delivery', name: '通用交付 SOP', generic: true, sandboxProfileId: 'project-box',
  nodes: [{id: 'build', name: '开发实现', type: 'agent', agentId: 'generic-delivery-build'}], edges: [],
};
const adoptedRole = {id: 'generic-delivery-build', projectId: 'project-1', name: '开发实现', executorId: 'codebuddy', rules: ['generic-delivery-rule']};
const adoptedRule = {id: 'generic-delivery-rule', projectId: 'project-1', name: '工程约束', content: '# rules'};

function adoptedCopy(body) {
  return {...template, ...body, generic: false, nodes: template.nodes, tags: ['generic-source:generic-delivery']};
}

async function adoptionApp(t) {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.projectFilter='project-1';state.data.workflows=[${JSON.stringify(template)}];
    state.data.sandboxes=[{id:'project-box',name:'Project box',projectId:'project-1',driver:'bwrap'}];`);
  let copy = null;
  app.router.post('/api/workflows/generic-delivery/clone', call => (copy = adoptedCopy(call.body)));
  app.router.put('/api/workflows', call => (copy = {...copy, ...call.body}));
  // Reloading after the clone returns what the server holds by then.
  app.router.get('/api/bootstrap', () => {
    const shell = sampleBootstrap();
    return {...shell, workflows: [template, copy], agents: [...shell.agents, adoptedRole], rules: [...shell.rules, adoptedRule]};
  });
  return app;
}

function assertAdoptedRolesResolve(app) {
  const id = app.evaluate('state.workflow.id');
  assert.equal(app.evaluate(`state.data.workflows.filter(w=>w.id==='${id}').length`), 1, 'the adopted SOP is listed once');
  assert.equal(app.evaluate(`workflowAgent('generic-delivery-build')?.name`), '开发实现');
  assert.equal(app.evaluate(`state.data.rules.some(r=>r.id==='generic-delivery-rule')`), true);
  assert.doesNotMatch(app.document.querySelector('#canvas')?.textContent || '', /角色不可用/);
}

test('copying a built-in template from the SOP catalog reloads the roles and rules it brought', async t => {
  const app = await adoptionApp(t);
  app.evaluate(`state.genericTemplateId='generic-delivery';`);
  await app.evaluate('adoptGenericTemplate()');
  assert.ok(app.router.calls.some(c => c.method === 'GET' && c.path === '/api/bootstrap'));
  assertAdoptedRolesResolve(app);
});

test('creating an SOP from a built-in template in the wizard reloads the roles and rules it brought', async t => {
  const app = await adoptionApp(t);
  app.evaluate('openSOPWizard()');
  const form = app.document.querySelector('#sopCreateForm');
  form.elements.name.value = '交付 SOP';
  form.elements.description.value = '带说明';
  await app.evaluate('createSOPFromWizard').call(null, {preventDefault() {}, currentTarget: form});
  assert.ok(app.router.calls.some(c => c.method === 'POST' && c.path === '/api/workflows/generic-delivery/clone'));
  assert.equal(app.evaluate('state.workflow.description'), '带说明');
  assertAdoptedRolesResolve(app);
});

test('duplicating a built-in template from the designer reloads the roles and rules it brought', async t => {
  const app = await adoptionApp(t);
  app.evaluate(`afPrompt=async({defaultValue}={})=>defaultValue||'交付 SOP - 副本'`);
  await app.evaluate(`cloneWorkflow('generic-delivery')`);
  assert.ok(app.router.calls.some(c => c.method === 'POST' && c.path === '/api/workflows/generic-delivery/clone'));
  assertAdoptedRolesResolve(app);
});

async function projectCatalogApp(t, lang) {
  const app = await loadApp({lang, hash: '/sops', routes: [{path: '/api/workflows', body: sampleBootstrap().workflows}]});
  t.after(app.close);
  return app;
}

test('the project card menu opens an independent draft in the same project', async t => {
  const app = await projectCatalogApp(t, 'en');
  const source = sampleBootstrap().workflows[0];
  app.router.post('/api/workflows/flow-1/clone', call => ({...source, ...call.body, status: 'draft', revision: 1}));
  const find = selector => app.document.querySelector(selector);
  find('[data-sop-menu="flow-1"]').click();
  const copy = find('#sopActionPopover [data-clone-workflow="flow-1"]');
  assert.match(copy?.textContent || '', /Copy as draft/);
  copy.click();
  assert.equal(find('#sopActionPopover').hidden, true);
  assert.match(find('#confirmMessage').textContent, /Atlas/);
  assert.equal(find('#confirmPromptInput').value, 'Delivery Flow - copy');
  find('#confirmPromptInput').value = 'Release candidate';
  find('#confirmOkBtn').click();
  await settle();
  find('#confirmPromptInput').value = 'Release team';
  find('#confirmOkBtn').click();
  await settle();

  const requests = app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/workflows/flow-1/clone');
  assert.equal(requests.length, 1);
  const {id} = requests[0].body;
  assert.ok(id);
  assert.notEqual(id, source.id);
  assert.deepEqual(requests[0].body, {id, name: 'Release candidate', owner: 'Release team', projectId: source.projectId});
  assert.equal(app.evaluate('state.currentView'), 'flow');
  assert.equal(app.evaluate('state.workflow.id'), id);
  assert.equal(app.evaluate('state.workflow.status'), 'draft');
  assert.equal(app.evaluate('flowReadOnly()'), false);
  assert.equal(app.evaluate('state.workflow.edges[0].target'), 'node-2');
  assert.equal(app.evaluate(`state.data.workflows.find(w=>w.id==='flow-1').name`), source.name);
  assert.equal(app.evaluate(`state.data.workflows.filter(w=>w.id==='${id}').length`), 1);
  assert.equal(app.router.calls.filter(c => c.path === '/api/bootstrap').length, 1, 'only the boot load fetched the shell');
});

test('copying a project LOOP does not discard pending edits to another LOOP', async t => {
  const app = await projectCatalogApp(t, 'zh');
  app.evaluate(`state.workflow={...state.workflow, id:'unsaved', name:'Local edits'};state.workflowDirty=true`);
  app.document.querySelector('[data-sop-menu="flow-1"]').click();
  app.document.querySelector('#sopActionPopover [data-clone-workflow="flow-1"]').click();
  assert.match(app.document.querySelector('.toast-item:last-child')?.textContent || '', /请先保存或放弃画布修改/);
  assert.equal(app.document.querySelector('#confirmModal').classList.contains('open'), false);
  assert.equal(app.evaluate('state.workflow.name'), 'Local edits');
  assert.equal(app.evaluate('state.workflowDirty'), true);
  assert.ok(!app.router.calls.some(c => c.path.endsWith('/clone')));
});

test('a copy that completes after editing starts stays in the catalog without replacing the canvas', async t => {
  const app = await projectCatalogApp(t, 'en');
  app.evaluate(`afPrompt=async({defaultValue})=>defaultValue`);
  app.router.post('/api/workflows/flow-1/clone', call => {
    app.evaluate(`state.workflow.name='Edited while copying';state.workflowDirty=true`);
    return {...call.body, nodes: [], edges: [], status: 'draft'};
  });
  await app.evaluate(`cloneWorkflow('flow-1')`);
  assert.equal(app.evaluate('state.workflow.name'), 'Edited while copying');
  assert.equal(app.evaluate('state.workflowDirty'), true);
  assert.equal(app.evaluate(`state.data.workflows.some(w=>w.name==='Delivery Flow - copy')`), true);
});

test('the adopted SOP stays open when the catalog reload fails', async t => {
  const app = await adoptionApp(t);
  app.router.get('/api/bootstrap', {status: 500, body: {error: 'boom'}});
  app.evaluate(`state.genericTemplateId='generic-delivery';`);
  await app.evaluate('adoptGenericTemplate()');
  const id = app.evaluate('state.workflow.id');
  assert.match(id, /^sop/);
  assert.equal(app.evaluate(`state.data.workflows.filter(w=>w.id==='${id}').length`), 1);
  assert.match(app.document.querySelector('#copyRoleNotice').textContent, /副本已保留.*开发实现/s);
  app.router.get('/api/bootstrap', () => ({...sampleBootstrap(), agents: [adoptedRole], rules: [adoptedRule]}));
  await app.document.querySelector('[data-reload-copy-roles]').onclick();
  assert.equal(app.document.querySelector('#copyRoleNotice').hidden, true);
  assertAdoptedRolesResolve(app);
});

// The AI assistant, another tab or another member can copy a LOOP without this
// page's copy handlers. The catalog list refresh brings in the copy, but its
// roles were created after this page loaded its role catalog.
function copiedElsewhereApp(t, agents) {
  return loadApp().then(app => {
    t.after(app.close);
    const copy = adoptedCopy({id: 'sop-copied-elsewhere', name: '交付 SOP', projectId: 'project-1'});
    app.evaluate(`state.projectFilter='project-1';state.data.workflows=[${JSON.stringify(copy)}];`);
    app.router.get('/api/bootstrap', () => ({...sampleBootstrap(), workflows: [copy], agents: [...sampleBootstrap().agents, ...agents], rules: [adoptedRule]}));
    return app;
  });
}
const bootstrapCalls = app => app.router.calls.filter(c => c.path === '/api/bootstrap').length;
async function rolesSettled(app) {
  for (let i = 0; i < 50 && app.evaluate('workflowRolesLoading()'); i++) await new Promise(resolve => setTimeout(resolve, 10));
  assert.equal(app.evaluate('workflowRolesLoading()'), false);
}

test('opening a LOOP copied outside the page loads its roles instead of calling them unavailable', async t => {
  const app = await copiedElsewhereApp(t, [adoptedRole]);
  const before = bootstrapCalls(app);
  app.evaluate(`openSOPDesigner('sop-copied-elsewhere')`);
  assert.match(app.document.querySelector('#canvas').textContent, /正在读取角色/);
  assert.doesNotMatch(app.document.querySelector('#canvas').textContent, /角色不可用/);
  await rolesSettled(app);
  assert.equal(bootstrapCalls(app), before + 1);
  assertAdoptedRolesResolve(app);
  assert.doesNotMatch(app.document.querySelector('#canvas').textContent, /正在读取角色/);
});

test('a role still missing after the reload is shown as unavailable and not fetched on every open', async t => {
  const app = await copiedElsewhereApp(t, []);
  const before = bootstrapCalls(app);
  app.evaluate(`openSOPDesigner('sop-copied-elsewhere')`);
  await rolesSettled(app);
  assert.match(app.document.querySelector('#canvas').textContent, /角色不可用/);
  app.evaluate(`switchView('sops');openSOPDesigner('sop-copied-elsewhere')`);
  await rolesSettled(app);
  assert.equal(bootstrapCalls(app), before + 1, 'the same missing roles are not reloaded again');
});

test('a late catalog response preserves the newer copied workflow and role list', async t => {
  const app = await loadApp();
  t.after(app.close);
  let releaseOlder;
  const older = new Promise(resolve => { releaseOlder = resolve; });
  let requestCount = 0;
  app.router.get('/api/bootstrap', () => (++requestCount === 1
    ? older
    : {...sampleBootstrap(), agents: [adoptedRole]}));
  app.evaluate(`state.data.workflows=[{id:'copy-a',revision:3},{id:'copy-b',revision:4}]`);
  const first = app.evaluate(`reloadCatalogAfterAdoption({id:'copy-a',revision:1})`);
  await app.evaluate(`reloadCatalogAfterAdoption({id:'copy-b',revision:1})`);
  releaseOlder({...sampleBootstrap(), agents: []});
  await first;
  assert.equal(app.evaluate(`state.data.workflows.map(w=>w.revision).join(',')`),'3,4');
  assert.equal(app.evaluate(`state.data.agents[0]?.id`),adoptedRole.id);
});
