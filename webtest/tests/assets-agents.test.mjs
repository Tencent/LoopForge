import test from 'node:test';
import assert from 'node:assert/strict';
import { chooseOption, loadApp, settle } from '../lib/load-app.mjs';

test('asset catalog filters, opens, marks dirty, shares, saves, and deletes assets', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`afConfirm=async()=>true`);
  app.evaluate(`state.assetType='rules';state.ruleScope='project';state.assetQuery='style';switchView('rules');renderAssets()`);
  assert.match(app.document.querySelector('#assetList').textContent, /Code style/);
  app.evaluate(`state.assetQuery='missing';renderAssets()`);
  assert.match(app.document.querySelector('#assetList').textContent, /没有匹配/);

  app.evaluate(`state.assetQuery='';openAssetDetail('rule-1')`);
  const name = app.document.querySelector('#assetForm [name="name"]');
  name.value = 'Strict style';
  name.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.evaluate(`markAssetDirty()`);
  assert.equal(app.evaluate(`state.assetDirty`), true);
  app.router.put('/api/rules', (call) => ({ status: 200, body: call.body }));
  await app.evaluate(`toggleAssetShare('rule-1')`);
  assert.equal(app.evaluate(`state.data.rules[0].shared`), true);
  await app.evaluate(`toggleAssetShare('rule-1')`);
  assert.equal(app.evaluate(`state.data.rules[0].shared`), false);

  app.document.querySelector('#assetForm [name="content"]').value = '# Strict';
  app.document.querySelector('#assetForm [name="priority"]').value = '250';
  app.document.querySelector('#assetForm').dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(3);
  const save = app.router.calls.filter((c) => c.path === '/api/rules' && c.method === 'PUT').at(-1);
  assert.equal(save.body.name, 'Strict style');
  assert.equal(save.body.priority, 250);

  app.router.delete('/api/rules?id=rule-1', { ok: true });
  await app.evaluate(`deleteAsset('rule-1')`);
  assert.equal(app.evaluate(`state.data.rules.some(x=>x.id==='rule-1')`), false);
});

