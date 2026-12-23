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
  return { ...app, open, posts, advance, el, modal: el('confirmModal'), ok: el('confirmOkBtn'),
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
  assert.ok(ok.disabled && cancel.disabled && notes.readOnly);
  assert.ok(drawer.disabled && detail.disabled && !other.disabled);
  assert.match(progress.textContent, /正在提交/);
  await settle();
  assert.match(progress.textContent, /自动重试（1\/4）/);
  assert.equal(posts().length, 1);
  ok.click();
  notes.dispatchEvent(new app.window.KeyboardEvent('keydown', { key:'Enter', ctrlKey:true, bubbles:true }));
  modal.click();
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key:'Escape', bubbles:true }));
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

test('bounded contention retries, stale decisions and transport errors never silently resubmit', async t => {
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
  assert.equal(progress.textContent.trim(), 'stale');
  app.router.post(retry, () => { throw new TypeError('network lost'); });
  ok.click();
  await settle();
  assert.equal(posts().length, 7);
  assert.match(progress.textContent,/network lost/);
  assert.equal(notes.value, 'keep');
  const next = app.evaluate("afConfirm('Next dialog')");
  cancel.click();
  await pending;
  assert.ok(modal.classList.contains('open') && !ok.disabled && !cancel.disabled && progress.hidden);
  assert.equal(app.el('confirmMessage').textContent, 'Next dialog');
  cancel.click();
  assert.equal(await next,false);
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
