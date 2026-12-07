import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('MCP lists published tool examples and opens local JSON import in the selected scope', async (t) => {
  const app=await loadApp({lang:'en'});
  t.after(app.close);
  app.evaluate(`
    state.mcpScope='project';
    state.mcpQuery='issue_read';
    state.mcpMarket=[{id:'docs',name:'Example MCP',toolExamples:['issue_read']}];
    renderMCPManagement();
  `);
  const details=app.document.querySelector('.mcp-catalog-entry details');
  assert.match(details.textContent,/Example tools.*issue_read/s);
  assert.match(details.textContent,/credential permissions/);
  const importButton=app.document.querySelector('#importMcpConfig');
  assert.equal(importButton.hidden,false);
  importButton.click();
  await settle();
  assert.equal(app.document.querySelector('#mcpJsonImport').open,true);
  assert.equal(app.document.activeElement.id,'mcpJsonInput');
  assert.equal(app.document.querySelector('#customMcpForm').elements.scope.value,'project');
});

test('MCP import accepts common formats, validates bad input, and saves HTTP configuration', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const parsed = app.evaluate(`
    mcpImportCandidates(mcpParseJSONText(\`\\\`\\\`\\\`json
      {"mcpServers":{"docs":{"type":"streamable-http","url":"[Docs](https://mcp.example.test/api)",
      "headers":{"Authorization":"Bearer x"},"timeoutSec":90}}}
    \\\`\\\`\\\`\`))[0]
  `);
  assert.equal(parsed.id, 'docs');
  assert.equal(parsed.transport, 'http');
  assert.equal(parsed.url, 'https://mcp.example.test/api');
  assert.equal(JSON.stringify(parsed.headers), JSON.stringify({ Authorization: 'Bearer x' }));
  assert.throws(() => app.evaluate(`mcpNormalizeImportedServer({id:'bad',transport:'stdio'})`), /缺少 command/);
  assert.throws(() => app.evaluate(`mcpImportStringMap({A:{}},'headers')`), /必须是字符串/);

  app.router.post('/api/mcp-servers/custom', (call) => ({
    ...call.body.server, id: call.body.server.id, scope: call.body.scope, projectId: call.body.projectId,
  }));
  app.evaluate(`openCustomMCPModal();mcpApplyImportedServer(${JSON.stringify(parsed)})`);
  const form = app.document.querySelector('#customMcpForm');
  form.elements.scope.value = 'project';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  const call = app.router.calls.find(c => c.path === '/api/mcp-servers/custom');
  assert.equal(call.method, 'POST');
  assert.equal(call.body.server.headers.Authorization, 'Bearer x');
  assert.equal(call.body.projectId, 'project-1');
});

test('failed stdio file upload keeps the saved configuration and retries against the same MCP', async (t) => {
  const app=await loadApp();
  t.after(app.close);
  const server={id:'project-1-local-tools',name:'Local tools',transport:'stdio',scope:'project',projectId:'project-1'};
  let attempts=0;
  app.router.post('/api/mcp-servers/custom',server);
  app.router.put('/api/mcp-servers',server);
  app.router.post('/api/mcp-servers/project-1-local-tools/files',()=>{
    if(++attempts===1)return {status:500,body:{error:'upload unavailable'}};
    return {...server,fileRefs:[{path:'server.js'}]};
  });
  app.evaluate(`openCustomMCPModal();mcpApplyImportedServer(mcpNormalizeImportedServer({id:'local-tools',name:'Local tools',transport:'stdio',command:'node'}))`);
  const form=app.document.querySelector('#customMcpForm');
  const pick=app.document.querySelector('#mcpFolderPick');
  Object.defineProperty(pick,'files',{value:[new app.window.File([''], 'server.js')]});
  const submit=()=>form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));
  submit();
  await settle(8);
  assert.equal(app.evaluate('state.editingMCPId'),server.id);
  assert.equal(app.evaluate(`state.data.mcpServers.some(item=>item.id==='project-1-local-tools')`),true);
  assert.ok(app.document.querySelector('#customMcpModal').classList.contains('open'));
  submit();
  await settle(8);
  assert.equal(attempts,2);
  assert.equal(app.router.calls.filter(call=>call.path==='/api/mcp-servers/custom').length,1);
  assert.equal(app.router.calls.find(call=>call.method==='PUT'&&call.path==='/api/mcp-servers').body.id,server.id);
  assert.equal(app.document.querySelector('#customMcpModal').classList.contains('open'),false);
});