test('sandbox form saves Docker limits and privilege and clears them when omitted or disabled', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put(/^\/api\/sandboxes$/, (call) => ({ status: 200, body: call.body }));
  app.evaluate(`
    state.authRequired=true;
    state.currentUser={...state.currentUser,isGuest:false,isPlatformAdmin:false};
    state.assetType='sandboxes';
    state.selectedAsset='__new__';
    renderAssets();
  `);
  let form = app.document.querySelector('#assetForm');
  const readOnlyHelp = form.querySelector('.field-help[aria-label="容器根文件系统只读说明"]');
  const dockerFields = form.elements.readOnlyRootFS.closest('[data-sandbox-drivers="docker"]');
  const nativeFields = form.querySelector('[data-sandbox-drivers="native"]');
  let advanced = dockerFields.querySelector('details.sandbox-advanced');
  assert.deepEqual([...form.elements.driver.options].map((o) => [o.value, o.textContent]), [['docker', 'Docker'], ['native', '系统轻量隔离']]);
  assert.equal(dockerFields.hidden, false, 'a new sandbox starts as docker');
  assert.equal(nativeFields.hidden, true);
  assert.equal(advanced.open, false);
  assert.equal(advanced.querySelector('summary').textContent.trim(), '高级设置');
  for (const name of ['cpuCores', 'memoryMiB', 'storageMiB', 'privileged']) {
    assert.equal(form.elements[name].closest('details'), advanced);
  }
  assert.equal(form.elements.cpuCores.value, '');
  assert.equal(form.elements.memoryMiB.value, '');
  assert.equal(form.elements.storageMiB.value, '');
  chooseOption(form.elements.driver, 'native');
  assert.deepEqual([dockerFields.hidden, nativeFields.hidden], [true, false]);
  assert.equal(form.elements.cpuCores.disabled, true);
  assert.equal(form.elements.memoryMiB.disabled, true);
  assert.equal(form.elements.storageMiB.disabled, true);
  assert.equal(form.elements.privileged.disabled, true);
  assert.match(nativeFields.textContent, /系统轻量隔离直接使用执行机器上已安装的语言和工具/);
  assert.equal(form.elements.installScript, undefined);
  chooseOption(form.elements.driver, 'docker');
  assert.deepEqual([dockerFields.hidden, nativeFields.hidden], [false, true]);
  assert.equal(form.elements.cpuCores.disabled, false);
  assert.equal(form.elements.memoryMiB.disabled, false);
  assert.equal(form.elements.storageMiB.disabled, false);
  readOnlyHelp.click();
  const tooltip = app.document.querySelector('#huiTooltip:not([hidden])');
  assert.match(tooltip?.textContent ?? '', /缺少的 CLI 无法在容器内自动安装；工作区 \/workspace 仍可写/);
  assert.equal(form.elements.readOnlyRootFS.checked, false);
  advanced.querySelector('summary').click();
  assert.equal(advanced.open, true);
  assert.equal(form.elements.privileged.checked, false);
  assert.equal(form.elements.privileged.disabled, false);
  assert.equal(form.elements.privileged.closest('[data-sandbox-drivers]'), dockerFields);
  form.querySelector('.field-help[aria-label="特权模式说明"]').click();
  assert.match(app.document.querySelector('#huiTooltip:not([hidden])')?.textContent ?? '', /可能控制执行机器/);
  assert.equal(app.router.calls.some((c) => c.path === '/api/sandboxes' && c.method === 'PUT'), false);

  form.elements.id.value = 'sandbox-new';
  form.elements.name.value = 'Docker sandbox';
  form.elements.environment.value = '{"CI":"1"}';
  form.elements.dockerfileContent.value = 'FROM node:22\nCOPY packages.txt /tmp/\n';
  form.querySelector('[data-context-add]').click();
  form.querySelector('[data-context-path]').value = 'packages.txt';
  form.querySelector('[data-context-content]').value = 'git';
  form.elements.cpuCores.value = '1.25';
  form.elements.memoryMiB.value = '1536';
  form.elements.storageMiB.value = '8192';
  form.elements.readOnlyRootFS.checked = true;
  form.elements.privileged.checked = true;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  const sandbox = app.router.calls.find((c) => c.path === '/api/sandboxes' && c.method === 'PUT').body;
  assert.equal(sandbox.driver, 'docker');
  assert.deepEqual(sandbox.dockerfile, { content: 'FROM node:22\nCOPY packages.txt /tmp/\n', files: { 'packages.txt': 'git' } });
  assert.equal(sandbox.install, undefined);
  assert.equal(sandbox.readOnlyRootFS, true);
  assert.equal(sandbox.privileged, true);
  assert.equal(sandbox.cpuMillicores, 1250);
  assert.equal(sandbox.memoryMiB, 1536);
  assert.equal(sandbox.storageMiB, 8192);
  assert.deepEqual(sandbox.environment, { CI: '1' });

  app.evaluate(`state.assetDetailKey='';renderAssets()`);
  form = app.document.querySelector('#assetForm');
  advanced = form.querySelector('details.sandbox-advanced');
  assert.equal(advanced.open, false);
  assert.equal(form.elements.privileged.checked, true);
  assert.equal(form.elements.privileged.disabled, false);
  assert.equal(form.elements.cpuCores.value, '1.25');
  assert.equal(form.elements.memoryMiB.value, '1536');
  assert.equal(form.elements.storageMiB.value, '8192');
  form.elements.name.value = 'Docker sandbox renamed';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  const renamed = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').at(-1).body;
  assert.equal(renamed.name, 'Docker sandbox renamed');
  assert.equal(renamed.privileged, true);
  assert.equal(renamed.cpuMillicores, 1250);
  assert.equal(renamed.memoryMiB, 1536);
  assert.equal(renamed.storageMiB, 8192);

  form.elements.cpuCores.value = '0.001';
  const writesBeforeInvalid = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').length;
  form.requestSubmit();
  assert.equal(advanced.open, true, 'validation opens the section containing the invalid input');
  assert.equal(app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').length, writesBeforeInvalid);

  form.elements.privileged.checked = false;
  form.elements.cpuCores.value = '';
  form.elements.memoryMiB.value = '';
  form.elements.storageMiB.value = '';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  const cleared = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').at(-1).body;
  assert.equal(cleared.privileged, false);
  assert.equal(cleared.cpuMillicores, undefined);
  assert.equal(cleared.memoryMiB, undefined);
  assert.equal(cleared.storageMiB, undefined);

  assert.equal(form.elements.dependencyCache.disabled, true, 'a read-only root cannot use the cache');
  form.elements.readOnlyRootFS.click();
  assert.equal(form.elements.dependencyCache.disabled, false);
  form.elements.dependencyCache.click();
  form.requestSubmit();
  await settle(2);
  const cached = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').at(-1).body;
  assert.equal(cached.dependencyCache, true);
  form.elements.privileged.click();
  assert.equal(form.elements.dependencyCache.checked, false, 'enabling privilege clears the cache');
  assert.equal(form.elements.dependencyCache.disabled, true);

  app.evaluate(`state.selectedAsset='__new__';state.assetDetailKey='';renderAssets()`);
  form = app.document.querySelector('#assetForm');
  form.elements.cpuCores.value = '0.001';
  form.elements.memoryMiB.value = '128';
  form.elements.storageMiB.value = '4096';
  form.elements.privileged.checked = true;
  chooseOption(form.elements.driver, 'native');
  assert.equal(form.querySelector('[data-sandbox-drivers="native"]').hidden, false);
  form.elements.id.value = 'native-new';
  form.elements.name.value = 'Node tools';
  form.elements.environment.value = '{"JAVA_HOME":"/opt/jdk"}';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  const native = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT').at(-1).body;
  assert.equal(native.driver, 'native');
  assert.deepEqual(native.environment, { JAVA_HOME: '/opt/jdk' });
  assert.equal(native.install, undefined);
  assert.equal(native.dockerfile, undefined);
  assert.equal(native.cpuMillicores, undefined);
  assert.equal(native.memoryMiB, undefined);
  assert.equal(native.storageMiB, undefined);
  assert.equal(native.privileged, undefined);
  assert.equal(native.dependencyCache, undefined);

  app.evaluate(`
    state.data.sandboxes.push({id:'shared-docker',name:'Shared Docker',projectId:'other-project',shared:true,driver:'docker',privileged:true});
    state.selectedAsset='shared-docker';
    renderAssets();
  `);
  form = app.document.querySelector('#assetForm');
  assert.equal(form.elements.privileged.checked, true);
  assert.equal(form.elements.privileged.disabled, true);
  assert.equal(form.querySelector('button[type="submit"]'), null);
});

