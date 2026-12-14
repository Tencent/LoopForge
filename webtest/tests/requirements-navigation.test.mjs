import test from 'node:test';
import assert from 'node:assert/strict';
import { chooseOption, loadApp, sampleBootstrap, settle } from '../lib/load-app.mjs';

test('requirements show loading, retry and a preserved snapshot instead of false zeros', async t => {
  const { issues, tasks, runs, ...shell } = sampleBootstrap();
  issues[0].status = 'backlog';
  let finish;
  const request = new Promise(resolve => { finish = resolve; });
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell },
    { path: '/api/issues', body: () => request },
    { path: '/api/tasks', body: tasks },
    { path: '/api/runs', body: runs },
  ] });
  t.after(app.close);
  const status = app.document.querySelector('#issueLoadStatus');
  const board = app.document.querySelector('#issueBoard');
  assert.equal(status.hidden, true);
  assert.equal(board.getAttribute('aria-busy'), 'true');
  const loading = board.querySelector('.issue-table-empty.is-loading[role="status"]');
  assert.match(loading.textContent, /正在加载需求/);
  assert.match(loading.textContent, /右上角刷新/);
  assert.ok(board.querySelector('.issue-table-head'), 'the table keeps its header while loading');
  assert.doesNotMatch(board.textContent, /当前项目还没有需求/);
  assert.match(app.document.querySelector('#projectContextMetrics').textContent, /—/);

  finish({ status: 503, body: { error: 'Temporary failure' } });
  await settle();
  const failed = board.querySelector('.issue-table-empty.is-error[role="alert"]');
  assert.match(failed.textContent, /无法加载需求/);
  assert.match(failed.textContent, /Temporary failure/);
  assert.equal(status.hidden, true);
  assert.doesNotMatch(board.textContent, /当前项目还没有需求/);
  assert.match(app.document.querySelector('#projectContextMetrics').textContent, /—/);

  app.router.get('/api/issues', issues);
  failed.querySelector('[data-issue-retry]').click();
  await settle();
  assert.equal(status.hidden, true);
  assert.match(board.querySelector('.issue-status-cell').textContent, /待规划/);
  assert.ok(board.querySelector('.issue-stage-cell'));
  chooseOption(app.document.querySelector('#issueStatusFilter'), 'backlog');
  app.router.get('/api/issues', { error: 'Temporary failure' }, 503);
  app.document.querySelector('#refreshIssues').click();
  await settle();
  const retry = status.querySelector('[data-issue-retry]');
  assert.equal(retry.hidden, false);
  assert.match(status.textContent, /显示上次加载的需求（\d{2}:\d{2}）/);
  assert.match(board.textContent, /Improve dashboard/);
  assert.equal(app.document.querySelector('#issueStatusFilter').value, 'backlog');

  chooseOption(app.document.querySelector('#issueStatusFilter'), 'done');
  assert.match(board.textContent, /没有符合筛选条件的需求/);
  board.querySelector('[data-issue-empty-action="clear"]').click();
  assert.equal(app.document.querySelector('#issueStatusFilter').value, '');
  assert.match(board.textContent, /Improve dashboard/);

  app.router.get('/api/issues', null).get('/api/tasks', null).get('/api/runs', null);
  retry.click();
  await settle();
  assert.equal(status.hidden, true);
  assert.match(board.textContent, /当前项目还没有需求/);
  assert.ok(board.querySelector('[data-issue-empty-action="create"]'));
});

test('a requirement refresh during an older read reloads, and older snapshots never replace newer ones', async t => {
  const { issues, tasks, runs, ...shell } = sampleBootstrap();
  const reads = [];
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell },
    { path: '/api/issues', body: () => new Promise(resolve => reads.push(resolve)) },
    { path: '/api/tasks', body: tasks },
    { path: '/api/runs', body: runs },
  ] });
  t.after(app.close);
  const board = app.document.querySelector('#issueBoard');
  assert.equal(reads.length, 1);

  // A change (sync finished, requirement saved) asks for a refresh while the first read is still open.
  const followUp = app.evaluate('refreshIssues()');
  assert.equal(reads.length, 1, 'the second read waits for the first');
  reads[0]([]);
  await settle();
  assert.equal(reads.length, 2, 'the queued refresh issues a new read');
  reads[1](issues);
  await followUp;
  await settle();
  assert.match(board.textContent, /Improve dashboard/);

  // A slower response from an earlier request must not bring back an empty list.
  const older = app.evaluate('issueSnapshotTicket()');
  const newer = app.evaluate('issueSnapshotTicket()');
  assert.equal(app.evaluate(`applyIssueSnapshot(${newer},{issues:${JSON.stringify(issues)}})`), true);
  assert.equal(app.evaluate(`applyIssueSnapshot(${older},{issues:[]})`), false);
  app.evaluate('renderIssues()');
  assert.match(board.textContent, /Improve dashboard/);
});