test('generic LOOP requirements reflect credentials and installed MCPs, then clone through API', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const generic = {
    id: 'generic-delivery', name: '通用交付', description: 'standard', generic: true, version: 2,
    nodes: [{ id: 'mr', name: '发起 MR', type: 'agent' }, { id: 'gate', name: '验收', type: 'approval' }],
    requirements: [
      { key: 'gongfeng-git-token', nodeId: 'mr' },
      { key: 'tapd-mcp', nodeId: 'mr' },
      { key: 'gongfeng-mcp', nodeId: 'mr' },
    ],
  };
  app.router.post('/api/workflows/generic-delivery/clone', (call) => ({
    ...generic, ...call.body, generic: false, tags: ['generic-source:generic-delivery'],
  }));
  let executors = [{ kind: 'codex', name: 'Codex', configured: true }];
  app.router.post('/api/runs/preflight', () => ({
    workflowId: generic.id, responsibleUser: 'owner', repositories: [], executors,
    requirementChecks: [
      { key: 'gongfeng-git-token', nodeId: 'mr', status: 'pending' },
      { key: 'tapd-mcp', nodeId: 'mr', status: 'missing' },
      { key: 'gongfeng-mcp', nodeId: 'mr', status: 'configured' },
    ],
  }));
  await app.evaluate(`
    state.currentUser={id:1,loginName:'owner',isPlatformAdmin:false};
    state.data.users=[{id:1,loginName:'owner',gitHttpCredentialsConfigured:true}];
    state.mcpMarket=[{id:'market-gf',name:'Gongfeng',aliases:['gongfeng'],url:'https://gongfeng'}];
    state.data.mcpServers=[{id:'gf',scope:'project',projectId:'project-1',marketId:'market-gf'}];
    state.data.workflows=[${JSON.stringify(generic)}];
    state.sopScope='generic';
    openGenericTemplateModal('generic-delivery');
  `);
  const rows = app.document.querySelector('#genericTemplateRequirements').textContent;
  assert.match(rows, /执行器 · Codex.*已配置/s);
  assert.doesNotMatch(rows, /CodeBuddy/);
  assert.match(rows, /Git 访问令牌.*待核验/s);
  assert.match(rows, /TAPD MCP.*未配置/s);
  assert.match(rows, /工蜂 MCP.*已配置/s);
  assert.match(rows, /凭据核验身份.*owner/s);
  const sopHTML = app.evaluate(`({
    card:genericSOPCard(state.data.workflows[0]),
    chips:genericRequirementChips(state.data.workflows[0]),
    gongfeng:gongfengMCPInstalled(),
    tapd:tapdMCPInstalled(),
    node:workflowNodeName(state.data.workflows[0],'mr')
  })`);
  assert.match(sopHTML.card, /平台维护/);
  assert.doesNotMatch(sopHTML.card, /CodeBuddy/);
  assert.match(sopHTML.chips, /sop-badge tone-success[^>]*>.*Git 访问令牌/);
  assert.match(sopHTML.chips, /sop-badge tone-warn[^>]*>.*TAPD MCP/);
  assert.equal(sopHTML.gongfeng, true);
  assert.equal(sopHTML.tapd, false);
  assert.equal(sopHTML.node, '发起 MR');
  app.evaluate(`openGenericRequirementTarget('gongfeng-mcp')`);
  assert.equal(app.evaluate(`state.mcpQuery`), 'gongfeng');
  executors = [{ name: '', configured: false }];
  await app.evaluate(`openGenericTemplateModal('generic-delivery')`);
  assert.match(app.document.querySelector('#genericTemplateRequirements .req-row').textContent, /执行器.*未配置.*配置执行器/s);
  await app.evaluate(`adoptGenericTemplate()`);
  await settle(8);
  const clone = app.router.calls.find(c => c.path === '/api/workflows/generic-delivery/clone');
  assert.equal(clone.method, 'POST');
  assert.equal(clone.body.projectId, 'project-1');
  assert.equal(app.evaluate(`state.data.workflows[0].generic`), false);
});