test('agent catalog search, presets, validation, persistence, clone, and delete update state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/executor-models', {
    codebuddy: { configured: true, models: [{ id: 'cb-model', name: 'CB model' }] },
    codex: { models: [] }, claude: { models: [] },
  });
  app.evaluate(`afConfirm=async()=>true;afPrompt=async({defaultValue}={})=>defaultValue||'Developer copy'`);
  app.evaluate(`switchView('agents');renderAgents();state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}];openAgentWizard()`);
  await settle();
  app.evaluate(`applyAgentPreset('developer')`);
  const form = app.document.querySelector('#agentForm');
  form.elements.executorId.value = 'codebuddy';
  form.elements.executorId.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  assert.equal(form.elements.name.value, '研发工程师');
  assert.match(form.elements.id.value, /^role-/);
  app.evaluate(`setAgentCreateStep(3)`);
  assert.match(app.document.querySelector('#agentCreateReview').textContent, /研发工程师|开发实现/);

  app.router.put('/api/agents', (call) => ({ status: 200, body: call.body }));
  await app.evaluate(`persistAgent($('#agentForm'))`);
  const created = app.router.calls.find((c) => c.path === '/api/agents' && c.method === 'PUT');
  assert.equal(created.body.name, '研发工程师');
  assert.equal(created.body.executorId, 'codebuddy');
  assert.equal(created.body.model, 'cb-model');
  assert.ok(app.evaluate(`state.data.agents.some(a=>a.name==='研发工程师')`));

  app.router.post('/api/agents/agent-1/clone', { id: 'agent-copy', projectId: 'project-1', name: 'Developer copy' });
  await app.evaluate(`cloneAgent('agent-1')`);
  assert.ok(app.evaluate(`state.data.agents.some(a=>a.id==='agent-copy')`));
  app.router.delete('/api/agents/agent-copy', { ok: true });
  await app.evaluate(`deleteAgent('agent-copy')`);
  assert.equal(app.evaluate(`state.data.agents.some(a=>a.id==='agent-copy')`), false);
});

