import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// 「触发」按目标 LOOP 判定之后剩下的两个收口点：
// 1. 列表行的按钮只带需求 id，快照落后一格时会派到旧 LOOP —— 按钮要显式带目标 LOOP；
// 2. 目标 LOOP 没跑过、但跑过别的 LOOP 时，确认框要说明会新建一条运行。
function setup(app) {
  app.router.put('/api/issues', ({ body }) => ({ ...body, id: body.id || 'issue-1' }));
  app.router.post('/api/issues/issue-1/dispatch', ({ body }) => ({
    status: 201, body: { id: 'new-task', issueId: 'issue-1', workflowId: body.workflowId, status: 'running' },
  }));
  app.evaluate(`(() => {
    const issue = { ...state.data.issues[0], id:'issue-1', status:'blocked', workflowId:'flow-1', deliveryState:'' };
    state.data.issues = [issue];
    state.data.tasks = [{ id:'old-a', issueId:issue.id, workflowId:'flow-a', status:'failed', createdAt:'2026-01-01T00:00:00Z' }];
    state.data.workflows = [
      { id:'flow-1', name:'Selected', projectId:issue.projectId, nodes:[] },
      { id:'flow-a', name:'Earlier', projectId:issue.projectId, nodes:[] },
    ];
    openIssue(issue);
  })()`);
}

test('the issue list trigger button carries its target LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  await settle();
  await app.evaluate(`renderIssues()`);
  await settle();
  const button = app.document.querySelector('#issuesView [data-trigger-issue]');
  assert.ok(button, 'list row trigger rendered');
  assert.equal(button.dataset.triggerWorkflow, 'flow-1');
  // The list snapshot moves on to flow-b while the page still shows flow-1.
  app.evaluate(`(() => { state.data.issues=[{...state.data.issues[0],workflowId:'flow-b'}]; state.data.workflows.push({id:'flow-b',name:'Fresh',projectId:'project-1',nodes:[]}); })()`);
  await new Promise((resolve) => { button.click(); settle(8).then(resolve); });
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.classList.contains('open'), true);
  assert.match(modal.querySelector('#confirmMessage').textContent, /Selected/);
  modal.querySelector('#confirmOkBtn').click();
  await settle(8);
  const post = app.router.calls.find((c) => c.method === 'POST' && c.path === '/api/issues/issue-1/dispatch' && !c.path.endsWith('preflight'));
  assert.ok(post, 'dispatch posted');
  assert.equal(post.body.workflowId, 'flow-1', 'the row button must dispatch its own LOOP, not the fresher list snapshot');
  assert.equal(post.body.rerun, false, 'flow-1 never ran, so this is a new run');
});

test('trigger explains a new run when only another LOOP ran', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  await settle();
  const pending = app.evaluate(`triggerIssue('issue-1','flow-1')`);
  await settle(8);
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.classList.contains('open'), true);
  assert.match(modal.querySelector('#confirmMessage').textContent, /这条 LOOP 尚未运行过，确认后会启动一条新的运行。/);
  modal.querySelector('#confirmOkBtn').click();
  await pending;
  const post = app.router.calls.find((c) => c.method === 'POST' && c.path === '/api/issues/issue-1/dispatch' && !c.path.endsWith('preflight'));
  assert.equal(post.body.rerun, false);
});

test('trigger stays quiet when no LOOP ran at all', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  app.evaluate(`state.data.tasks=[]`);
  await settle();
  const pending = app.evaluate(`triggerIssue('issue-1','flow-1')`);
  await settle(8);
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.querySelector('#confirmMessage').textContent, 'Selected');
  modal.querySelector('#confirmOkBtn').click();
  await pending;
});

test('trigger on a failed target LOOP keeps the rerun guidance', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  app.evaluate(`state.data.tasks=[{id:'old-1',issueId:'issue-1',workflowId:'flow-1',status:'failed',runId:'run-1',createdAt:'2026-01-02T00:00:00Z'}]`);
  await settle();
  const pending = app.evaluate(`triggerIssue('issue-1','flow-1')`);
  await settle(8);
  const modal = app.document.querySelector('#confirmModal');
  assert.match(modal.querySelector('#confirmMessage').textContent, /从头开始一条新运行。要从失败节点继续，请使用「重试」。/);
  modal.querySelector('#confirmCancelBtn').click();
  await pending;
});
test('trigger keeps the rerun guidance when the newest lane task failed to start', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setup(app);
  // The newest task of the target LOOP landed with runId:"" (engine failed to
  // start it), while an older task of the same LOOP carries a run: the rerun
  // guidance must stay instead of claiming the LOOP has never run.
  app.evaluate(`state.data.tasks=[
    {id:'lane-new',issueId:'issue-1',workflowId:'flow-1',status:'failed',runId:'',createdAt:'2026-01-03T00:00:00Z'},
    {id:'lane-old',issueId:'issue-1',workflowId:'flow-1',status:'failed',runId:'run-1',createdAt:'2026-01-01T00:00:00Z'},
  ]`);
  await settle();
  const pending = app.evaluate(`triggerIssue('issue-1','flow-1')`);
  await settle(8);
  const modal = app.document.querySelector('#confirmModal');
  assert.match(modal.querySelector('#confirmMessage').textContent, /从头开始一条新运行。要从失败节点继续，请使用「重试」。/);
  assert.doesNotMatch(modal.querySelector('#confirmMessage').textContent, /尚未运行过/);
  assert.equal(modal.querySelector('#confirmTitle').textContent, '重新运行 LOOP');
  modal.querySelector('#confirmOkBtn').click();
  await pending;
  const post = app.router.calls.find((c) => c.method === 'POST' && c.path === '/api/issues/issue-1/dispatch' && !c.path.endsWith('preflight'));
  assert.ok(post, 'dispatch posted');
  assert.equal(post.body.rerun, true, 'the lane has a task, so rerun stays true');
  assert.equal(post.body.workflowId, 'flow-1');
});