test('runner cards expose runtime controls and persist limits, defaults, and auth mode', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const runner = {
    id: 'runner-local', name: 'Laptop', ownerUserId: 1, status: 'online', os: 'darwin', arch: 'arm64',
    runLimit: 10, lastSeenAt: new Date().toISOString(),
    runtimes: [{ provider: 'codex', status: 'online', authMode: 'local', version: '1.0' }],
  };
  app.router.put('/api/runners/runner-local/run-limit', { ...runner, runLimit: 250 });
  app.router.put('/api/runners/default', { message: 'default updated' });
  app.router.put('/api/runners/runtimes', { ok: true });
  app.router.delete('/api/runners/runner-local', { ok: true });
  app.router.post('/api/runners/bind-codes', { code: 'BIND123', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.get('/api/runners', [runner]);
  app.router.get('/api/runners/default', { runnerId: '', cloudPool: { configured: true, online: 2 } });
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.data.users=[{id:1,loginName:'owner',codexApiKeyConfigured:true}];
    state.runners=[${JSON.stringify(runner)}];state.defaultRunnerId='';state.cloudPool={configured:true,online:2};
    renderRunnersView();
  `);
  const list = app.document.querySelector('#runnersList');
  assert.match(list.textContent, /Laptop/);
  const limit = list.querySelector('[data-runner-run-limit]');
  assert.equal(limit.value, '10');
  assert.equal(limit.hasAttribute('max'), false);
  assert.match(list.querySelector('.runner-tip').dataset.tip, /失败、暂停、待确认.*空闲 1 小时.*释放名额.*自动恢复工作区/);
  assert.match(app.evaluate(`runnerConcurrencyLabel(state.runners[0])`), /最多同时运行 10 条/);
  limit.value = '250';
  limit.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(6);
  assert.deepEqual(app.router.calls.find(c => c.path.endsWith('/run-limit')).body, { runLimit: 250 });
  await app.evaluate(`setDefaultRunner('runner-local');setRunnerRuntimeAuth('runner-local','codex','personal')`);
  await settle(6);
  assert.ok(app.router.calls.some(c => c.method === 'PUT' && c.path === '/api/runners/default' && c.body.runnerId === 'runner-local'));
  assert.ok(app.router.calls.some(c => c.method === 'PUT' && c.path === '/api/runners/runtimes' && c.body.authMode === 'personal'));
  await app.evaluate(`toggleRunnerRuntime('runner-local','codex',false)`);
  assert.ok(app.router.calls.some(c => c.path === '/api/runners/runtimes' && c.body.status === 'disabled'));
  app.evaluate(`window.__removeRunner=removeRunner('runner-local')`);
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await app.evaluate(`window.__removeRunner`);
  assert.ok(app.router.calls.some(c => c.method === 'DELETE' && c.path === '/api/runners/runner-local'));
});

test('a runner owner can edit the root for new workspaces', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const endpoint = '/api/runners/laptop/workspace-root';
  app.router.get(endpoint, { path: '/Volumes/Old Workspace' });
  app.router.put(endpoint, { path: '/Volumes/New Workspace' });
  app.evaluate(`
    state.currentUser={id:1};
    state.runners=[
      {id:'laptop',name:'Laptop',ownerUserId:1,status:'online'},
      {id:'shared',name:'Another laptop',ownerUserId:2,status:'online'},
      {id:'offline',name:'Offline laptop',ownerUserId:1,status:'offline'}
    ];
    renderRunnersView();
  `);
  assert.equal(app.document.querySelector('[data-runner-workspace-root="shared"]'), null);
  assert.equal(app.document.querySelector('[data-runner-workspace-root="offline"]').disabled, true);
  app.document.querySelector('[data-runner-workspace-root="laptop"]').click();
  await settle(5);
  const input = app.document.querySelector('#confirmPromptInput');
  assert.equal(input.value, '/Volumes/Old Workspace');
  input.value = '/Volumes/New Workspace';
  app.document.querySelector('#confirmOkBtn').click();
  await settle(5);
  assert.deepEqual(app.router.calls.find(c => c.method === 'PUT' && c.path === endpoint)?.body, { path: '/Volumes/New Workspace' });
});

test('runner sharing saves multiple projects and offers project defaults for eligible machines', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const mine = {id: 'mine', name: 'Laptop', ownerUserId: 1, status: 'online', canUseInProject: true};
  const desktop = {id: 'desktop', name: 'Desktop', ownerUserId: 1, status: 'online', canUseInProject: true};
  const shared = {id: 'team', name: 'Team host', ownerUserId: 2, status: 'online', canUseInProject: true};
  let projectRunnerId = '';
  app.router.get('/api/runners?projectId=one', [mine, desktop, shared]);
  app.router.get('/api/runners?projectId=two', [{...mine, canUseInProject: false}]);
  app.router.get('/api/runners/default?projectId=one', () => ({
    runnerId: projectRunnerId || mine.id, personalRunnerId: mine.id, projectRunnerId,
  }));
  app.router.put('/api/runners/default?projectId=one', ({body}) => {
    projectRunnerId = body.runnerId;
    return { runnerId: projectRunnerId || mine.id };
  });
  app.router.put('/api/runners/desktop/run-limit', {id: desktop.id, name: desktop.name, ownerUserId: 1, status: 'online', runLimit: 25});
  app.router.get('/api/runners/default?projectId=two', { runnerId: '', personalRunnerId: mine.id, projectRunnerId: '' });
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='one';
    state.runnerBindCode={code:'fixture',expiresAt:'2099-01-01T00:00:00Z'};
    state.data.projects=[
      {id:'one',name:'One',ownerId:1},
      {id:'two',name:'Two',ownerId:2,members:[{userId:1,role:'member'}]},
      {id:'viewer',name:'Viewer',ownerId:2,members:[{userId:1,role:'viewer'}]},
    ];
  `);
  await app.evaluate('refreshRunners()');
  assert.match(app.document.querySelector('#runnerPoolStatus').textContent, /个人默认 · Laptop/);
  app.evaluate(`state.runners.find(r=>r.id==='mine').status='offline';renderRunnersView()`);
  assert.equal(app.document.querySelector('[data-set-project-default="mine"]').disabled, true);
  await app.evaluate('refreshRunners()');
  app.document.querySelector('[data-runner-share="mine"]').click();
  const projects = [...app.document.querySelectorAll('.runner-share-projects input')];
  assert.deepEqual(projects.map(box => box.value), ['one', 'two']);
  projects.forEach(box => box.click());
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  assert.deepEqual(app.router.calls.find(c => c.path === '/api/runners/mine/shared-projects').body, {projectIds: ['one', 'two']});
  assert.equal(app.document.querySelector('[data-runner-share="team"]'), null);
  await app.evaluate(`saveRunnerRunLimit('desktop','25')`);
  const ownerChoice = app.document.querySelector('[data-set-project-default="desktop"]');
  assert.ok(ownerChoice, 'an eligible owned machine offers the project default action');
  assert.equal(ownerChoice.textContent, '设为项目默认');
  ownerChoice.click();
  await settle();
  assert.equal(projectRunnerId, desktop.id);
  assert.equal(app.evaluate('state.personalDefaultRunnerId'), mine.id);
  assert.match(app.document.querySelector('#runnerPoolStatus').textContent, /此项目默认 · Desktop/);
  assert.equal(app.document.querySelector('[data-set-project-default="desktop"]'), null);

  app.document.querySelector('[data-set-project-default="team"]').click();
  await settle();
  assert.ok(app.router.calls.some(c => c.method === 'PUT' && c.path === '/api/runners/default' &&
    c.search === '?projectId=one' && c.body.runnerId === 'team'));

  await app.evaluate("state.projectFilter='two';refreshRunners()");
  assert.equal(app.document.querySelector('[data-set-project-default="team"]'), null);
  assert.equal(app.document.querySelector('[data-set-project-default="mine"]'), null);
  assert.equal(app.document.querySelector('#runnerPoolStatus').textContent, '在平台云端执行');
  assert.equal(app.document.querySelector('.runner-card.is-default'), null);
  assert.match(app.document.querySelector('.runner-card').textContent, /个人默认/);
});