test('role editor refreshes configured CLIs and preserves an unavailable saved executor', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  let complete;
  const delayed = new Promise(resolve => { complete = resolve; });
  const catalog = (models, configured = true) => ({
    codebuddy: { configured: false, models: [{ id: 'builtin' }], efforts: [] },
    claude: { models: [], efforts: [] },
    codex: { configured, customModel: true, models, efforts: [] },
  });
  app.router.get('/api/executor-models', () => delayed);
  app.evaluate(`
    state.data.executors=[
      {id:'codebuddy',name:'CodeBuddy'},{id:'codex',name:'Codex'},{id:'claude',name:'Claude Code'}
    ];
    openAgentWizard();
  `);
  const f = app.document.querySelector('#agentForm');
  const executor = f.elements.executorId;
  const status = app.document.querySelector('#agentExecutorStatus');
  const options = () => [...executor.options].map(option => [option.value, option.disabled]);
  assert.equal(executor.disabled, true);
  assert.deepEqual(options(), [['', false]]);
  assert.equal(executor.selectedOptions[0].text, '检查配置中…');
  assert.equal(status.hidden, true);
  complete(catalog([{ id: 'private/second', name: 'Second' }, { id: 'private/first', name: 'First' }]));
  await settle();
  assert.deepEqual(options(), [['', false], ['codex', false]]);
  assert.equal(status.hidden, true);
  f.elements.executorId.value = 'codex';
  f.elements.executorId.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  const menu = () => [...app.document.querySelectorAll('#agentModelPicker [role=option]')];
  assert.deepEqual(menu().map(row => row.dataset.id), ['private/second', 'private/first', '__custom__']);
  assert.equal(menu()[0].querySelector('.ai-model-name').textContent, 'Second');
  assert.equal(f.elements.executorId.value, 'codex');
  assert.equal(app.evaluate(`agentEffectiveModel($('#agentForm'))`), 'private/second');

  app.router.get('/api/executor-models', () => catalog([{ id: 'private/second', name: 'Renamed model' }]));
  app.evaluate(`openAgentWizard({id:'role-review',name:'Review',prompt:'Review changes',executorId:'codex',model:'private/second'})`);
  await settle();
  assert.deepEqual(menu().map(row => row.dataset.id), ['private/second', '__custom__']);
  assert.equal(app.document.querySelector('#agentModelPicker [data-model-label]').textContent, 'Renamed model');

  let refresh;
  app.router.get('/api/executor-models', () => new Promise(resolve => { refresh = resolve; }));
  app.evaluate(`
    const savedRole={...state.data.agents.find(role=>role.id==='agent-1'),prompt:'Review',executorId:'codex',model:'private/second',effort:'high'};
    state.data.agents=[savedRole];openAgentWizard(savedRole)
  `);
  await settle();
  assert.deepEqual(options(), [['', false], ['codex', true]]);
  refresh(catalog([{ id: 'private/second', name: 'Second' }], false));
  await settle();
  assert.deepEqual(options(), [['', false], ['codex', true]]);
  assert.match(executor.selectedOptions[0].text, /未配置/);
  assert.equal(status.hidden, false);
  assert.equal(status.textContent, '无可用执行器');
  assert.equal(app.document.querySelector('#agentModelPicker [data-model-toggle]').disabled, true);
  assert.equal(app.evaluate(`agentEffectiveModel($('#agentForm'))`), 'private/second');
  app.router.put('/api/agents', call => ({ status: 200, body: call.body }));
  await app.evaluate(`$('#agentForm').elements.name.value='Renamed';persistAgent($('#agentForm'))`);
  const saved = app.router.calls.find(call => call.path === '/api/agents' && call.method === 'PUT').body;
  assert.equal(saved.name, 'Renamed');
  assert.equal(saved.executorId, 'codex');
  assert.equal(saved.model, 'private/second');
  assert.equal(saved.effort, 'high');

  app.router.get('/api/executor-models', catalog([{ id: 'private/second' }], false));
  app.evaluate(`state.data.assistantDefaults={executor:'codex',model:'private/second'};openAgentWizard()`);
  await settle();
  assert.deepEqual(options(), [['', false]]);
  assert.equal(executor.value, '');
  assert.equal(executor.disabled, true);
  assert.equal(executor.selectedOptions[0].text, '无可用执行器');
  assert.equal(status.hidden, false);
  assert.equal(status.textContent, '运行时跟随责任人默认执行器');
  assert.equal(app.evaluate(`agentEffectiveModel($('#agentForm'))`), '');
  app.evaluate(`applyAgentPreset('developer');setAgentCreateStep(3)`);
  assert.match(app.document.querySelector('#agentCreateReview').textContent, /跟随责任人默认执行器/);
});