test('a list read sent before an edit was saved does not roll the saved edit back', async t => {
  const { issues, tasks, runs, ...shell } = sampleBootstrap();
  const reads = [];
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell },
    { path: '/api/issues', body: issues },
    { path: '/api/tasks', body: tasks },
    { path: '/api/runs', body: runs },
  ] });
  t.after(app.close);
  const board = app.document.querySelector('#issueBoard');
  await settle();
  assert.match(board.textContent, /Improve dashboard/);

  app.router.get('/api/issues', () => new Promise(resolve => reads.push(resolve)));
  app.evaluate('refreshIssues()');
  assert.equal(reads.length, 1);
  const renamed = { ...issues[0], title: 'Dashboard v2' };
  app.router.put('/api/issues', () => renamed);
  app.evaluate(`openIssue(state.data.issues.find(i=>i.id===${JSON.stringify(issues[0].id)}))`);
  const form = app.document.querySelector('#issueForm');
  form.elements.title.value = renamed.title;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.ok(app.router.calls.some(call => call.method === 'PUT' && call.path === '/api/issues'));
  assert.match(board.textContent, /Dashboard v2/);

  reads[0](issues);
  await settle();
  assert.match(board.textContent, /Dashboard v2/, 'the read sent before the save is discarded');
  assert.doesNotMatch(board.textContent, /Improve dashboard/);
  assert.equal(reads.length, 2, 'the save reads the list again after the discarded read');
  reads[1]([renamed]);
  await settle();
  assert.match(board.textContent, /Dashboard v2/);
});

test('return from settings restores the originating project and requirement searches', async t => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Another project', key: 'OTHER' });
  shell.issues[0] = { ...shell.issues[0], title: 'Custom launch', source: 'local', status: 'backlog' };
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell }, { path: '/api/issues', body: shell.issues },
  ] });
  t.after(app.close);
  const doc = app.document;
  const search = doc.querySelector('#issueSearch');
  search.value = '  CuStoM  ';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  chooseOption(doc.querySelector('#sourceFilter'), 'local');
  chooseOption(doc.querySelector('#issueStatusFilter'), 'backlog');
  doc.querySelector('#issuesView button[data-jump="settings"]').click();
  assert.equal(app.evaluate('activeViewName()'), 'settings');
  assert.equal(doc.querySelector('.management-back .nav-label').textContent, '返回需求列表');

  await app.evaluate("selectProject('project-2')");
  app.evaluate("state.issueStatusFilter='todo';state.issueQuery='another';");
  doc.querySelector('.management-back').click();
  await settle();
  assert.equal(app.evaluate('activeViewName()'), 'issues');
  assert.equal(app.evaluate('state.projectFilter'), 'project-1');
  assert.equal(search.value, '  CuStoM  ');
  assert.equal(doc.querySelector('#sourceFilter').value, 'local');
  assert.equal(doc.querySelector('#issueStatusFilter').value, 'backlog');
  assert.match(doc.querySelector('#issueBoard').textContent, /Custom launch/);
});