test('execution machine cards control privileged sandboxes and require a compatible Runner', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const platform = {
    name: '平台执行机器（云端）', status: 'online', canEditLimit: true,
    allowPrivilegedSandbox: false,
  };
  const machines = [
    { id: 'own', name: 'Owned', ownerUserId: 1, runnerVersion: '0.13.2', allowPrivilegedSandbox: false },
    { id: 'shared', name: 'Shared', ownerUserId: 2, runnerVersion: '0.13.2', allowPrivilegedSandbox: true },
    { id: 'old', name: 'Old', ownerUserId: 1, runnerVersion: '0.13.1', allowPrivilegedSandbox: false },
  ];
  app.router.get('/api/runners', machines);
  app.router.get('/api/runners/default', () => ({ platformRunner: platform, minPrivilegedSandboxRunnerVersion: '0.13.2' }));
  app.router.put('/api/runners/platform/privileged-sandbox', ({ body }) => {
    platform.allowPrivilegedSandbox = body.allowed;
    return {};
  });
  app.router.put('/api/runners/own/privileged-sandbox', ({ body }) => {
    machines[0].allowPrivilegedSandbox = body.allowed;
    return {};
  });
  app.evaluate(`
    state.currentUser={id:1};
    state.runnerBindCode={code:'fixture',expiresAt:'2099-01-01T00:00:00Z'};
  `);
  await app.evaluate('refreshRunners()');
  const selector = '[data-runner-privileged-sandbox]';
  const control = (target) => app.document.querySelector(`[data-runner-privileged-sandbox="${target}"]`);
  const changes = () => app.router.calls.filter(call => call.method === 'PUT' && call.path.endsWith('/privileged-sandbox'));
  assert.equal(app.document.querySelectorAll(selector).length, 2);
  assert.equal(control('platform').checked, false);
  assert.equal(control('own').checked, false);
  assert.match(app.document.querySelector('#runnersList').children[2].textContent, /需升级 Runner/);
  control('platform').click();
  await settle(8);
  control('own').click();
  await settle(8);
  assert.equal(control('own').checked, true);
  control('own').click();
  await settle(8);
  assert.deepEqual(changes().map(call => [call.path, call.body.allowed]), [
    ['/api/runners/platform/privileged-sandbox', true],
    ['/api/runners/own/privileged-sandbox', true],
    ['/api/runners/own/privileged-sandbox', false],
  ]);
  assert.equal(control('platform').checked, true);
  assert.equal(control('own').checked, false);
  platform.canEditLimit = false;
  await app.evaluate('refreshRunners()');
  assert.equal(control('platform'), null);
});