test('a new role saves the first model from the refreshed catalog', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const catalog = id => ({ codebuddy: { configured: true, models: [{ id }] }, codex: { models: [] }, claude: { models: [] } });
  app.router.get('/api/executor-models', catalog('retired-model'));
  app.router.put('/api/agents', call => ({ status: 200, body: call.body }));
  app.evaluate(`
    state.data.executors=[{id:"codebuddy",name:"CodeBuddy"}];
    state.data.assistantDefaults={executor:"codebuddy"};
    openAgentWizard();
  `);
  await settle();
  const model = () => app.evaluate(`agentEffectiveModel($('#agentForm'))`);
  assert.equal(model(), 'retired-model');
  app.document.querySelector('#agentModal .modal-close').click();

  let complete;
  app.router.get('/api/executor-models', () => new Promise(resolve => { complete = resolve; }));
  app.evaluate(`openAgentWizard(); applyAgentPreset('developer')`);
  await settle();
  assert.equal(model(), '');
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(app.router.calls.some(call => call.path === '/api/agents' && call.method === 'PUT'), false);
  app.evaluate(`setAgentCreateStep(3)`);
  complete(catalog('current-model'));
  await settle();
  assert.equal(model(), 'current-model');
  assert.match(app.document.querySelector('#agentCreateReview').textContent, /current-model/);
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(app.router.calls.find(call => call.path === '/api/agents' && call.method === 'PUT').body.model, 'current-model');
});

test('new roles can use the personal default or follow the responsible user', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/executor-models', {
    codebuddy: {models: []}, claude: {models: []},
    codex: {configured: true, models: [{id: 'preferred-role-model', name: 'Preferred role model'}]},
  });
  app.router.put('/api/agents', call => ({status: 200, body: call.body}));
  app.evaluate(`
    state.data.executors=[{id:"codex",name:"Codex"}];
    state.data.assistantDefaults={executor:"codex",model:"preferred-role-model"};
    openAgentWizard();
  `);
  await settle();
  const form = app.document.querySelector('#agentForm');
  assert.equal(form.elements.executorId.value, 'codex');
  assert.equal(app.evaluate(`agentEffectiveModel($('#agentForm'))`), 'preferred-role-model');

  form.elements.executorId.value = '';
  form.elements.executorId.dispatchEvent(new app.window.Event('change', {bubbles: true}));
  assert.equal(app.document.querySelector('#agentModelPicker [data-model-toggle]').disabled, true);
  app.evaluate(`applyAgentPreset('developer');setAgentCreateStep(3)`);
  await app.evaluate(`persistAgent($('#agentForm'))`);
  const saved = app.router.calls.find(call => call.path === '/api/agents' && call.method === 'PUT');
  assert.equal(saved.body.executorId, '');
  assert.equal(saved.body.model, '');
});

