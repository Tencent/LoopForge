import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const path = '/api/runs/replay';
const retry = path + '/retry';
const restore = path + '/workspace/restore';
const restoring = { status: 202, body: { workspaceRestore: { status: 'restoring' } } };
const busy = { status: 409, body: { code: 'workspace_busy', error: 'Workspace busy' } };

async function fixture(t, type = 'agent') {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    id: 'replay', status: 'succeeded', executionContext: { issueId: 'issue-1' },
    workspaceCleanedAt: '2026-01-01T00:00:00Z',
    workflowSnapshot: { id: 'flow', nodes: [{ id: 'work', type, name: 'Implement' }] },
    nodes: { work: { status: 'succeeded', attempt: 3, reworkCount: 1 } },
  };
  app.router.get(path, { ...run, status: 'running' });
  app.evaluate(`
    state.data.runs=[${JSON.stringify(run)}];
    state.data.issues=[{id:'issue-1',status:'todo'}];
    state.activeRun=null;state.selectedRun='';
    document.querySelector('#issueDetailBody').innerHTML='<button data-run="replay" data-rerun-from-here="work"></button><button data-run="other" data-rerun-from-here="work"></button>';
  `);
  const el = id => app.document.getElementById(id);
  const open = () => app.evaluate("openRerunFromNode(state.data.runs[0], 'work')");
  const posts = () => app.router.calls.filter(c => c.method === 'POST' && c.path === retry);
  // Advance just the one-second restore and contention waits deterministically.
  const waits = [];
  const timeout = app.window.setTimeout.bind(app.window);
  app.window.setTimeout = (fn, ms, ...args) => ms === 1000 ? waits.push(fn) : timeout(fn, ms, ...args);
  const advance = async () => {
    assert.equal(waits.length, 1);
    waits.shift()();
    await settle();
  };
  return { ...app, run, open, posts, advance, el, modal: el('confirmModal'), ok: el('confirmOkBtn'),
    cancel: el('confirmCancelBtn'), notes: el('rerunFromNodeContext'), progress: el('rerunFromNodeProgress') };
}

test('node rerun stays open across busy, restore and activation, locking all entry points for this run', async t => {
  const app = await fixture(t);
  const { modal, ok, cancel, notes, progress, el, posts } = app;
  const [drawer, other] = el('issueDetailBody').querySelectorAll('button');
  el('runDetail').dataset.runId = 'replay';
  el('runDetail').innerHTML = '<div class="run-detail-header"></div><button data-rerun-from-here="work"></button>';
  const detail = el('runDetail').querySelector('button');
  const accepted = Promise.withResolvers();
  app.router.post(retry, () => [busy, restoring, accepted.promise][posts().length - 1]);
  app.router.get(restore, { status: 'ready' });
  const pending = app.open();
  notes.value = '  keep shared behavior  ';
  ok.click();
  assert.ok(ok.disabled && !cancel.disabled && notes.readOnly);
  assert.equal(cancel.textContent, '停止等待');
  assert.ok(drawer.disabled && detail.disabled && !other.disabled);
  assert.match(progress.textContent, /正在提交/);
  await settle();
  assert.match(progress.textContent, /自动重试（1\/4）/);
  assert.equal(posts().length, 1);
  ok.click();
  notes.dispatchEvent(new app.window.KeyboardEvent('keydown', { key:'Enter', ctrlKey:true, bubbles:true }));
  modal.click();
  await app.open();
  assert.ok(modal.classList.contains('open'));
  assert.equal(posts().length, 1);
  app.evaluate('state.data.runs[0].nodes.work.attempt=4');
  await app.advance();
  assert.match(progress.textContent, /正在恢复工作区/);
  assert.match(progress.textContent, /已用 \d+ 秒/);
  assert.equal(posts().length, 2);
  await app.advance();
  assert.match(progress.textContent, /正在启动/);
  assert.ok(ok.disabled && modal.classList.contains('open'));
  assert.equal(posts().length, 3);
  for (const call of posts()) {
    assert.equal(call.options.headers.Prefer, 'respond-async');
    assert.equal(call.body.context, 'keep shared behavior');
    assert.deepEqual(call.body.expected, { status: 'succeeded', attempt: 3, reworkCount: 1 });
  }
  accepted.resolve({ ok: true });
  await pending;
  assert.ok(!modal.classList.contains('open') && progress.hidden);
  assert.ok(!ok.disabled && !cancel.disabled && !notes.readOnly && !drawer.disabled && !detail.disabled);
  assert.equal(app.evaluate('state.data.runs[0].status'), 'running');
});