test('platform runner card and auto assignment respect project and admin permissions', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const platform = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10, canEditLimit: true,
    cloudPool: true, cloudPoolOnline: 3, load: { runningRuns: 2, occupiedRuns: 4, queuedRuns: 1 },
  };
  const shared = [
    { id: 'team', name: 'Team machine', ownerUserId: 2, status: 'online', runnerVersion: '0.10.2',
      runLimit: 5, canUseInProject: true, load: { runningRuns: 1, occupiedRuns: 2, queuedRuns: 0 } },
    { id: 'old', name: 'Older machine', ownerUserId: 1, status: 'online', runnerVersion: '0.4.0', canUseInProject: true },
    { id: 'offline', name: 'Offline', ownerUserId: 1, status: 'offline', runnerVersion: '0.10.2', canUseInProject: true },
    { id: 'private', name: 'Private', ownerUserId: 1, status: 'online', runnerVersion: '0.10.2' },
  ];
  let mode = '';
  app.router.get('/api/runners', shared);
  app.router.get('/api/runners/default', () => ({
    runnerId: '', projectRunnerMode: mode, minRunnerVersion: '0.8.0', platformRunner: platform,
  }));
  app.router.put('/api/runners/default?projectId=write', ({ body }) => {
    mode = body.mode;
    return { runnerId: '', projectRunnerMode: mode };
  });
  app.router.put('/api/runners/platform/run-limit', ({ body }) => {
    platform.runLimit = body.runLimit;
    return platform;
  });
  app.evaluate(`
    state.currentUser={id:1};
    state.projectFilter='write';
    state.data.projects=[
      {id:'write',name:'Writable',ownerId:2,members:[{userId:1,role:'member'}]},
      {id:'read',name:'Read only',ownerId:2,members:[{userId:1,role:'viewer'}]},
    ];
    state.runnerBindCode={code:'fixture',expiresAt:'2099-01-01T00:00:00Z'};
  `);
  await app.evaluate('refreshRunners()');
  const section = app.document.querySelector('#platformRunnerSection');
  const platformHost = app.document.querySelector('#platformRunnerHost');
  const list = app.document.querySelector('#runnersList');
  const card = () => platformHost.firstElementChild;
  assert.equal(section.hidden, false);
  assert.match(section.querySelector('h2').textContent, /平台机器/);
  assert.equal(card().classList.contains('runner-platform-card'), true);
  assert.equal(card().querySelector('.harness-icon[data-icon="server"]') !== null, true);
  assert.match(card().textContent, /平台执行机器（云端）平台自带/);
  assert.match(card().textContent, /运行中 2 · 已占 4 \/ 10 · 排队 1 · 云端池 3 台在线/);
  assert.equal(card().querySelector('.runner-status').textContent, '在线');
  assert.equal(card().querySelector('.runner-runtime-list, [data-runner-share], [data-remove-runner], [data-runner-check-update]'), null);
  assert.equal(list.querySelector('.runner-platform-card'), null);
  assert.equal(app.document.querySelector('#runnerCount').textContent, String(shared.length));
  assert.match(list.children[0].textContent, /运行中 1 · 已占 2 \/ 5/);
  const limit = card().querySelector('[data-platform-run-limit]');
  assert.equal(limit.value, '10');
  limit.value = '';
  limit.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(8);
  const limitCall = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/runners/platform/run-limit');
  assert.deepEqual(limitCall.body, { runLimit: 0 });
  assert.match(card().textContent, /运行中 2 · 不限/);

  const poolStatus = app.document.querySelector('#runnerPoolStatus');
  const dispatchBar = app.document.querySelector('#runnerDispatchBar');
  const dispatchHint = app.document.querySelector('#runnerDispatchHint');
  const toggle = app.document.querySelector('#runnerAutoAssign');
  assert.ok(dispatchBar.contains(toggle) && dispatchBar.contains(poolStatus), 'auto-assign and pool status belong to the shared dispatch bar');
  assert.equal(app.document.querySelector('.runner-list-heading')?.contains(toggle), false, 'auto-assign is not scoped to available machines only');
  assert.ok(Boolean(dispatchBar.compareDocumentPosition(section) & app.window.Node.DOCUMENT_POSITION_FOLLOWING), 'dispatch bar precedes platform and available machine sections');
  assert.equal(dispatchHint.hidden, false);
  assert.match(dispatchHint.textContent, /平台机器.*可用机器/);
  assert.equal(toggle.hidden, false);
  toggle.click();
  await settle(8);
  assert.equal(toggle.getAttribute('aria-pressed'), 'true');
  assert.equal(dispatchBar.classList.contains('is-auto'), true);
  assert.match(poolStatus.textContent, /此项目 LOOP 自动分配 · 2 台在线机器可用/);
  toggle.click();
  await settle(8);
  assert.equal(toggle.getAttribute('aria-pressed'), 'false');
  assert.equal(dispatchBar.classList.contains('is-auto'), false);

  const platformDefaultBtn = () => card().querySelector('[data-runner-platform-default]');
  assert.equal(platformDefaultBtn().textContent, '设为项目默认');
  platformDefaultBtn().click();
  await settle(8);
  assert.match(card().textContent, /此项目默认/);
  assert.equal(platformDefaultBtn().textContent, '清除项目默认');
  assert.equal(poolStatus.textContent, '此项目默认 · 平台执行机器（云端）');
  platformDefaultBtn().click();
  await settle(8);
  assert.doesNotMatch(card().textContent, /此项目默认/);
  assert.equal(platformDefaultBtn().textContent, '设为项目默认');
  const preferences = app.router.calls.filter(c => c.method === 'PUT' && c.path === '/api/runners/default');
  assert.deepEqual(preferences.map(c => c.body), [{ mode: 'auto' }, { mode: '', runnerId: '' }, { mode: 'platform' }, { mode: '', runnerId: '' }]);
  assert.ok(preferences.every(c => c.search === '?projectId=write'));

  platform.canEditLimit = false;
  platform.status = 'offline';
  await app.evaluate(`state.projectFilter='read';refreshRunners()`);
  assert.equal(toggle.hidden, true);
  assert.equal(dispatchHint.hidden, true);
  assert.equal(card().querySelector('[data-runner-platform-default], [data-platform-run-limit]'), null);
  assert.match(card().textContent, /不限同时运行数/);
  assert.equal(card().querySelector('.runner-status').textContent, '离线');
});

