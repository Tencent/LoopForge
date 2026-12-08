import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[\u3400-\u9fff]/;

async function translateHTML(html) {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  const host = dom.window.document.createElement('div');
  host.innerHTML = html;
  dom.window.document.body.appendChild(host);
  await new Promise(r => setTimeout(r, 30));
  return { dom, host };
}

test('child SOP cache immediately refetches when parent recovers from failed or cancels within throttle window', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  let childState = {
    id: 'run-child', status: 'failed', workflowId: 'child-wf',
    workflowSnapshot: { id: 'child-wf', name: '子流程A', nodes: [{ id: 's1', name: '子步骤', type: 'script' }], edges: [] },
    nodes: { s1: { status: 'failed', attempt: 1, error: 'boom' } },
  };
  let childFetches = 0;
  app.router.get('/api/runs/run-child', () => {
    childFetches += 1;
    return childState;
  });

  const parentFailed = {
    id: 'run-parent', status: 'failed', workflowId: 'parent-wf',
    workflowSnapshot: { id: 'parent-wf', name: '父流程', nodes: [{ id: 'sub', name: '调用子流程', type: 'sop', sopWorkflowId: 'child-wf' }], edges: [] },
    nodes: { sub: { status: 'failed', attempt: 1, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:00Z' } },
  };
  app.evaluate(`state.activeRun=${JSON.stringify(parentFailed)};state.selectedRun='run-parent';`);
  app.evaluate(`refreshChildRuns(state.activeRun, { force: true })`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(childFetches, 1);
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'failed');

  // Child recovers and parent transitions failed -> succeeded within <4s of last poll.
  childState = {
    ...childState,
    status: 'succeeded',
    nodes: { s1: { status: 'succeeded', attempt: 2 } },
  };
  const parentRecovered = {
    ...parentFailed,
    status: 'succeeded',
    nodes: { sub: { status: 'succeeded', attempt: 2, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:02Z' } },
  };
  app.evaluate(`applyRunPayload(${JSON.stringify(parentRecovered)})`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(childFetches, 2, 'should immediately invalidate stale failed child cache after recovery');
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'succeeded');

  // Parent cancels within <4s while cached child is still running: must refetch even without force.
  childState = { ...childState, status: 'running', nodes: { s1: { status: 'running', attempt: 1 } } };
  const parentRunning = {
    ...parentFailed,
    status: 'running',
    nodes: { sub: { status: 'running', attempt: 1, childRunId: 'run-child' } },
  };
  app.evaluate(`state.activeRun=${JSON.stringify(parentRunning)};`);
  app.evaluate(`refreshChildRuns(state.activeRun, { force: true })`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'running');

  childState = { ...childState, status: 'cancelled', nodes: { s1: { status: 'cancelled', attempt: 1 } } };
  const parentCancelled = {
    ...parentFailed,
    status: 'cancelled',
    nodes: { sub: { status: 'cancelled', attempt: 1, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:03Z' } },
  };
  app.evaluate(`applyRunPayload(${JSON.stringify(parentCancelled)})`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'cancelled', 'parent cancel within 4s throttle must refresh cached running child');
});

test('English child SOP callout and panel render English chrome while preserving Chinese names', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  const parent = {
    id: 'run-parent-en', status: 'running', workflowId: 'parent-wf',
    workflowSnapshot: {
      id: 'parent-wf', name: '主交付流程',
      nodes: [{ id: 'sub', name: '子流程节点', type: 'sop', sopWorkflowId: 'child-wf' }],
      edges: [],
    },
    nodes: { sub: { status: 'running', attempt: 1, childRunId: 'run-child-en' } },
  };
  const child = {
    id: 'run-child-en', status: 'waiting', workflowId: 'child-wf',
    workflowSnapshot: {
      id: 'child-wf', name: '子交付模板',
      nodes: [{ id: 'gate', name: '子人工审批', type: 'approval' }],
      edges: [],
    },
    nodes: { gate: { status: 'waiting_approval', attempt: 1 } },
  };
  app.evaluate(`state.childRuns={ 'run-child-en': { run: ${JSON.stringify(child)}, at: Date.now(), loading: false } };`);
  const callout = app.evaluate(`childSOPCalloutHTML(${JSON.stringify(parent)})`);
  const panel = app.evaluate(`childSOPPanelHTML(${JSON.stringify(parent)}, 'sub')`);
  assert.match(callout, /Child LOOP inside “子流程节点” awaits human approval/);
  assert.doesNotMatch(callout, /里的子 LOOP/);
  assert.match(panel, /Child LOOP: <span>子交付模板<\/span>/);
  assert.match(panel, /Open child LOOP run/);
  assert.doesNotMatch(panel, /打开子 LOOP/);
});

test('a failed parent refreshes the error when the same child fails again while the panel stays open', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const now = new Date().toISOString();
  const parent = {
    id: 'run-refund', status: 'failed', workflowId: 'refund', createdAt: now, updatedAt: now,
    workflowSnapshot: {
      id: 'refund', name: 'Refund handoff', nodes: [{ id: 'audit', name: 'Audit refunds', type: 'sop', sopWorkflowId: 'ledger' }], edges: [],
    },
    nodes: { audit: { status: 'failed', attempt: 1, childRunId: 'run-ledger' } },
  };
  let child = {
    id: 'run-ledger', status: 'failed', workflowId: 'ledger',
    workflowSnapshot: { id: 'ledger', name: 'Ledger', nodes: [{ id: 'check', name: 'Check ledger', type: 'script' }], edges: [] },
    nodes: { check: { status: 'failed', attempt: 1, error: 'missing refund ledger' } },
  };
  app.router.get('/api/runs/run-refund', () => parent);
  app.router.get('/api/runs/run-ledger', () => child);
  app.evaluate(`switchView("runs");showRunDetail(${JSON.stringify(parent.id)})`);
  await new Promise(r => setTimeout(r, 70));
  const panel = () => app.document.querySelector('#runDetail .child-sop-panel')?.textContent || '';
  assert.match(panel(), /missing refund ledger/);
  child = { ...child, nodes: { check: { status: 'failed', attempt: 2, error: 'refund checksum mismatch' } } };
  assert.equal(app.evaluate('state.childRunWatchMode'), 'recovery');
  app.evaluate(`state.childRuns['run-ledger'].at=Date.now()-5000; refreshChildRuns(state.activeRun)`);
  await new Promise(r => setTimeout(r, 70));
  assert.match(panel(), /refund checksum mismatch/);
  assert.doesNotMatch(panel(), /missing refund ledger/);
  assert.match(app.document.querySelector('#runDetail .child-sop-callout').textContent, /refund checksum mismatch/);
});

test('a failed parent keeps checking for recovery while its child runs an unchanged step', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const nativeSetInterval = app.window.setInterval.bind(app.window);
  let recoveryTick;
  app.window.setInterval = (callback, delay, ...args) => {
    if (delay === 4000 && app.evaluate("state.childRunWatchMode === 'recovery'")) {
      recoveryTick = callback;
      return 8123;
    }
    return nativeSetInterval(callback, delay, ...args);
  };
  const now = new Date().toISOString();
  let parent = {
    id: 'run-delayed-parent', status: 'failed', createdAt: now,
    workflowSnapshot: {
      id: 'handoff', name: 'Statement handoff', edges: [],
      nodes: [{ id: 'audit', name: 'Audit statement', type: 'sop', sopWorkflowId: 'audit' }],
    },
    nodes: { audit: { status: 'failed', attempt: 1, childRunId: 'run-delayed-child' } },
  };
  let child = {
    id: 'run-delayed-child', status: 'failed',
    workflowSnapshot: { id: 'audit', name: 'Audit', nodes: [{ id: 'check', name: 'Verify statement' }] },
    nodes: { check: { status: 'failed', attempt: 1 } },
  };
  let parentReads = 0;
  app.router.get('/api/runs/run-delayed-parent', () => { parentReads++; return parent; });
  app.router.get('/api/runs/run-delayed-child', () => child);
  app.evaluate(`switchView('runs');showRunDetail('run-delayed-parent')`);
  await settle(8);
  assert.equal(typeof recoveryTick, 'function');

  child = { ...child, status: 'running', nodes: { check: { status: 'running', attempt: 2 } } };
  app.evaluate(`state.childRuns['run-delayed-child'].at=0`);
  recoveryTick();
  await settle(8);
  assert.equal(app.evaluate('state.activeRun.status'), 'failed', 'the first parent response is still terminal');
  const readsBeforeRecovery = parentReads;

  parent = { ...parent, status: 'running', nodes: { audit: { ...parent.nodes.audit, status: 'running', attempt: 2 } } };
  recoveryTick();
  await settle(8);
  assert.ok(parentReads > readsBeforeRecovery);
  assert.equal(app.evaluate('state.activeRun.status'), 'running');
  assert.equal(app.evaluate('state.childRunWatchMode'), 'live');
  assert.match(app.evaluate('state.runStream?.url'), /run-delayed-parent\/stream/);
});

test('a failed parent keeps polling with backoff after its child succeeds until long workspace recovery completes', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const nativeSetInterval = app.window.setInterval.bind(app.window);
  let recoveryTick;
  app.window.setInterval = (callback, delay, ...args) => {
    if (delay === 4000 && app.evaluate("state.childRunWatchMode === 'recovery'")) {
      recoveryTick = callback;
      return 8124;
    }
    return nativeSetInterval(callback, delay, ...args);
  };
  const now = new Date().toISOString();
  let parent = {
    id: 'run-slow-restore-parent', status: 'failed', createdAt: now,
    workflowSnapshot: {
      id: 'handoff', name: 'Statement handoff', edges: [],
      nodes: [{ id: 'audit', name: 'Audit statement', type: 'sop', sopWorkflowId: 'audit' }],
    },
    nodes: { audit: { status: 'failed', attempt: 1, childRunId: 'run-slow-restore-child' } },
  };
  let child = {
    id: 'run-slow-restore-child', status: 'failed',
    workflowSnapshot: { id: 'audit', name: 'Audit', nodes: [{ id: 'check', name: 'Verify statement' }] },
    nodes: { check: { status: 'failed', attempt: 1 } },
  };
  let parentReads = 0;
  app.router.get('/api/runs/run-slow-restore-parent', () => { parentReads++; return parent; });
  app.router.get('/api/runs/run-slow-restore-child', () => child);
  app.evaluate(`switchView('runs');showRunDetail('run-slow-restore-parent')`);
  await settle(8);
  assert.equal(typeof recoveryTick, 'function');

  // Child succeeds directly between polls while parent workspace restoration is still running.
  child = { ...child, status: 'succeeded', nodes: { check: { status: 'succeeded', attempt: 2 } } };
  app.evaluate(`state.childRuns['run-slow-restore-child'].at=0`);
  recoveryTick();
  await settle(8);
  assert.equal(app.evaluate('state.activeRun.status'), 'failed');

  // First 6 recovery ticks (24s): parent is polled on every tick.
  const readsBeforeFastWindow = parentReads;
  for (let i = 0; i < 6; i++) {
    recoveryTick();
    await settle(6);
  }
  assert.equal(parentReads - readsBeforeFastWindow, 6);

  // Backoff window 1 (24s..72s, ticks 6..17): polls every 2nd tick (8s cadence).
  const readsAt24s = parentReads;
  for (let i = 6; i < 18; i++) {
    recoveryTick();
    await settle(4);
  }
  assert.equal(parentReads - readsAt24s, 6, 'backs off to every 2nd tick between 24s and 72s');

  // Backoff window 2 (>72s, ticks 18+): polls every 4th tick (16s cadence) and never stops.
  const readsAt72s = parentReads;
  for (let i = 18; i < 21; i++) {
    recoveryTick();
    await settle(4);
  }
  assert.equal(parentReads, readsAt72s, 'skips 3 intermediate ticks at 16s backoff cadence');

  // Parent finishes restoring workspace well past 28s; next backoff tick (tick 21) picks it up.
  parent = { ...parent, status: 'running', nodes: { audit: { ...parent.nodes.audit, status: 'running', attempt: 2 } } };
  recoveryTick();
  await settle(8);
  assert.equal(parentReads, readsAt72s + 1);
  assert.equal(app.evaluate('state.activeRun.status'), 'running');
  assert.equal(app.evaluate('state.childRunWatchMode'), 'live');
  assert.match(app.evaluate('state.runStream?.url'), /run-slow-restore-parent\/stream/);
});

test('English project repo card and project header keep user Chinese names intact and translate chrome', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  const repos = [{ id: 'r1', name: 'demo-repo', cloneUrl: 'https://github.com/org/demo-repo', defaultBranch: 'main' }];
  const repoHTML = app.evaluate(`projectRepoListHTML(${JSON.stringify(repos)}, '')`);
  const { dom: repoDom, host: repoHost } = await translateHTML(repoHTML);
  t.after(() => repoDom.window.close());
  assert.match(repoHost.textContent, /No integration branch/);
  assert.match(repoHost.textContent, /Add repository/);
  assert.equal(repoHost.querySelector('[data-repo-edit]')?.getAttribute('aria-label'), 'Edit repository demo-repo');
  assert.equal(repoHost.querySelector('[data-repo-delete]')?.getAttribute('aria-label'), 'Delete repository demo-repo');
  assert.doesNotMatch(repoHost.textContent, HAN);

  const headerHTML = `<span data-i18n-skip>客服交班QA项目</span>`;
  const { dom, host } = await translateHTML(headerHTML);
  t.after(() => dom.window.close());
  assert.equal(host.textContent.trim(), '客服交班QA项目', 'user project name must not be rewritten into QAProjects');
});