test('role effort picker follows each model and resets an unsupported level on model changes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const xhigh = { value:'xhigh', label:'超高 xhigh' };
  app.router.get('/api/executor-models', {
    codebuddy:{models:[],efforts:[]}, claude:{models:[],efforts:[]},
    codex:{configured:true,customModel:true,models:[{id:'reasoner',name:'Reasoner',efforts:[xhigh]}, {id:'plain',name:'Plain',efforts:[]}],efforts:[{value:'low',label:'低 low'},xhigh]},
  });
  app.evaluate(`
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}, {id:'codex',name:'Codex'}];
    openAgentWizard({id:'test-role',name:'Test',prompt:'Test',executorId:'codex',model:'reasoner',effort:'xhigh'});
  `);
  await settle();
  const choices = () => [...app.document.querySelectorAll('#agentEffortPicker [role=option]')].map(row=>row.dataset.id);
  assert.deepEqual(choices(), ['', 'xhigh']);
  assert.equal(app.document.querySelector('#agentEffortPicker [name="effort"]').value, 'xhigh');
  app.document.querySelector('#agentModelPicker [data-id="plain"]').click();
  assert.deepEqual(choices(), ['']);
  assert.equal(app.document.querySelector('#agentEffortPicker [name="effort"]').value, '');
});

test('a personal catalog does not rewrite an existing role effort during a name edit', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  let loaded;
  app.router.get('/api/executor-models', () => new Promise(resolve => { loaded = resolve; }));
  app.router.put('/api/agents', call => ({ status: 200, body: call.body }));
  app.evaluate(`
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}, {id:'codex',name:'Codex'}];
    openAgentWizard({id:'agent-1',name:'Developer',prompt:'Review',executorId:'codex',model:'reasoner',effort:'xhigh'});
  `);
  await settle();
  loaded({codex:{configured:true,customModel:true,models:[{id:'reasoner',name:'Reasoner',efforts:[]}],efforts:[]}});
  await settle();
  const picker = app.document.querySelector('#agentEffortPicker');
  assert.deepEqual([...picker.querySelectorAll('[role=option]')].map(item=>item.dataset.id), ['']);
  assert.equal(picker.querySelector('[data-model-label]').textContent, 'xhigh');
  await app.evaluate(`
    $('#agentForm').elements.name.value='Renamed';
    persistAgent($('#agentForm'));
  `);
  const saved = app.router.calls.find(call=>call.path==='/api/agents'&&call.method==='PUT').body;
  assert.equal(saved.name, 'Renamed');
  assert.equal(saved.effort, 'xhigh');
});

test('role editor checks executors against the current project default machine', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/executor-models', (call) => ({
    codebuddy: { configured: false, models: [] },
    codex: { configured: call.search === '?projectId=project-1', models: [{ id: 'gpt-project' }], efforts: [] },
    claude: { configured: false, models: [] },
  }));
  app.evaluate(`state.data.executors=[{id:'codebuddy',name:'CodeBuddy'},{id:'codex',name:'Codex'}]`);
  app.evaluate(`state.projectFilter='project-1';switchView('agents');renderAgents();openAgentWizard()`);
  await settle(3);
  const requests = () => app.router.calls.filter((c) => c.path === '/api/executor-models').map((c) => c.search);
  assert.deepEqual(requests(), ['?projectId=project-1']);
  const options = () => [...app.document.querySelector('#agentForm').elements.executorId.options].map((o) => o.value);
  assert.ok(options().includes('codex'), `project options: ${options()}`);

  app.evaluate(`closeAgentWizard();state.projectFilter='';openAgentWizard()`);
  await settle(3);
  assert.deepEqual(requests(), ['?projectId=project-1', '']);
  assert.equal(options().includes('codex'), false, 'the personal scope must not reuse the project catalog');
});