test('return to workbench keeps the project chosen after an earlier visit to settings', async t => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Another project', key: 'OTHER' });
  const app = await loadApp({ hash: '/collaboration', routes: [{ path: '/api/bootstrap', body: shell }] });
  t.after(app.close);
  const doc = app.document;
  app.evaluate(`{
    window.chatProjectMessages=[];
    const frame=document.querySelector('#chatNextFrame');
    frame.contentWindow.postMessage=message=>{if(message?.type==='agentflow-project-context')window.chatProjectMessages.push(message.projectId)};
    localStorage.removeItem('agentflow.activeProject');
  }`);
  doc.querySelector('#railSettingsEntry').click();
  await settle();
  assert.equal(app.evaluate('activeViewName()'), 'settings');
  app.evaluate("switchView('observability')");
  await app.evaluate("selectProject('project-2')");
  doc.querySelector('#railSettingsEntry').click();
  await settle();
  assert.equal(doc.querySelector('.management-back .nav-label').textContent, '返回工作台');

  app.evaluate('window.chatProjectMessages.length=0');
  doc.querySelector('.management-back').click();
  await settle();
  assert.equal(app.evaluate('activeViewName()'), 'collaboration');
  assert.equal(app.evaluate('state.projectFilter'), 'project-2');
  assert.equal(app.window.localStorage.getItem('agentflow.activeProject'), 'project-2');
  assert.ok(!app.evaluate('window.chatProjectMessages').includes(''));
});

test('SOP search returns authorized workflows and opens the owning project', async t => {
  const shell = sampleBootstrap();
  const current = shell.workflows[0];
  const other = { ...current, id: 'another-flow', projectId: 'project-2', name: 'Another flow', status: 'published' };
  shell.projects.push({ id: 'project-2', name: 'Project Two' }, { id: 'restricted', name: 'Restricted', restricted: true });
  shell.workflows.push(other,
    { ...other, id: 'shared-flow', projectId: 'restricted', shared: true, name: 'Shared flow' },
    { ...other, id: 'restricted-flow', projectId: 'restricted', name: 'Hidden workflow' },
    { ...other, generic: true, id: 'generic-builtin', name: 'Built-in flow', projectId: '' });
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell }, { path: '/api/workflows/another-flow', body: other },
  ] });
  t.after(app.close);
  app.evaluate('openCommandPalette()');
  const doc = app.document;
  const search = doc.querySelector('#commandSearch');
  search.value = 'SOP';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  const names = () => [...doc.querySelectorAll('#commandResults button[data-command-index] b')].map(node => node.textContent);
  assert.deepEqual(names().slice(0, 4), ['Delivery Flow', 'Another flow', 'Shared flow', 'Built-in flow']);
  assert.ok(names().includes('新建 LOOP'));
  assert.ok(!names().includes('Hidden workflow'));
  assert.match(doc.querySelector('#commandResults').textContent, /another-flow.*Project Two/);
  chooseOption(doc.querySelector('#commandScopeFilter'), 'project');
  assert.deepEqual(names().slice(0, 3), ['Delivery Flow', 'Shared flow', 'Built-in flow']);
  assert.ok(!names().includes('Another flow'));
  chooseOption(doc.querySelector('#commandScopeFilter'), 'all');
  [...doc.querySelectorAll('#commandResults button[data-command-index]')].find(el => el.textContent.includes('Another flow')).click();
  await settle(10);
  assert.equal(app.evaluate('state.projectFilter'), 'project-2');
  assert.equal(app.evaluate('state.workflow.id'), 'another-flow');
});

test('global conversation search opens in the workbench after the chat frame is ready', async t => {
  const app = await loadApp({ hash: '/issues' });
  t.after(app.close);
  app.evaluate(`{
    window.searchTestMessages=[];
    const frame=$('#chatNextFrame');
    frame.dataset.src='native';
    frame.contentWindow.postMessage=message=>window.searchTestMessages.push(message.type);
    nativeChatReady=false;
    openCommandPalette();
  }`);
  const search = app.document.querySelector('#commandSearch');
  search.value = '搜索会话';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.document.querySelector('#commandResults button[data-command-index="0"]').click();
  assert.equal(app.evaluate('activeViewName()'), 'collaboration');
  assert.equal(app.evaluate("window.searchTestMessages.includes('agentflow-chat-open-search')"), false);
  app.evaluate(`window.dispatchEvent(new MessageEvent('message',{
    source:$('#chatNextFrame').contentWindow,origin:location.origin,data:{type:'agentflow-chat-ready'}
  }))`);
  assert.equal(app.evaluate("window.searchTestMessages.filter(msg=>msg==='agentflow-chat-open-search').length"), 1);
});