test('child SOP panel redraws when a retried child run fails again with a new error', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  let childState = {
    id: 'run-child-retry', status: 'failed', workflowId: 'child-wf',
    updatedAt: '2026-12-06T10:00:00Z',
    workflowSnapshot: { id: 'child-wf', name: '子流程重试', nodes: [{ id: 's1', name: '子步骤', type: 'script' }], edges: [] },
    nodes: { s1: { status: 'failed', attempt: 1, error: 'first failure error' } },
  };
  app.router.get('/api/runs/run-child-retry', () => childState);

  const parentFail1 = {
    id: 'run-parent-retry', status: 'failed', workflowId: 'parent-wf',
    workflowSnapshot: { id: 'parent-wf', name: '父流程', nodes: [{ id: 'sub', name: '调用子流程', type: 'sop', sopWorkflowId: 'child-wf' }], edges: [] },
    nodes: { sub: { status: 'failed', attempt: 1, childRunId: 'run-child-retry', finishedAt: '2026-12-06T10:00:00Z' } },
  };
  let parentState = parentFail1;
  app.router.get('/api/runs/run-parent-retry', () => parentState);
  app.evaluate(`switchView('runs');showRunDetail('run-parent-retry')`);
  await new Promise(r => setTimeout(r, 50));
  assert.match(app.document.querySelector('.child-sop-panel')?.textContent || '', /first failure error/);

  // Same childRunId fails a second time: both parent and child status remain "failed",
  // only attempt and error change; the embedded panel must redraw with the new error.
  childState = {
    ...childState,
    updatedAt: '2026-12-06T10:01:00Z',
    nodes: { s1: { status: 'failed', attempt: 2, error: 'second failure error' } },
  };
  const parentFail2 = {
    ...parentFail1,
    nodes: { sub: { status: 'failed', attempt: 2, childRunId: 'run-child-retry', finishedAt: '2026-12-06T10:01:00Z' } },
  };
  parentState = parentFail2;
  app.evaluate(`applyRunPayload(${JSON.stringify(parentFail2)})`);
  await new Promise(r => setTimeout(r, 50));
  const panelText = app.document.querySelector('.child-sop-panel')?.textContent || '';
  assert.match(panelText, /second failure error/, 'panel must redraw when same-status retry yields a new error');
  assert.doesNotMatch(panelText, /first failure error/);
});