test('adding an artifact keeps unsaved loop and review settings of the role', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/executor-models', { codebuddy: { configured: true, models: [{ id: 'cb-model', name: 'CB model' }] } });
  app.evaluate(`switchView('agents')`);
  await settle();
  app.evaluate(`
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}];
    const role={id:'role-gov',name:'Gov',projectId:state.projectFilter,prompt:'Fix it',executorId:'codebuddy',model:'cb-model',
      loop:{enabled:false,maxIterations:3,exitCondition:'all_gates_pass',onExhausted:'fail'},artifactOutputs:[],verification:[]};
    state.data.agents=[role];openAgentWizard(role);
  `);
  await settle();
  const form = app.document.querySelector('#agentForm');
  const set = (name, value) => {
    const el = form.elements[name];
    if (el.type === 'checkbox') el.checked = value; else el.value = value;
    el.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    el.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  };
  set('loopEnabled', true);
  set('loopMaxIterations', '2');
  set('loopOnExhausted', 'human');
  set('loopFeedbackPrompt', 'only fix {{feedback}}');
  set('interventionAfter', true);
  app.document.querySelector('#agentAddArtifact').click();
  await settle();
  // The panel was re-rendered; the switches still show what was chosen.
  assert.equal(form.elements.loopEnabled.checked, true);
  assert.equal(form.elements.loopMaxIterations.value, '2');
  assert.equal(form.elements.loopOnExhausted.value, 'human');
  assert.equal(form.elements.loopFeedbackPrompt.value, 'only fix {{feedback}}');
  assert.equal(form.elements.interventionAfter.checked, true);
  form.querySelector('[data-artifact-row="0"] [data-ak="path"]').value = 'plan.md';
  form.querySelector('[data-artifact-row="0"] [data-ak="path"]').dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.router.put('/api/agents', (call) => ({ status: 200, body: call.body }));
  await app.evaluate(`persistAgent($('#agentForm'))`);
  const saved = app.router.calls.find((c) => c.path === '/api/agents' && c.method === 'PUT').body;
  assert.equal(saved.loop.enabled, true);
  assert.equal(saved.loop.maxIterations, 2);
  assert.equal(saved.loop.onExhausted, 'human');
  assert.equal(saved.loop.feedbackPrompt, 'only fix {{feedback}}');
  assert.ok(saved.interventions.some((x) => x.stage === 'after_execution'));
  assert.equal(saved.artifactOutputs[0].path, 'plan.md');
});

test('platform roles are read-only for project members and can be copied', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/executor-models', { codebuddy: { configured: true, models: [{ id: 'cb-model', name: 'CB model' }] } });
  app.evaluate(`switchView('agents')`);
  await settle();
  app.evaluate(`
    state.currentUser={...(state.currentUser||{}),id:7,loginName:'member',isPlatformAdmin:false};
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}];
    const role={id:'platform-role',name:'Platform',projectId:'',prompt:'shared',executorId:'codebuddy',model:'cb-model'};
    state.data.agents=[role];openAgentWizard(role);
  `);
  await settle();
  assert.equal(app.document.querySelector('#agentSave').hidden, true);
  assert.equal(app.document.querySelector('#agentClone').hidden, false);
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(app.router.calls.some((c) => c.path === '/api/agents' && c.method === 'PUT'), false);
  assert.equal(app.evaluate(`state.data.agents[0].projectId`), '');
  app.evaluate(`state.currentUser.isPlatformAdmin=true;openAgentWizard(state.data.agents[0])`);
  await settle();
  assert.equal(app.document.querySelector('#agentSave').hidden, false);
});