test('failed restoration preserves editable notes and retry does not reopen the requirement twice', async t => {
  const app = await fixture(t);
  const { modal, ok, cancel, notes, progress, posts } = app;
  app.evaluate("state.data.issues[0].deliveryState='merged'");
  const reopen = '/api/issues/issue-1/reopen';
  app.router.post(reopen, { id:'issue-1', status:'todo', deliveryState:'reopened' });
  app.router.post(retry, () => posts().length === 1 ? restoring : {ok:true});
  app.router.get(restore, { status:'failed', error:'Runner <offline>' });
  const pending = app.open();
  notes.value = 'my original note';
  ok.click();
  await settle();
  assert.match(progress.textContent, /正在恢复工作区/);
  await app.advance();
  assert.equal(notes.value, 'my original note');
  assert.ok(modal.classList.contains('open') && !cancel.disabled && !ok.disabled && !notes.readOnly);
  assert.match(progress.textContent, /Runner <offline>/);
  assert.equal(progress.querySelector('offline'), null);
  assert.equal(posts().length, 1);
  notes.value = 'revised note';
  ok.click();
  await pending;
  assert.equal(posts().length, 2);
  assert.equal(posts()[1].body.context, 'revised note');
  assert.equal(app.router.calls.filter(c => c.path === reopen).length, 1);
  assert.ok(!modal.classList.contains('open'));
});

test('bounded contention retries and a changed attempt require explicit reconfirmation', async t => {
  const app = await fixture(t);
  const { modal, ok, cancel, notes, progress, posts } = app;
  app.router.post(retry, busy);
  const pending = app.open();
  notes.value = 'keep';
  ok.click();
  await settle();
  for (let i = 0; i < 4; i++) await app.advance();
  assert.equal(posts().length, 5);
  assert.equal(progress.textContent.trim(), 'Workspace busy');
  app.router.post(retry, {code:'APPROVAL_CHANGED',error:'stale'}, 409);
  ok.click();
  await settle();
  assert.equal(posts().length, 6);
  assert.match(progress.textContent, /节点状态已变化/);
  assert.equal(ok.textContent, '刷新状态');
  ok.click();
  await settle();
  assert.equal(posts().length, 6, 'refresh may only read the current run');
  assert.match(progress.textContent, /暂不能/);
  assert.equal(ok.textContent, '刷新状态');
  app.router.get(path, { ...app.run, nodes: { work: { status:'failed', attempt:4, reworkCount:2 } } });
  ok.click();
  await settle();
  assert.equal(posts().length, 6);
  assert.match(progress.textContent, /第 4 次执行/);
  assert.equal(notes.value, 'keep');
  assert.equal(ok.textContent, '确认重跑');
  app.router.post(retry, () => { throw new TypeError('network lost'); });
  ok.click();
  await settle();
  assert.equal(posts().length, 7);
  assert.deepEqual(posts()[6].body.expected, {status:'failed', attempt:4, reworkCount:2});
  assert.match(progress.textContent,/无法确认重跑结果/);
  assert.equal(ok.textContent, '刷新状态');
  assert.equal(notes.value, 'keep');
  const next = app.evaluate("afConfirm('Next dialog')");
  cancel.click();
  await pending;
  assert.ok(modal.classList.contains('open') && !ok.disabled && !cancel.disabled && progress.hidden);
  assert.equal(app.el('confirmMessage').textContent, 'Next dialog');
  cancel.click();
  assert.equal(await next,false);
});

