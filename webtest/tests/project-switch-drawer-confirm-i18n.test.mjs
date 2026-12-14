import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function addSecondProject(app) {
  app.evaluate(`
    state.data.projects.push({id:'project-2',name:'支付网关',description:'支付网关后端服务',ownerId:1,members:[]});
    state.data.issues.push({...structuredClone(state.data.issues[0]),id:'issue-2',projectId:'project-2',number:1,title:'订单回调超时重试'});
    renderProjectSwitcher();
  `);
}

test('switching project clears the requirement search and filters; re-selecting the same project keeps them', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  addSecondProject(app);
  const filters = () => JSON.parse(app.evaluate(`JSON.stringify({
    project: state.projectFilter,
    state: [state.issueQuery, state.issueStatusFilter, state.issueRunFilter, state.issueAssigneeFilter, state.sourceFilter],
    inputs: ['#issueSearch','#issueStatusFilter','#issueRunFilter','#issueAssigneeFilter','#sourceFilter'].map(s => document.querySelector(s)?.value ?? null),
  })`));
  const setFilters = () => app.evaluate(`
    state.issueQuery='improve';state.issueStatusFilter='todo';state.issueRunFilter='attention';state.issueAssigneeFilter='unassigned';state.sourceFilter='local';
    document.querySelector('#issueSearch').value='improve';
  `);
  app.evaluate(`state.projectFilter='project-1'`);
  setFilters();
  assert.equal(await app.evaluate(`selectProject('project-1')`), true);
  await settle(3);
  assert.deepEqual(filters().state, ['improve', 'todo', 'attention', 'unassigned', 'local'], 'same project keeps the filters');

  assert.equal(await app.evaluate(`selectProject('project-2')`), true);
  await settle(3);
  const after = filters();
  assert.equal(after.project, 'project-2');
  assert.deepEqual(after.state, ['', '', '', '', '']);
  for (const value of after.inputs) assert.ok(value === null || value === '', `input not cleared: ${JSON.stringify(after.inputs)}`);
});

test('issue drawer ignores a slower earlier response, and its failure, for another requirement', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  addSecondProject(app);
  const issue = (id, title) => ({ ...app.evaluate('structuredClone(state.data.issues[0])'), id, title, tasks: [] });
  let failSlow = false;
  app.router.get('/api/issues/slow', async () => {
    await sleep(120);
    return failSlow ? { status: 500, body: { error: 'slow request failed' } } : { issue: issue('slow', 'Slow requirement'), comments: [] };
  });
  app.router.get('/api/issues/fast', { issue: issue('fast', 'Fast requirement'), comments: [] });
  app.router.get(/^\/api\/issues\/(slow|fast)\/requirement$/, {});

  const drawer = () => app.evaluate(`({
    selected: state.selectedIssue,
    data: state.issueDetailData?.issue?.id || null,
    body: document.querySelector('#issueDetailBody').textContent,
  })`);

  for (const fail of [false, true]) {
    failSlow = fail;
    app.evaluate(`window.__slow = openIssueDetail('slow')`);
    await app.evaluate(`openIssueDetail('fast')`);
    await app.evaluate(`window.__slow`);
    await settle(3);
    const d = drawer();
    assert.equal(d.selected, 'fast');
    assert.equal(d.data, 'fast', `stale ${fail ? 'failure' : 'response'} replaced the drawer data`);
    assert.doesNotMatch(d.body, /加载失败|slow request failed/, 'stale failure must not be written into the current drawer');
  }

  // Switching project while the request is in flight drops it too.
  failSlow = false;
  app.evaluate(`window.__slow = openIssueDetail('slow')`);
  await app.evaluate(`selectProject('project-2')`);
  await app.evaluate(`window.__slow`);
  await settle(3);
  assert.equal(drawer().data, null);

  // The current request still reports its own failure.
  failSlow = true;
  await app.evaluate(`openIssueDetail('slow')`);
  await settle(2);
  assert.match(drawer().body, /加载失败/);
});

test('English confirm dialogs that quote a user-named project or repository are English, with the name kept', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.data.projects[0].name='LoopForge 体验项目';
    state.data.repositories[0].name='演示仓库';
    state.data.projects[0].defaultRepositoryId=state.data.repositories[0].id;
    state.data.repositories[0].projectId=state.data.projects[0].id;
  `);
  const read = async (label, start) => {
    app.evaluate(start);
    await settle(3);
    const d = app.evaluate(`({
      open: document.querySelector('#confirmModal').classList.contains('open'),
      title: document.querySelector('#confirmTitle').textContent,
      message: document.querySelector('#confirmMessage').textContent,
      data: document.querySelector('#confirmMessage').hasAttribute('data-i18n-data'),
      cancel: document.querySelector('#confirmCancelBtn').textContent,
    })`);
    app.evaluate(`document.querySelector('#confirmCancelBtn').click()`);
    await settle(2);
    assert.ok(d.open, `${label}: dialog did not open`);
    assert.ok(d.data, `${label}: message must be marked as user data`);
    for (const [part, text] of [['title', d.title], ['message', d.message.replace(/LoopForge 体验项目|演示仓库/g, '')]]) {
      assert.doesNotMatch(text, HAN, `${label} ${part} still Chinese: ${text}`);
    }
    return d;
  };
  const project = await read('delete project', `deleteProjectAdmin(state.data.projects[0].id)`);
  assert.match(project.message, /“LoopForge 体验项目”/);
  const repo = await read('delete repository', `deleteProjectRepository(state.data.repositories[0].id)`);
  assert.match(repo.message, /“演示仓库”.*default repository/s);
  const wizard = await read('wizard remove repository', `projectWizard={projectId:state.data.projects[0].id,saving:false};projectWizardRemoveRepo(state.data.repositories[0].id)`);
  assert.match(wizard.message, /Remove repository “演示仓库”\?.*default/s);
  app.evaluate(`state.projectDraft={...(state.projectDraft||{}),name:'LoopForge 体验项目'};projectAdminDirty=()=>true`);
  const discard = await read('discard draft', `confirmDiscardProjectDraft()`);
  assert.equal(discard.cancel, "Keep editing");
  assert.match(discard.message, /“LoopForge 体验项目” has unsaved changes/);
});

test('a tracker issue reopened remotely offers a local reopen before another LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    const issue={...state.data.issues[0], source:'github', status:'closed', closeSource:'external', externalRef:{externalState:'open'}};
    const reopened=[issueExecutionBlocked(issue),reopenDeliveredButton(issue),canRetriggerIssue(issue,{status:'failed'}),issueCurrentStage(issue).hint];
    issue.externalRef.externalState='closed';
    return { reopened,closed:[issueExecutionBlocked(issue),reopenDeliveredButton(issue)] };
  })()`);
  assert.match(result.reopened[0], /在平台重新打开/);
  assert.match(result.reopened[1], /data-reopen-issue/);
  assert.equal(result.reopened[2], false);
  assert.match(result.reopened[3], /在平台重新打开/);
  assert.match(result.closed[0], /外部系统/);
  assert.equal(result.closed[1], '');
});