test('role sharing shows the bound project skills and explains withdrawal from both entry points', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/agents/rollout', (call) => ({
    id: 'rollout', projectId: 'project-1', name: 'Rollout', prompt: 'Review',
    skills: ['pending-skill'], shared: false,
  }));
  app.router.get('/api/skills', [{ id: 'pending-skill', projectId: 'project-1', name: '发布检查' }]);
  app.router.put('/api/agents', (call) => call.body);
  app.evaluate(`
    state.data.skills.push({id:'pending-skill',projectId:'project-1',name:'发布检查'});
    const rollout={id:'rollout',projectId:'project-1',name:'Rollout',prompt:'Review',skills:['pending-skill']};
    state.data.agents.push(rollout);
    openAgentWizard(rollout);
    afConfirm=async options=>{window.__sharingConfirmation=options;return false};
  `);
  const sharing = app.document.querySelector('#agentForm .as-role-sharing');
  assert.match(sharing.querySelector('[data-role-share-skills]').textContent, /将一并共享「发布检查」/);
  assert.match(sharing.querySelector('[data-role-share-loading]').textContent, /项目对话、个人对话和定时任务.*SKILL\.md/);
  assert.match(sharing.querySelector('[data-role-share-unshare]').textContent, /技能会继续加载/);

  const skill = app.document.querySelector('#agentForm [name="skills"][value="pending-skill"]');
  skill.checked = false;
  skill.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  assert.match(sharing.querySelector('[data-role-share-skills]').textContent, /当前没有绑定本项目技能/);

  await app.evaluate(`toggleShare('agent','rollout')`);
  const confirm = app.evaluate(`window.__sharingConfirmation.message`);
  assert.match(confirm, /将一并共享「发布检查」/);
  assert.match(confirm, /技能会继续加载/);
  assert.equal(app.router.calls.some((call) => call.method === 'PUT' && call.path === '/api/agents'), false);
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
    runnerBindingsEnabled=true;
    state.projectFilter='p1';
    state.data.executors=[{id:"codex",name:"Codex",kind:"codex"}];
    state.data.agents=[{id:"dev",name:"Dev",projectId:"p1",prompt:"x",executorId:"codex",model:"gpt-5"}];
  `);
  const open = async () => { app.evaluate(`openAgentWizard(state.data.agents[0],1,{loaded:true})`); await settle(); };
  const pick = async (id) => {
    app.evaluate(`(()=>{const s=$('#agentForm').elements.executionRunnerId;s.value=${JSON.stringify(id)};s.dispatchEvent(new Event('change'))})()`);
    await settle();
  };
  const puts = () => app.router.calls.filter((call) => call.path === '/api/agents' && call.method === 'PUT');

  await open();
  await pick('m-codex');
  await app.evaluate(`persistAgent($('#agentForm'))`);
  assert.equal(puts().length, 1);
  assert.equal(puts()[0].body.executionRunnerId, 'm-codex');
  assert.equal(puts()[0].body.executorId, 'codex');

  await open();
  await pick('m-claude');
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
    runnerBindingsEnabled=true;
    state.projectFilter='p1';
    state.data.executors=[{id:"codex",name:"Codex",kind:"codex"}];
    state.data.agents=[{id:"dev",name:"Dev",projectId:"p1",prompt:"x",executorId:"codex",model:"gpt-5"}];
    openAgentWizard(state.data.agents[0],1,{loaded:true});
  `);
  await settle();
  const executor = () => app.document.querySelector('#agentForm [name="executorId"]');
  assert.equal(executor().value, 'codex');
  app.evaluate(`(()=>{const s=$('#agentForm').elements.executionRunnerId;s.value='m-codex';s.dispatchEvent(new Event('change'))})()`);
  await settle();
  assert.equal(executor().disabled, true);
  executor().value = '';
  complete();
  await settle();
  assert.equal(executor().value, '');
  assert.equal(executor().disabled, false);
});