test('child polling preserves an in-progress approval note and its focus in the parent run', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const childStep = { id: 'check', name: 'Check evidence', type: 'script' };
  let child = {
    id: 'run-evidence', status: 'running', updatedAt: '2026-12-07T01:00:00Z',
    workflowSnapshot: { id: 'evidence', name: 'Evidence check', nodes: [childStep], edges: [] },
    nodes: { check: { status: 'running', attempt: 1 } },
  };
  const parent = {
    id: 'run-signoff', status: 'running', createdAt: child.updatedAt,
    workflowSnapshot: { id: 'signoff', name: 'Refund sign-off', edges: [], nodes: [
      { id: 'approve', name: 'Approve refunds', type: 'approval' },
      { id: 'evidence', name: 'Collect evidence', type: 'sop', sopWorkflowId: 'evidence' },
    ] },
    nodes: {
      approve: { status: 'waiting_approval', attempt: 1 },
      evidence: { status: 'running', attempt: 1, childRunId: child.id },
    },
  };
  app.router.get('/api/runs/run-signoff', () => parent);
  app.router.get('/api/runs/run-evidence', () => child);
  app.evaluate(`switchView('runs');showRunDetail('run-signoff')`);
  await settle(5);
  const field = () => app.document.querySelector('#runDetail .approval-callout [data-human-context]');
  const original = field();
  assert.ok(original);
  original.value = 'Archive the verified refund totals.';
  original.focus();
  original.setSelectionRange(8, 15);

  const poll = async () => {
    app.evaluate(`state.childRuns['run-evidence'].at=0;refreshChildRuns(state.activeRun)`);
    await settle(5);
  };
  child = { ...child, updatedAt: '2026-12-07T01:00:05Z' };
  await poll();
  assert.equal(field(), original, 'a timestamp-only change leaves the form mounted');
  child = {
    ...child, status: 'waiting',
    nodes: { check: { status: 'waiting_approval', attempt: 1 } },
  };
  await poll();
  assert.match(app.document.querySelector('.child-sop-callout').textContent, /awaits human approval/);
  assert.equal(field().value, original.value);
  assert.equal(app.document.activeElement, field());
  assert.deepEqual([field().selectionStart, field().selectionEnd], [8, 15]);
  app.evaluate(`state.activeRun.nodes.approve.attempt=2;renderRunDetail(state.activeRun)`);
  assert.equal(field().value, '', 'a new approval attempt starts with a fresh field');
});

test('runStepStatusText recognizes English and Chinese manually passed script activities', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  assert.equal(
    app.evaluate(`runStepStatusText({ status: 'succeeded', activity: 'Manually passed script to continue downstream' })`),
    'Skipped by operator',
  );
  assert.equal(
    app.evaluate(`runStepStatusText({ status: 'succeeded', activity: '人工跳过脚本，继续下游' })`),
    'Skipped by operator',
  );
  assert.equal(
    app.evaluate(`runStepStatusText({ status: 'succeeded', activity: '人工通过脚本' })`),
    'Skipped by operator',
  );
  assert.equal(
    app.evaluate(`runStepStatusText({ status: 'succeeded', activity: 'Step finished' })`),
    'Execution finished',
  );

  // Built-in generic-docker displays as "Docker sandbox" in EN while preserving raw persisted name.
  const card = app.evaluate(`(() => {
    state.assetType = 'sandboxes';
    return assetCardHTML({ id: 'generic-docker', name: '通用后端容器沙箱', projectId: 'platform', shared: true, driver: 'docker' });
  })()`);
  assert.match(card, /<h3 data-i18n-skip>Docker sandbox<\/h3>/);
});