test('stopping a restore poll releases the dialog without replaying the POST or losing notes', async t => {
  const app = await fixture(t);
  app.router.post(retry, restoring);
  let poll;
  app.router.get(restore, ({ options }) => new Promise((resolve,reject) => {
    poll = options.signal;
    poll.addEventListener('abort', () => reject(poll.reason), {once:true});
  }));
  const pending = app.open();
  app.notes.value = 'keep me';
  app.ok.click();
  await settle();
  await app.advance();
  assert.equal(poll.aborted, false);
  app.cancel.click();
  await settle();
  assert.equal(poll.aborted, true);
  assert.match(app.progress.textContent, /已停止等待/);
  assert.equal(app.notes.value, 'keep me');
  assert.equal(app.notes.readOnly, false);
  assert.equal(app.ok.textContent, '重试');
  assert.equal(app.cancel.textContent, '取消');
  assert.equal(app.posts().length, 1);
  assert.equal(app.evaluate('runActivationRequests.size'), 0);
  app.cancel.click();
  await pending;
  assert.equal(app.evaluate('state.nodeRerunDialogs.size'), 0);
});

test('Escape during busy backoff stops further submissions, even if the timer fires late', async t => {
  const app = await fixture(t);
  app.router.post(retry, busy);
  const pending = app.open();
  app.ok.click();
  await settle();
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', {key:'Escape',bubbles:true}));
  await app.advance();
  assert.equal(app.posts().length, 1);
  assert.match(app.progress.textContent, /已停止等待/);
  assert.equal(app.ok.disabled, false);
  app.cancel.click();
  await pending;
});

test('retry and resume outside the node dialog verify receipts and preserve stale approval errors', async t => {
  const app = await fixture(t);
  for (const action of ['retry', 'resume']) {
    const activate = () => app.evaluate(`requestRunActivation('replay','${action}',{nodeId:'work'})`);
    for (const receipt of [
      {status:200,body:'<html>Sign in</html>'}, {status:200,body:{}},
      {status:202,body:{ok:true}}, {status:200,body:restoring.body},
    ]) {
      const count = app.router.calls.length;
      app.router.post(path + '/' + action, receipt);
      await assert.rejects(activate(), err => err.refreshRequired === true);
      assert.equal(app.router.calls.length, count + 1);
    }
    app.router.post(path + '/' + action, {status:409,body:{code:'APPROVAL_CHANGED'}});
    await assert.rejects(activate(), err => err.code === 'APPROVAL_CHANGED' && err.refreshRequired);
    app.router.post(path + '/' + action, {ok:true});
    assert.equal((await activate()).ok, true);
  }
});

test('invalid activation receipts never close the dialog, poll or resubmit', async t => {
  const app = await fixture(t);
  for (const response of [
    {status:202, body:'{"workspaceRestore":'},
    {status:202, body:{ok:true}},
    {status:200, body:{}},
    {status:200, body:{ok:false}},
    {status:200, body:restoring.body},
    {status:200, body:'<html>Sign in</html>'},
    {status:503, body:{code:'workspace_busy'}},
  ]) {
    app.router.post(retry, response);
    const n = app.posts().length;
    const pending = app.open();
    app.notes.value = 'notes';
    app.ok.click();
    await settle();
    assert.equal(app.posts().length, n + 1);
    assert.equal(app.notes.value, 'notes');
    assert.equal(app.ok.textContent, '刷新状态');
    assert.match(app.progress.textContent, /无法确认重跑结果/);
    assert.ok(app.modal.classList.contains('open'));
    app.cancel.click();
    await pending;
  }
  assert.ok(!app.router.calls.some(c => c.path === restore));
});

test('a timed-out POST requires checking status, not another POST', async t => {
  const app = await fixture(t);
  const timeout = app.window.AbortSignal.timeout.bind(app.window.AbortSignal);
  app.window.AbortSignal.timeout = ms => timeout(ms === 30000 ? 1 : ms);
  app.router.post(retry, ({options}) => new Promise((_,reject) =>
    options.signal.addEventListener('abort', () => reject(options.signal.reason), {once:true})));
  const pending = app.open();
  app.notes.value = 'no duplicate';
  app.ok.click();
  await settle(8);
  assert.equal(app.posts().length, 1);
  assert.equal(app.ok.textContent,'刷新状态');
  assert.match(app.progress.textContent,/等待超时/);
  assert.equal(app.notes.value,'no duplicate');
  assert.equal(app.cancel.disabled,false);
  app.cancel.click();
  await pending;
});