test('the selected workflow previews declared artifacts and asks the server about the task', async t => {
  const shell = sampleBootstrap();
  shell.workflows[0].nodes[0].artifactOutputs = [{ name: 'Delivery notes', required: true }];
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell },
    { method: 'POST', path: '/api/runs/preflight', body: { workflowId: 'flow-1', target: 'cloud', sandbox: 'Native', repositories: ['atlas-web'], blocker: '当前缺少执行器配置' } },
  ] });
  t.after(app.close);
  app.document.querySelector('#newIssue').click();
  const preview = app.document.querySelector('#reqWorkflowPreview');
  assert.equal(preview.hidden, false);
  preview.open = true;
  await settle();
  assert.match(preview.textContent, /Implement/);
  assert.match(preview.textContent, /Delivery notes/);
  assert.match(preview.textContent, /当前缺少执行器配置/);
  assert.deepEqual(app.router.calls.find(call => call.path === '/api/runs/preflight').body,
    { workflowId: 'flow-1', projectId: 'project-1', repositoryId: 'repo-1' });
  assert.equal(app.router.calls.some(call => call.method === 'POST' && call.path === '/api/runs'), false);
});

test('an independent requirement title survives the draft and is sent with its own description', async t => {
  const shell = sampleBootstrap();
  shell.projects.push({ id: 'project-2', name: 'Launch', key: 'LAUNCH' });
  const app = await loadApp({ hash: '/issues', routes: [{ path: '/api/bootstrap', body: shell }] });
  t.after(app.close);
  app.router.post('/api/issues', request => ({ ...request.body, id: 'requirement-new' }));
  await app.evaluate("selectProject('project-2')");
  const doc = app.document;
  doc.querySelector('#newIssue').click();
  const title = doc.querySelector('#reqTitle');
  const desc = doc.querySelector('#chatInput');
  title.value = '发布复盘';
  title.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  desc.value = '### 详情的第一行\n明确验收条件';
  desc.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  const raw = JSON.parse(app.window.sessionStorage.getItem('agentflow.requirementComposer'));
  assert.equal(raw.title, '发布复盘');
  assert.equal(raw.projectId, 'project-2');
  title.value = '';
  app.evaluate('restoreRequirementComposer()');
  assert.equal(title.value, '发布复盘');
  await app.evaluate("createIssueFromChat(undefined,'chat')");
  assert.deepEqual(app.router.calls.find(call => call.path === '/api/issues' && call.method === 'POST').body, {
    projectId: 'project-2',
    status: 'backlog',
    kind: 'requirement',
    sopMode: 'none',
    workflowId: '',
    playbookId: '',
    repositoryId: '',
    repositoryIds: [],
    skipDefaultRepository: true,
    baseBranch: '',
    assigneeUserId: 0,
    title: '发布复盘',
    description: '### 详情的第一行\n明确验收条件',
    priority: 'medium',
  });

  const legacy = JSON.stringify({ input: '\n## 旧版草稿首行\n保留内容' });
  app.evaluate(`applyRequirementComposerDraft(${legacy})`);
  assert.equal(title.value, '');
  assert.equal(app.evaluate('collectRequirementDraft().title'), '旧版草稿首行');
});

test('an empty project offers one create action and a collapsible guide with real preparation status', async t => {
  const shell = sampleBootstrap();
  shell.projects[0].workflowId = 'flow-1';
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: { ...shell, issues: [], tasks: [], runs: [] } },
    { path: '/api/issues', body: [] }, { path: '/api/tasks', body: [] }, { path: '/api/runs', body: [] },
  ] });
  t.after(app.close);
  await settle();
  const doc = app.document;
  const guide = doc.querySelector('#issueFirstDelivery');
  const entry = doc.querySelector('#firstDeliveryEntry');
  assert.equal(guide.open, false);
  assert.equal(entry.getAttribute('aria-expanded'), 'false');
  assert.equal(doc.querySelector('#issueBoard .issue-table-head'), null);
  assert.equal(doc.querySelector('#issueBoard #newIssue'), doc.querySelector('#newIssue'));
  entry.click();
  assert.equal(guide.open, true);
  assert.equal(entry.getAttribute('aria-expanded'), 'true');
  assert.equal(doc.querySelectorAll('.issue-first-delivery-steps li').length, 5);
  const prep = [...doc.querySelectorAll('#firstDeliveryPrep li')];
  assert.deepEqual(prep.map(li => li.className), ['is-ok', 'is-ok', 'is-info']);
  assert.match(prep[0].textContent, /默认 LOOP：Delivery Flow/);
  assert.match(prep[1].textContent, /已绑定 1 个代码仓库/);

  let opened = 0;
  doc.querySelector('#newIssue').onclick = () => { opened++; };
  const create = doc.querySelector('#issueBoard [data-issue-empty-action="create"]');
  assert.ok(create, 'empty list offers a new-requirement button');
  create.click();
  assert.equal(opened, 1);

  guide.querySelector('summary').click();
  guide.open = false;
  app.evaluate('renderIssues()');
  assert.equal(guide.open, false, 'a guide the user closed stays closed');
  entry.click();
  assert.equal(guide.open, true);
});

