import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const pickRunner = (app, selector, id) => app.evaluate(`(()=>{const s=document.querySelector(${JSON.stringify(selector)});s.value=${JSON.stringify(id)};s.dispatchEvent(new Event('change',{bubbles:true}));s.dispatchEvent(new Event('input',{bubbles:true}))})()`);

test('role and LOOP step machine pickers load the machines shared with their project', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/runners?projectId=one', [
    { id: 'personal', name: 'Personal machine', status: 'online' },
    { id: 'shared', name: 'Team machine', status: 'online', canUseInProject: true },
    { id: 'idle', name: 'Idle machine', status: 'offline', canUseInProject: true },
  ]);
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='one';
    state.data.projects=[{id:'one', name:'One', ownerId:1}];
    state.workflow={id:'bound',projectId:'one',nodes:[{id:'script',name:'Script',type:'script'}],edges:[]};
    state.selectedNode='script';
    renderProperties();
    openAgentWizard({id:'role',name:'Role',projectId:'one',prompt:'Write',executionRunnerId:'shared'});
  `);
  await settle(5);
  const role = app.document.querySelector('#agentForm [name="executionRunnerId"]');
  assert.equal(role.closest('label').hidden, false);
  assert.equal(role.value, 'shared');
  assert.deepEqual([...role.options].map(option => option.value), ['', 'shared', 'idle']);
  assert.match(role.options[2].textContent, /离线/);
  const node = app.document.querySelector('#flowExecutionRunner');
  node.value = 'shared';
  node.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(app.evaluate('state.workflow.nodes[0].executionRunnerId'), 'shared');
});

test('a generic template role does not offer an execution machine', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/runners?projectId=one', [
    { id: 'shared', name: 'Team machine', status: 'online', canUseInProject: true },
  ]);
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='one';
    state.workflow={id:'generic',projectId:'one',generic:true,nodes:[{id:'script',name:'Script',type:'script'}],edges:[]};
    state.selectedNode='script';
    renderProperties();
    openAgentWizard({id:'role',name:'Role',projectId:'one',prompt:'Write'},1,{loaded:true});
  `);
  await settle(3);
  assert.equal(app.document.querySelector('#flowExecutionRunner'), null);
  assert.equal(app.document.querySelector('#agentForm [name="executionRunnerId"]').closest('label').hidden, true);
});

test('changing only the role machine checks whether that machine enables the CLI', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/runners?projectId=p1', [
    { id: 'm-codex', name: 'Codex box', status: 'online', canUseInProject: true, runtimes: [{ provider: 'codex', status: 'online' }] },
    { id: 'm-claude', name: 'Claude box', status: 'online', canUseInProject: true, runtimes: [{ provider: 'claude-code', status: 'online' }] },
  ]);
  // The editor has no Codex key; the responsible user's credentials apply at run time.
  app.router.get(/^\/api\/executor-models/, (call) => {
    const runner = new URLSearchParams(call.url.search).get('runnerId');
    return { codebuddy: { models: [] }, claude: { models: [] }, codex: { configured: false, runnerDisabled: runner === 'm-claude', models: [] } };
  });
  app.router.put('/api/agents', (call) => ({ status: 200, body: call.body }));
  app.evaluate(`
    state.projectFilter='p1';
    state.data.executors=[{id:"codex",name:"Codex",kind:"codex"}];
    state.data.agents=[{id:"dev",name:"Dev",projectId:"p1",prompt:"x",executorId:"codex",model:"gpt-5"}];
  `);
  const open = async () => { app.evaluate(`openAgentWizard(state.data.agents[0],1,{loaded:true})`); await settle(); };
  const puts = () => app.router.calls.filter((call) => call.path === '/api/agents' && call.method === 'PUT');

  await open();
  pickRunner(app, '#agentForm [name="executionRunnerId"]', 'm-codex');
  await settle();
  assert.ok(app.router.calls.some((call) => call.path.startsWith('/api/executor-models') && new URLSearchParams(call.url.search).get('runnerId') === 'm-codex'));
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(puts().length, 1);
  assert.equal(puts()[0].body.executionRunnerId, 'm-codex');
  assert.equal(puts()[0].body.executorId, 'codex');

  await open();
  pickRunner(app, '#agentForm [name="executionRunnerId"]', 'm-claude');
  await settle();
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(puts().length, 1);
  assert.match(app.document.body.textContent, /所选执行机器未启用这个 CLI/);
});

