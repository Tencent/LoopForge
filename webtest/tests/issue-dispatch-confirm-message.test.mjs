import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// 旧任务（workflowId 为空）提示曾整体替换调用点的主提示：已交付需求点「重新触发」时，
// 弹窗只说「旧任务未记录 LOOP」，不再告知「将重新打开需求」，但 reopen 仍会发出。
// 这里固定：主提示必须保留，旧任务说明追加在其后；三种入口都覆盖。
function setup(app, issuePatch = {}) {
  app.router.put('/api/issues', ({ body }) => ({ ...body, id: body.id || 'issue-1' }));
  app.router.post('/api/issues/issue-1/reopen', ({ body }) => ({
    ...body, id: 'issue-1', status: 'open',
  }));
  app.router.post('/api/issues/issue-1/dispatch', ({ body }) => ({
    status: 201, body: { id: 'new-task', issueId: 'issue-1', workflowId: body.workflowId, status: 'running' },
  }));
  app.evaluate(`(() => {
    const issue = { ...state.data.issues[0], id:'issue-1', status:'blocked', workflowId:'flow-1', deliveryState:'merged', ${issuePatch.issue || ''} };
    state.data.issues = [issue];
    state.data.tasks = [{ id:'old', issueId:issue.id, workflowId:'', status:'failed' }];
    state.data.workflows = [{ id:'flow-1', name:'Selected', projectId:issue.projectId, nodes:[] }];
    openIssue(issue);
  })()`);
}

async function confirmText(app, invoke) {
  const pending = invoke();
  await settle(8);
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.classList.contains('open'), true);
  const text = modal.querySelector('#confirmMessage').textContent;
  modal.querySelector('#confirmOkBtn').click();
  await pending;
  return text;
}

test('retrigger keeps the reopen notice and appends the legacy-task notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  await settle();
  const text = await confirmText(app, () => app.evaluate(`retriggerIssue('issue-1','flow-1')`));
  assert.match(text, /将重新打开需求，并从头启动一条新的 LOOP 运行。/);
  assert.match(text, /旧任务未记录 LOOP/);
  assert.ok(text.indexOf('将重新打开需求') < text.indexOf('旧任务未记录 LOOP'), 'primary notice comes first');
  const calls = app.router.calls.filter((c) => c.method === 'POST' && !c.path.endsWith('/dispatch-preflight'));
  assert.deepEqual(calls.map((c) => c.path), ['/api/issues/issue-1/reopen', '/api/issues/issue-1/dispatch']);
  assert.deepEqual(calls[1].body, { rerun: true, workflowId: 'flow-1' });
});

test('retrigger on a delivered issue without legacy task still shows only the reopen notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  app.evaluate(`state.data.tasks=[{id:'old',issueId:'issue-1',workflowId:'flow-1',status:'failed'}]`);
  await settle();
  const text = await confirmText(app, () => app.evaluate(`retriggerIssue('issue-1','flow-1')`));
  assert.equal(text, 'Selected · 将重新打开需求，并从头启动一条新的 LOOP 运行。');
});

test('retrigger keeps the rerun notice for a non-delivered issue with a legacy task', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "deliveryState:''" });
  await settle();
  const text = await confirmText(app, () => app.evaluate(`retriggerIssue('issue-1','flow-1')`));
  assert.match(text, /已完成的步骤会重新执行，原运行记录会保留。/);
  assert.match(text, /旧任务未记录 LOOP/);
  const paths = app.router.calls.filter((c) => c.method === 'POST' && !c.path.endsWith('/dispatch-preflight')).map((c) => c.path);
  assert.deepEqual(paths, ['/api/issues/issue-1/dispatch'], 'non-delivered issue must not be reopened');
});

test('trigger keeps its in-progress notice and appends the legacy notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "deliveryState:''" });
  app.evaluate(`state.data.tasks=[{id:'old',issueId:'issue-1',workflowId:'',status:'running'}]`);
  await settle();
  const text = await confirmText(app, () => app.evaluate(`triggerIssue('issue-1','flow-1')`));
  assert.match(text, /这条 LOOP 已有进行中的任务。确认后会另外启动一条运行。/);
  assert.match(text, /进行中的旧任务，未记录 LOOP/);
});

test('trigger shows only the legacy notice when there is no primary notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "deliveryState:''" });
  await settle();
  const text = await confirmText(app, () => app.evaluate(`triggerIssue('issue-1','flow-1')`));
  assert.equal(text, 'Selected · 此需求的旧任务未记录 LOOP。要启动所选 LOOP 吗？');
});

test('dispatch keeps its save notice and appends the legacy notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "deliveryState:''" });
  await settle();
  const text = await confirmText(app, () => app.evaluate('dispatchIssue()'));
  assert.match(text, /需求已保存，确认后将从头开始一条新运行。/);
  assert.match(text, /旧任务未记录 LOOP/);
});

// 列表行的「触发」按钮曾只带需求 id，triggerIssue 回落到列表快照里的 workflowId；
// 快照比服务端会话旧一格时（别的标签页/助手刚派过），会把确认框显示的和实际派发的
// LOOP 都换成旧的那条。按钮必须显式带上本行目标 LOOP。
test('the issue list trigger button carries its target LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "status:'blocked', deliveryState:''" });
  await settle();
  await app.evaluate(`renderIssues()`);
  await settle();
  const button = app.document.querySelector('#issuesView [data-trigger-issue]');
  assert.ok(button, 'list row trigger rendered');
  assert.equal(button.dataset.triggerWorkflow, 'flow-1');
  // The list snapshot moves on to flow-2 while the session still holds flow-1.
  app.evaluate(`(() => { const i=state.data.issues.find(x=>x.id==='issue-1'); state.data.issues=[{...i,workflowId:'flow-2'}]; state.data.workflows.push({id:'flow-2',name:'Newer',projectId:i.projectId,nodes:[]}); })()`);
  const pending = new Promise((resolve) => { button.click(); settle(8).then(resolve); });
  await pending;
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.classList.contains('open'), true);
  assert.match(modal.querySelector('#confirmMessage').textContent, /Selected/);
  modal.querySelector('#confirmOkBtn').click();
  await settle(8);
  const post = app.router.calls.find((c) => c.method === 'POST' && c.path === '/api/issues/issue-1/dispatch' && !c.path.endsWith('preflight'));
  assert.ok(post, 'dispatch posted');
  assert.equal(post.body.workflowId, 'flow-1', 'the row button must dispatch its own LOOP, not the fresher list snapshot');
});

test('the drawer trigger keeps following the selected LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app, { issue: "status:'blocked', deliveryState:''" });
  await settle();
  const out = app.evaluate(`(() => { const b=document.createElement('div'); b.innerHTML=issueActionButtons(state.data.issues[0]); return b.innerHTML; })()`);
  assert.match(out, /data-trigger-workflow="flow-1"/);
});