test('stop during a POST reports uncertainty and never repeats the request', async t => {
  const app = await fixture(t);
  app.router.post(retry, ({options}) => new Promise((_,reject) =>
    options.signal.addEventListener('abort', () => reject(options.signal.reason), { once:true })));
  const pending = app.open();
  app.ok.click();
  await settle();
  app.cancel.click();
  await settle();
  assert.match(app.progress.textContent,/已停止等待.*无法确认重跑结果/);
  assert.equal(app.ok.textContent,'刷新状态');
  app.ok.click();
  await settle();
  assert.equal(app.posts().length,1);
  assert.match(app.progress.textContent,/当前运行暂不能/);
  app.cancel.click();
  await pending;
});

test('a timeout after acceptance unlocks the entry without submitting again', async t => {
  const app = await fixture(t);
  const timeout = app.window.AbortSignal.timeout.bind(app.window.AbortSignal);
  const button = app.document.querySelector('#issueDetailBody [data-rerun-from-here]');
  app.router.post(retry, () => {
    app.window.AbortSignal.timeout = () => timeout(1);
    return {ok:true};
  });
  app.router.get(path, ({options}) => new Promise((_,reject) =>
    options.signal.addEventListener('abort', () => reject(options.signal.reason), { once:true })));
  const pending = app.open();
  app.ok.click();
  await pending;
  assert.equal(button.disabled,false);
  assert.equal(app.posts().length,1);
  assert.match(app.el('toastContainer').textContent,/已受理/);
});

test('the drawer stays locked across redraws and slow post-acceptance refresh', async t => {
  const app = await fixture(t);
  const accepted = Promise.withResolvers(), refreshed = Promise.withResolvers();
  app.router.post(retry, () => accepted.promise);
  app.router.get(path, () => refreshed.promise);
  const redraw = () => app.evaluate(`
    state.issueDetailTab='sop';
    state.issueDetailData={issue:{...state.data.issues[0],workflowId:'flow'},run:state.data.runs[0],
      requirement:{lanes:[{workflowId:'flow',latestRunId:'replay',started:true,stages:[{nodeId:'work',name:'Implement',status:'succeeded'}]}]}};
    renderIssueDetailTab();
  `);
  const button = () => app.document.querySelector('#issueDetailBody [data-rerun-from-here="work"]');
  const pending = app.open();
  app.ok.click();
  redraw();
  assert.equal(button().disabled,true);
  accepted.resolve({ok:true});
  await settle();
  assert.ok(!app.modal.classList.contains('open'));
  redraw();
  assert.equal(button().disabled,true);
  button().click();
  assert.equal(app.posts().length,1);
  refreshed.resolve({ ...app.run, status:'failed' });
  await pending;
  assert.equal(button().disabled,false);
});

test('a failed poll never triggers activation and the user can cancel without losing the dialog queue', async t => {
  const app = await fixture(t);
  app.router.post(retry, restoring);
  app.router.get(restore, { error: 'Disconnected' }, 503);
  const pending = app.open();
  app.notes.value = 'preserve while polling';
  app.ok.click();
  await settle();
  await app.advance();
  assert.equal(app.posts().length, 1);
  assert.equal(app.notes.value, 'preserve while polling');
  assert.ok(!app.ok.disabled && !app.cancel.disabled);
  assert.match(app.progress.textContent, /Disconnected/);
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key:'Escape', bubbles:true }));
  await pending;
  assert.ok(!app.modal.classList.contains('open'));
  assert.equal(app.evaluate('runActivationRequests.size'), 0);
});

test('script rerun ignores hidden notes and an accepted POST is final even when refreshing fails', async t => {
  const app = await fixture(t, 'script');
  app.router.post(retry, {ok:true});
  app.router.get(path, {error:'stale read'}, 502);
  const pending = app.open();
  assert.ok(app.el('rerunFromNodeContextFields').hidden);
  app.notes.value = 'not for scripts';
  app.ok.click();
  await pending;
  assert.equal(app.posts().length, 1);
  assert.equal(app.posts()[0].body.context, '');
  assert.ok(!app.modal.classList.contains('open'));
  assert.match(app.el('toastContainer').textContent, /已受理/);
});