test('the role CLI picker waits for the new machine and keeps the current choice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/runners?projectId=p1', [
    { id: 'm-codex', name: 'Codex box', status: 'online', canUseInProject: true, runtimes: [{ provider: 'codex', status: 'online' }] },
  ]);
  const catalog = { codebuddy: { models: [] }, claude: { models: [] }, codex: { configured: true, models: [{ id: 'gpt-5' }] } };
  let complete;
  app.router.get(/^\/api\/executor-models/, (call) => new URLSearchParams(call.url.search).get('runnerId')
    ? new Promise((resolve) => { complete = () => resolve(catalog); })
    : catalog);
  app.evaluate(`
    state.projectFilter='p1';
    state.data.executors=[{id:"codex",name:"Codex",kind:"codex"}];
    state.data.agents=[{id:"dev",name:"Dev",projectId:"p1",prompt:"x",executorId:"codex",model:"gpt-5"}];
    openAgentWizard(state.data.agents[0],1,{loaded:true});
  `);
  await settle();
  const executor = () => app.document.querySelector('#agentForm [name="executorId"]');
  assert.equal(executor().value, 'codex');
  pickRunner(app, '#agentForm [name="executionRunnerId"]', 'm-codex');
  await settle();
  assert.equal(executor().disabled, true);
  executor().value = '';
  complete();
  await settle();
  assert.equal(executor().value, '');
  assert.equal(executor().disabled, false);
});

test('a LOOP step warns when its machine does not enable the role CLI', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/runners?projectId=one', [
    { id: 'codex-box', name: 'Codex box', status: 'online', canUseInProject: true, runtimes: [{ provider: 'codex', status: 'online' }] },
    { id: 'claude-box', name: 'Claude box', status: 'online', canUseInProject: true, runtimes: [{ provider: 'claude-code', status: 'online' }] },
  ]);
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='one';
    state.data.projects=[{id:'one', name:'One', ownerId:1}];
    state.data.executors=[{id:'codex',name:'Codex',kind:'codex'},{id:'claude',name:'Claude Code',kind:'claude-code'}];
    state.data.agents=[{id:'dev',name:'Dev',projectId:'one',prompt:'x',executorId:'codex',model:'gpt-5'}];
    state.workflow={id:'bound',projectId:'one',nodes:[{id:'dev',name:'Dev',type:'agent',agentId:'dev'}],edges:[]};
    state.selectedNode='dev';
    renderProperties();
  `);
  await settle(5);
  const warning = () => app.document.querySelector('#flowExecutionRunnerWarning');
  assert.equal(warning().hidden, true);
  pickRunner(app, '#flowExecutionRunner', 'claude-box');
  await settle(3);
  assert.equal(warning().hidden, false);
  assert.match(warning().textContent, /角色「Dev」使用 Codex，但「Claude box」未启用该 CLI/);
});

test('a requirement can pick a project machine, keep it, and clear it', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const issue = { id: 'req-1', projectId: 'one', number: 1, title: 'Pinned', description: '', status: 'todo', priority: 'medium', source: 'local', repositoryIds: [], executionRunnerId: 'shared' };
  app.router.get('/api/runners?projectId=one', [
    { id: 'personal', name: 'Personal machine', status: 'online' },
    { id: 'shared', name: 'Team machine', status: 'online', canUseInProject: true },
    { id: 'gpu', name: 'GPU machine', status: 'online', canUseInProject: true },
  ]);
  app.router.get('/api/runners?projectId=two', [
    { id: 'other', name: 'Other machine', status: 'online', canUseInProject: true },
  ]);
  app.router.put('/api/issues', (call) => ({ ...issue, ...call.body }));
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='one';
    state.data.projects=[{id:'one',name:'One',ownerId:1},{id:'two',name:'Two',ownerId:1}];
    state.data.issues=[${JSON.stringify(issue)}];
    openIssue(state.data.issues[0]);
  `);
  await settle(4);
  const select = app.document.querySelector('#issueForm [name="executionRunnerId"]');
  assert.equal(select.value, 'shared');
  assert.deepEqual([...select.options].map((option) => option.value), ['', 'shared', 'gpu']);
  assert.match(select.options[0].textContent, /跟随 LOOP/);
  const puts = () => app.router.calls.filter((call) => call.path === '/api/issues' && call.method === 'PUT');

  app.document.querySelector('#issueForm button[type="submit"]').click();
  await settle(3);
  assert.equal(puts().at(-1).body.executionRunnerId, 'shared');

  app.evaluate(`openIssue(state.data.issues[0])`);
  await settle(4);
  pickRunner(app, '#issueForm [name="executionRunnerId"]', 'gpu');
  app.document.querySelector('#issueForm button[type="submit"]').click();
  await settle(3);
  assert.equal(puts().at(-1).body.executionRunnerId, 'gpu');

  app.evaluate(`openIssue(state.data.issues[0])`);
  await settle(4);
  pickRunner(app, '#issueForm [name="executionRunnerId"]', '');
  app.document.querySelector('#issueForm button[type="submit"]').click();
  await settle(3);
  assert.equal(puts().at(-1).body.executionRunnerId, '');

  // Moving the requirement to another project offers that project's machines only.
  app.evaluate(`openIssue(state.data.issues[0])`);
  await settle(4);
  const project = app.document.querySelector('#issueForm [name="projectId"]');
  project.value = 'two';
  project.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(4);
  assert.equal(select.value, '');
  assert.deepEqual([...select.options].map((option) => option.value), ['', 'other']);
});