test('runner connect and uninstall copy buttons work over plain HTTP, HTTPS, and manual-copy fallback', async (t) => {
  const app = await loadApp({ origin: 'http://10.0.0.8:8080' });
  t.after(app.close);
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.runnerBindCode={code:'BIND-HTTP-99',expiresAt:'2099-01-01T00:00:00Z'};
    renderRunnersView();
  `);
  const workspace = app.document.querySelector('#bindWorkspaceRoot');
  workspace.value = "/srv/agent's  workspaces";
  workspace.dispatchEvent(new app.window.Event('input'));
  app.document.querySelector('.runner-uninstall').open = true;

  const bindPre = app.document.querySelector('#bindCliCommand');
  const bindBtn = app.document.querySelector('#copyBindCommand');
  const uninstallPre = app.document.querySelector('#uninstallCliCommand');
  const uninstallBtn = app.document.querySelector('#copyUninstallCommand');
  const toastContainer = app.document.querySelector('#toastContainer');
  const expectedBind = bindPre.textContent.trim();
  const expectedUninstall = uninstallPre.textContent.trim();
  assert.match(expectedBind, /--server 'http:\/\/10\.0\.0\.8:8080' --token BIND-HTTP-99 --service/);
  assert.ok(expectedBind.endsWith(` --workspace '/srv/agent'"'"'s  workspaces'`));
  assert.match(expectedUninstall, /--uninstall/);

  // 1. Plain HTTP: isSecureContext is false and navigator.clipboard is absent.
  Object.defineProperty(app.window, 'isSecureContext', { configurable: true, value: false });
  Object.defineProperty(app.window.navigator, 'clipboard', { configurable: true, value: undefined });
  const execCalls = [];
  let execResult = true;
  app.document.execCommand = (command) => {
    const active = app.document.activeElement;
    execCalls.push({
      command,
      value: active?.value,
      selected: active?.value?.slice(active.selectionStart, active.selectionEnd),
      inBox: !!active?.closest?.('.runner-command-box'),
    });
    return execResult;
  };

  bindBtn.focus();
  bindBtn.click();
  assert.deepEqual(execCalls, [{ command: 'copy', value: expectedBind, selected: expectedBind, inBox: true }]);
  assert.equal(bindBtn.textContent, '已复制');
  assert.equal(bindBtn.classList.contains('copied'), true);
  assert.equal(app.document.querySelector('#runnersView textarea'), null);
  assert.equal(app.document.activeElement, bindBtn);
  assert.match(app.document.querySelector('#toastContainer').textContent, /已复制，10 分钟内有效/);

  uninstallBtn.focus();
  uninstallBtn.click();
  assert.equal(execCalls.length, 2);
  assert.equal(execCalls[1].value, expectedUninstall);
  assert.equal(execCalls[1].selected, expectedUninstall);
  assert.equal(uninstallBtn.textContent, '已复制');
  assert.equal(app.document.activeElement, uninstallBtn);
  assert.match(app.document.querySelector('#toastContainer').textContent, /已复制卸载命令/);

  // 2. When the browser also refuses execCommand('copy'), select the command text and prompt manual copy.
  execResult = false;
  for (const [button, label, command] of [
    [bindBtn, '复制命令', expectedBind],
    [uninstallBtn, '复制', expectedUninstall],
  ]) {
    button.classList.remove('copied');
    button.textContent = label;
    delete button.dataset.label;
    button.focus();
    const toastCount = toastContainer.childElementCount;
    button.click();
    assert.equal(button.textContent, label);
    assert.equal(button.classList.contains('copied'), false);
    assert.equal(app.document.activeElement, button);
    assert.equal(app.window.getSelection().toString().trim(), command);
    assert.equal(toastContainer.childElementCount, toastCount + 1);
    assert.equal(toastContainer.lastElementChild.querySelector('.toast-item-msg').textContent, '命令已选中，请按 Ctrl+C 或 ⌘+C 复制');
  }

  // 3. Secure context uses navigator.clipboard.writeText, and falls back to execCommand if writeText rejects.
  execResult = true;
  const clipboardWrites = [];
  let rejectClipboard = false;
  Object.defineProperty(app.window, 'isSecureContext', { configurable: true, value: true });
  Object.defineProperty(app.window.navigator, 'clipboard', {
    configurable: true,
    value: {
      writeText: async (value) => {
        if (rejectClipboard) throw new Error('NotAllowedError');
        clipboardWrites.push(value);
      },
    },
  });

  bindBtn.click();
  await settle(4);
  assert.deepEqual(clipboardWrites, [expectedBind]);
  assert.equal(bindBtn.textContent, '已复制');
  assert.equal(bindBtn.classList.contains('copied'), true);

  rejectClipboard = true;
  const beforeFallback = execCalls.length;
  uninstallBtn.classList.remove('copied');
  uninstallBtn.textContent = '复制';
  delete uninstallBtn.dataset.label;
  uninstallBtn.click();
  await settle(4);
  assert.equal(execCalls.length, beforeFallback + 1);
  assert.equal(execCalls.at(-1).value, expectedUninstall);
  assert.equal(uninstallBtn.textContent, '已复制');
});

test('runner plain-HTTP manual-copy fallback uses Vietnamese instructions without changing the command', async (t) => {
  const app = await loadApp({ lang: 'vi', origin: 'http://10.0.0.8:8080' });
  t.after(app.close);
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.runnerBindCode={code:'BIND-VI-99',expiresAt:'2099-01-01T00:00:00Z'};
    renderRunnersView();
  `);
  Object.defineProperty(app.window, 'isSecureContext', { configurable: true, value: false });
  Object.defineProperty(app.window.navigator, 'clipboard', { configurable: true, value: undefined });
  app.document.execCommand = () => false;
  const button = app.document.querySelector('#copyBindCommand');
  const command = app.document.querySelector('#bindCliCommand').textContent.trim();
  button.click();
  assert.equal(app.window.getSelection().toString().trim(), command);
  assert.equal(app.document.querySelector('#toastContainer .toast-item:last-child .toast-item-msg')?.textContent,
    'Đã chọn lệnh. Nhấn Ctrl+C hoặc ⌘+C để sao chép.');
  app.evaluate(`runnerCopyCommand(document.querySelector('#copyBindCommand'), 'unchanged', '', null)`);
  assert.equal(app.document.querySelector('#toastContainer .toast-item:last-child .toast-item-msg')?.textContent,
    'Sao chép thất bại. Hãy chọn văn bản và sao chép thủ công.');
});