test('the first-delivery guide stays folded once a project has requirements and flags missing setup', async t => {
  const shell = sampleBootstrap();
  shell.repositories = [];
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: shell }, { path: '/api/issues', body: shell.issues },
  ] });
  t.after(app.close);
  await settle();
  const doc = app.document;
  assert.equal(doc.querySelector('#issueFirstDelivery').open, false);
  const prep = [...doc.querySelectorAll('#firstDeliveryPrep li')];
  assert.deepEqual(prep.map(li => li.className), ['is-todo', 'is-optional', 'is-info']);
  assert.match(prep[0].textContent, /还没有默认 LOOP/);
  assert.match(prep[1].textContent, /只产出文档的 LOOP 可以跳过/);
  assert.equal(doc.querySelector('#issueBoard [data-issue-empty-action="create"]'), null);
});

test('the first-delivery guide only counts a default LOOP the new requirement window can pick', async t => {
  const shell = sampleBootstrap();
  shell.projects[0].workflowId = 'flow-archived';
  shell.workflows.push({ ...shell.workflows[0], id: 'flow-archived', name: 'Old Flow', status: 'archived' });
  const app = await loadApp({ hash: '/issues', routes: [
    { path: '/api/bootstrap', body: { ...shell, issues: [], tasks: [], runs: [] } },
    { path: '/api/issues', body: [] }, { path: '/api/tasks', body: [] }, { path: '/api/runs', body: [] },
  ] });
  t.after(app.close);
  await settle();
  const doc = app.document;
  const loop = () => doc.querySelector('#firstDeliveryPrep li');
  assert.equal(app.evaluate("runnableWorkflowOptions().some(w=>w.id==='flow-archived')"), false);
  assert.equal(loop().className, 'is-todo');
  assert.match(loop().textContent, /默认 LOOP「Old Flow」已归档或不可用/);
  assert.match(loop().textContent, /改选其他 LOOP/);

  app.evaluate("state.data.workflows=state.data.workflows.map(w=>({...w,status:'archived'}));renderIssues()");
  assert.equal(loop().className, 'is-todo');
  assert.match(loop().textContent, /还没有可运行的 LOOP/);
});

test('Jira requirements keep searchable external IDs and restore the single create action after filtering', async t => {
  const shell = sampleBootstrap();
  const jira = { ...shell.issues[0], id:'jira-1', title:'Check login', source:'jira', externalRef:{ source:'jira', externalId:'UX-917' } };
  shell.issues.push(jira);
  const app = await loadApp({ hash:'/issues', routes: [
    { path:'/api/bootstrap', body:shell }, { path:'/api/issues', body:shell.issues },
  ] });
  t.after(app.close);
  await settle();
  const doc = app.document;
  const create = doc.querySelector('#newIssue');
  const board = doc.querySelector('#issueBoard');
  app.evaluate("state.sourceFilter='jira'; state.issueQuery='ux-917'; renderIssues()");
  assert.equal(board.querySelectorAll('.issue-table-row[data-id]').length,1);
  assert.equal(board.querySelector('.issue-jira-key').textContent,'UX-917');
  assert.equal(board.querySelector('.issue-title-cell [role="button"]').tabIndex,0);
  app.evaluate("state.data.issues=[]; state.issueView='kanban'; renderIssues()");
  assert.ok(board.querySelector('[data-issue-empty-action="clear"]'));
  board.querySelector('[data-issue-empty-action="clear"]').click();
  assert.equal(board.querySelector('#newIssue'),create);
  app.evaluate('state.data.issues='+JSON.stringify(shell.issues)+'; renderIssues()');
  assert.equal(doc.querySelector('.issue-heading-actions #newIssue'),create);
  assert.equal(board.classList.contains('kanban-mode'),true);
});