test('runner copy reports failure when the uninstall command is hidden before the clipboard fallback', async (t) => {
  const app = await loadApp({ origin: 'https://runner.test' });
  t.after(app.close);
  app.evaluate('renderRunnersView()');
  const details = app.document.querySelector('.runner-uninstall');
  const button = app.document.querySelector('#copyUninstallCommand');
  const toasts = app.document.querySelector('#toastContainer');
  details.open = true;
  let rejectClipboard;
  const clipboardResult = new Promise((_, reject) => { rejectClipboard = reject; });
  Object.defineProperty(app.window, 'isSecureContext', { value: true });
  Object.defineProperty(app.window.navigator, 'clipboard', { value: { writeText: () => clipboardResult } });
  app.document.execCommand = () => false;

  // jsdom does not filter hidden text from the selection as Chromium does.
  const selection = app.window.getSelection();
  const selectionText = selection.toString.bind(selection);
  selection.toString = () => details.open ? selectionText() : '';

  const toastCount = toasts.childElementCount;
  button.click();
  details.open = false;
  rejectClipboard(new app.window.DOMException('Clipboard denied', 'NotAllowedError'));
  await settle();

  assert.equal(toasts.childElementCount, toastCount + 1);
  assert.equal(toasts.lastElementChild.querySelector('.toast-item-msg').textContent, '复制失败，请手动选择复制');
});

test('runner onboarding presets, isolated profile options, and bind-code refresh build exact commands', async (t) => {
  const app = await loadApp({ origin: 'https://runner.test' });
  t.after(app.close);
  let issuedCount = 0;
  app.router.post('/api/runners/bind-codes', () => {
    issuedCount += 1;
    return { code: `BIND-NEW-${issuedCount}`, expiresAt: '2099-01-01T00:00:00Z' };
  });
  app.evaluate(`
    state.currentUser = { id: 1, loginName: 'owner' };
    state.runners = [{ id: 'r1', name: 'agy-acc-1', ownerUserId: 1 }];
    state.runnerBindCode = { code: 'BIND-INIT-1', expiresAt: '2099-01-01T00:00:00Z' };
    renderRunnersView();
  `);

  const bindPre = app.document.querySelector('#bindCliCommand');
  const uninstallPre = app.document.querySelector('#uninstallCliCommand');
  assert.equal(
    bindPre.textContent.trim(),
    "curl -fsSL 'https://runner.test/runners/install.sh' | bash -s -- --server 'https://runner.test' --token BIND-INIT-1 --service"
  );

  app.document.querySelector('[data-runner-preset="multi"]').click();
  const multiCmd = bindPre.textContent.trim();
  assert.match(multiCmd, /--service --name 'agy-acc-2' --concurrency 4 --profile 'acc-2' --home '\/home\/ubuntu\/agy-profiles\/acc-2' --labels 'acc-2' --no-auto-update --workspace '\/home\/ubuntu\/agy-profiles\/acc-2\/workspace'/);
  assert.match(uninstallPre.textContent.trim(), /--uninstall --profile 'acc-2'$/);
  assert.equal(app.document.querySelector('#bindAdvancedDetails').open, true);

  app.document.querySelector('[data-runner-preset="debug"]').click();
  const debugCmd = bindPre.textContent.trim();
  assert.doesNotMatch(debugCmd, /--service/);
  assert.doesNotMatch(debugCmd, /--profile/);
  assert.match(debugCmd, /--labels 'debug' --no-auto-update$/);

  app.document.querySelector('#bindNoReuseSandbox').checked = true;
  app.document.querySelector('#bindNoReuseSandbox').dispatchEvent(new app.window.Event('change'));
  assert.match(bindPre.textContent.trim(), /--no-reuse-sandbox/);

  app.document.querySelector('#bindProfile').value = 'bad profile';
  app.document.querySelector('#bindProfile').dispatchEvent(new app.window.Event('input'));
  assert.equal(app.document.querySelector('#copyBindCommand').disabled, true);
  assert.equal(app.document.querySelector('#bindProfileError').hidden, false);

  app.document.querySelector('[data-runner-preset="standard"]').click();
  assert.equal(app.document.querySelector('#copyBindCommand').disabled, false);

  app.document.querySelector('#refreshBindCode').click();
  await settle(6);
  assert.equal(issuedCount, 1);
  assert.equal(app.document.querySelector('#bindToken').textContent, 'BIND-NEW-1');
});
